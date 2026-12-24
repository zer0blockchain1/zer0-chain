// Package hybrid implements the ZER0 hybrid account: a 2-of-2 multisig
// composed of one secp256k1 (ECDSA) key and one ML-DSA-65 (FIPS 204,
// post-quantum) key, both native Cosmos SDK v0.55.2 key types.
//
// A transaction from a hybrid account is only valid with BOTH signatures
// over the same sign bytes. Losing or compromising one key is not enough
// to move funds; that is the point (quantum resistance without giving up
// the classical key wallets already know how to hold).
//
// Enforcement lives in two places:
//   - Decorator (this package, runs before the SDK ante chain): rejects
//     any multisig that is not exactly the hybrid composition (no 1-of-2
//     downgrade, no substituted key types) and any hybrid signature that
//     does not carry both sub-signatures.
//   - The SDK SigVerificationDecorator then cryptographically verifies
//     both sub-signatures (multisig threshold 2-of-2).
//
// Gas: SigGasConsumer charges SigVerifyCostSecp256k1 +
// SigVerifyCostMlDsa65 from x/auth params (defaults 1000 + 750) for a
// hybrid signature — the double verification is priced, not free.
//
// Honest limit (devnet): single-key accounts (validator operator,
// genesis pool/treasury) are still accepted. Making hybrid mandatory
// for every account is a later, coordinated step (keyring/CLI support
// for signing with both keys does not exist yet).
package hybrid

import (
	"fmt"

	errorsmod "cosmossdk.io/errors"

	"github.com/cosmos/cosmos-sdk/crypto/keys/mldsa65"
	"github.com/cosmos/cosmos-sdk/crypto/keys/multisig"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	"github.com/cosmos/cosmos-sdk/x/auth/ante"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
)

// NewPubKey builds the hybrid 2-of-2 public key. Order is fixed:
// index 0 = secp256k1, index 1 = ML-DSA-65. The account address is the
// multisig address derived from both keys.
func NewPubKey(ecdsa *secp256k1.PubKey, pq *mldsa65.PubKey) *multisig.LegacyAminoPubKey {
	return multisig.NewLegacyAminoPubKey(2, []cryptotypes.PubKey{ecdsa, pq})
}

// IsHybrid reports whether pk is exactly the hybrid composition:
// threshold 2, two sub-keys, secp256k1 first, ML-DSA-65 second.
func IsHybrid(pk cryptotypes.PubKey) bool {
	multi, ok := pk.(*multisig.LegacyAminoPubKey)
	if !ok || multi.GetThreshold() != 2 {
		return false
	}
	sub := multi.GetPubKeys()
	if len(sub) != 2 {
		return false
	}
	_, ecdsaOK := sub[0].(*secp256k1.PubKey)
	_, pqOK := sub[1].(*mldsa65.PubKey)
	return ecdsaOK && pqOK
}

// GasCost is the priced cost of verifying both hybrid signatures.
func GasCost(params authtypes.Params) uint64 {
	return params.SigVerifyCostSecp256k1 + params.SigVerifyCostMlDsa65
}

// SigGasConsumer prices hybrid signatures as secp256k1 + ML-DSA-65 and
// delegates everything else to the SDK default consumer.
func SigGasConsumer(meter storetypes.GasMeter, sig signing.SignatureV2, params authtypes.Params) error {
	if IsHybrid(sig.PubKey) {
		meter.ConsumeGas(GasCost(params), "ante verify: hybrid ecdsa+ml_dsa_65")
		return nil
	}
	return ante.DefaultSigVerificationGasConsumer(meter, sig, params)
}

// Decorator enforces the hybrid composition before the SDK ante chain
// (so a malformed hybrid tx is rejected before any fee is deducted).
type Decorator struct{}

func NewDecorator() Decorator { return Decorator{} }

func (Decorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	sigTx, ok := tx.(interface {
		GetSignaturesV2() ([]signing.SignatureV2, error)
	})
	if !ok {
		return next(ctx, tx, simulate)
	}
	sigs, err := sigTx.GetSignaturesV2()
	if err != nil {
		// Let the SDK chain produce its own decode error.
		return next(ctx, tx, simulate)
	}
	for _, sig := range sigs {
		if err := ValidateSignature(sig); err != nil {
			return ctx, err
		}
	}
	return next(ctx, tx, simulate)
}

// ValidateSignature checks one signer's public key + signature data.
// Single-key signers pass (devnet limit, see package doc). Multisig
// signers must be exactly the hybrid 2-of-2 with both sub-signatures
// present; cryptographic verification happens in the SDK decorator.
func ValidateSignature(sig signing.SignatureV2) error {
	multi, isMulti := sig.PubKey.(*multisig.LegacyAminoPubKey)
	if !isMulti {
		return nil
	}
	if !IsHybrid(multi) {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidPubKey,
			"multisig accounts must be the ZER0 hybrid (2-of-2 secp256k1+ml_dsa_65), got threshold %d with %d keys",
			multi.GetThreshold(), len(multi.GetPubKeys()))
	}
	data, ok := sig.Data.(*signing.MultiSignatureData)
	if !ok {
		return errorsmod.Wrap(sdkerrors.ErrUnauthorized,
			"hybrid account requires both signatures (ecdsa + ml_dsa_65)")
	}
	if data.BitArray == nil || data.BitArray.Count() != 2 ||
		!data.BitArray.GetIndex(0) || !data.BitArray.GetIndex(1) ||
		len(data.Signatures) != 2 {
		return errorsmod.Wrap(sdkerrors.ErrUnauthorized,
			"hybrid account requires both signatures (ecdsa + ml_dsa_65)")
	}
	for i, sub := range data.Signatures {
		single, ok := sub.(*signing.SingleSignatureData)
		if !ok || len(single.Signature) == 0 {
			return errorsmod.Wrapf(sdkerrors.ErrUnauthorized,
				"hybrid sub-signature %d missing", i)
		}
	}
	return nil
}

// SignBoth signs signBytes with both private keys and returns the
// SignatureV2 for the hybrid account. Helper for tests and, later, the
// wallet/CLI signing flow.
func SignBoth(ecdsaPriv *secp256k1.PrivKey, pqPriv *mldsa65.PrivKey, signBytes []byte, sequence uint64) (signing.SignatureV2, error) {
	ecdsaSig, err := ecdsaPriv.Sign(signBytes)
	if err != nil {
		return signing.SignatureV2{}, fmt.Errorf("ecdsa sign: %w", err)
	}
	pqSig, err := pqPriv.Sign(signBytes)
	if err != nil {
		return signing.SignatureV2{}, fmt.Errorf("ml_dsa_65 sign: %w", err)
	}
	bitArray := cryptotypes.NewCompactBitArray(2)
	bitArray.SetIndex(0, true)
	bitArray.SetIndex(1, true)
	return signing.SignatureV2{
		PubKey: NewPubKey(
			ecdsaPriv.PubKey().(*secp256k1.PubKey),
			pqPriv.PubKey().(*mldsa65.PubKey),
		),
		Data: &signing.MultiSignatureData{
			BitArray: bitArray,
			Signatures: []signing.SignatureData{
				&signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT, Signature: ecdsaSig},
				&signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT, Signature: pqSig},
			},
		},
		Sequence: sequence,
	}, nil
}
