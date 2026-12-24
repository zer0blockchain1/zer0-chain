package app_test

import (
	"encoding/json"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"

	zer0app "github.com/zer0blockchain1/zer0-chain/cosmos/app"
	"github.com/zer0blockchain1/zer0-chain/cosmos/app/hybrid"

	cmtmldsa65 "github.com/cometbft/cometbft/crypto/mldsa65"
	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/crypto/keys/mldsa65"
	"github.com/cosmos/cosmos-sdk/crypto/keys/multisig"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	bankkeeper "github.com/cosmos/cosmos-sdk/x/bank/keeper"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	minttypes "github.com/cosmos/cosmos-sdk/x/mint/types"
)

type hybridFixture struct {
	app        *zer0app.Zer0App
	ctx        sdk.Context
	ecdsaPriv  *secp256k1.PrivKey
	pqPriv     mldsa65.PrivKey
	hybridAddr sdk.AccAddress
	treasury   sdk.AccAddress
	recipient  sdk.AccAddress
	accNum     uint64
}

func setupHybrid(t *testing.T) *hybridFixture {
	t.Helper()
	a := zer0app.NewZer0App(log.NewNopLogger(), dbm.NewMemDB(), true,
		simtestutil.NewAppOptionsWithFlagHome(t.TempDir()),
		baseapp.SetChainID(zer0app.ChainID))
	// Genesis with one ML-DSA-65 consensus validator (InitChain requires
	// a non-empty validator set).
	consPriv, err := cmtmldsa65.GenPrivKey()
	require.NoError(t, err)
	valSet := cmttypes.NewValidatorSet([]*cmttypes.Validator{
		cmttypes.NewValidator(consPriv.PubKey(), 1),
	})
	valAddr := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
	bond := sdk.NewCoins(sdk.NewCoin(zer0app.BondDenom, math.NewInt(100_000_000_000_000)))
	genesisState, err := simtestutil.GenesisStateWithValSet(
		a.AppCodec(), a.DefaultGenesis(), valSet,
		[]authtypes.GenesisAccount{authtypes.NewBaseAccount(valAddr, nil, 0, 0)},
		banktypes.Balance{Address: valAddr.String(), Coins: bond},
	)
	require.NoError(t, err)
	genesisBytes, err := json.Marshal(genesisState)
	require.NoError(t, err)
	_, err = a.InitChain(&abci.RequestInitChain{
		ChainId:       zer0app.ChainID,
		AppStateBytes: genesisBytes,
	})
	require.NoError(t, err)
	_, err = a.FinalizeBlock(&abci.RequestFinalizeBlock{Height: 1})
	require.NoError(t, err)
	_, err = a.Commit()
	require.NoError(t, err)

	ctx := a.NewUncachedContext(false, cmtproto.Header{
		ChainID: zer0app.ChainID, Height: 1, Time: time.Now(),
	})

	ecdsaPriv := secp256k1.GenPrivKey()
	pqPriv, err := mldsa65.GenPrivKey()
	require.NoError(t, err)
	hybridPub := hybrid.NewPubKey(
		ecdsaPriv.PubKey().(*secp256k1.PubKey),
		pqPriv.PubKey().(*mldsa65.PubKey),
	)
	hybridAddr := sdk.AccAddress(hybridPub.Address())
	treasury := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())
	recipient := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())

	acc := a.AccountKeeper.NewAccountWithAddress(ctx, hybridAddr)
	require.NoError(t, acc.SetPubKey(hybridPub))
	a.AccountKeeper.SetAccount(ctx, acc)
	treasuryAcc := a.AccountKeeper.NewAccountWithAddress(ctx, treasury)
	a.AccountKeeper.SetAccount(ctx, treasuryAcc)

	// Test-only funding via mint module account (genesis supply rules
	// are covered by the smoke test; here we test signing + paymaster).
	fund := func(addr sdk.AccAddress, amount int64) {
		coins := sdk.NewCoins(sdk.NewCoin(zer0app.BondDenom, math.NewInt(amount)))
		require.NoError(t, a.BankKeeper.MintCoins(ctx, minttypes.ModuleName, coins))
		require.NoError(t, a.BankKeeper.SendCoinsFromModuleToAccount(ctx, minttypes.ModuleName, addr, coins))
	}
	fund(hybridAddr, 1_000_000) // exactly the send amount, nothing for fees
	fund(treasury, 10_000_000)  // paymaster float

	// Paymaster: treasury grants the hybrid account a fee allowance.
	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, treasury, hybridAddr,
		&feegrant.BasicAllowance{
			SpendLimit: sdk.NewCoins(sdk.NewCoin(zer0app.BondDenom, math.NewInt(1_000_000))),
		}))

	return &hybridFixture{
		app: a, ctx: ctx, ecdsaPriv: ecdsaPriv, pqPriv: pqPriv,
		hybridAddr: hybridAddr, treasury: treasury, recipient: recipient,
		accNum: acc.GetAccountNumber(),
	}
}

// buildTx creates a MsgSend from the hybrid account with the fee paid by
// the treasury (paymaster/feegrant), signed according to mutate.
func (f *hybridFixture) buildTx(t *testing.T, sequence uint64, mutate func(*signing.SignatureV2)) sdk.Tx {
	t.Helper()
	msg := &banktypes.MsgSend{
		FromAddress: f.hybridAddr.String(),
		ToAddress:   f.recipient.String(),
		Amount:      sdk.NewCoins(sdk.NewCoin(zer0app.BondDenom, math.NewInt(1_000_000))),
	}
	builder := f.app.TxConfig().NewTxBuilder()
	require.NoError(t, builder.SetMsgs(msg))
	builder.SetFeeAmount(sdk.NewCoins(sdk.NewCoin(zer0app.BondDenom, math.NewInt(5_000))))
	builder.SetGasLimit(300_000)
	builder.SetFeeGranter(f.treasury)

	hybridPub := hybrid.NewPubKey(
		f.ecdsaPriv.PubKey().(*secp256k1.PubKey),
		f.pqPriv.PubKey().(*mldsa65.PubKey),
	)
	// Placeholder signature so signer info (multisig mode) is in auth info
	// before computing sign bytes.
	bitArray := cryptotypes.NewCompactBitArray(2)
	bitArray.SetIndex(0, true)
	bitArray.SetIndex(1, true)
	require.NoError(t, builder.SetSignatures(signing.SignatureV2{
		PubKey: hybridPub,
		Data: &signing.MultiSignatureData{
			BitArray: bitArray,
			Signatures: []signing.SignatureData{
				&signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT},
				&signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT},
			},
		},
		Sequence: sequence,
	}))

	signBytes, err := authsigning.GetSignBytesAdapter(
		f.ctx, f.app.TxConfig().SignModeHandler(),
		signing.SignMode_SIGN_MODE_DIRECT,
		authsigning.SignerData{
			Address:       f.hybridAddr.String(),
			ChainID:       zer0app.ChainID,
			AccountNumber: f.accNum,
			Sequence:      sequence,
			PubKey:        hybridPub,
		},
		builder.GetTx(),
	)
	require.NoError(t, err)

	sig, err := hybrid.SignBoth(f.ecdsaPriv, &f.pqPriv, signBytes, sequence)
	require.NoError(t, err)
	if mutate != nil {
		mutate(&sig)
	}
	require.NoError(t, builder.SetSignatures(sig))

	// Round-trip through the wire encoding: what the node actually sees.
	txBytes, err := f.app.TxConfig().TxEncoder()(builder.GetTx())
	require.NoError(t, err)
	decoded, err := f.app.TxConfig().TxDecoder()(txBytes)
	require.NoError(t, err)
	f.ctx = f.ctx.WithTxBytes(txBytes)
	return decoded
}

func (f *hybridFixture) runAnte(tx sdk.Tx) (sdk.Context, error) {
	return f.app.AnteHandler()(f.ctx, tx, false)
}

func TestHybridTransferWithPaymaster(t *testing.T) {
	f := setupHybrid(t)
	tx := f.buildTx(t, 0, nil)

	ctx, err := f.runAnte(tx)
	require.NoError(t, err, "both signatures + paymaster fee must pass ante")

	// Gas is priced for double verification (secp256k1 1000 + ml_dsa_65 750).
	params := f.app.AccountKeeper.GetParams(ctx)
	require.Equal(t, uint64(1750), hybrid.GasCost(params))
	require.GreaterOrEqual(t, ctx.GasMeter().GasConsumed(), hybrid.GasCost(params))

	// Execute the transfer.
	msg := tx.GetMsgs()[0].(*banktypes.MsgSend)
	_, err = bankkeeper.NewMsgServerImpl(f.app.BankKeeper).Send(ctx, msg)
	require.NoError(t, err)

	require.Equal(t, int64(0),
		f.app.BankKeeper.GetBalance(ctx, f.hybridAddr, zer0app.BondDenom).Amount.Int64(),
		"hybrid sent everything, paid no fee")
	require.Equal(t, int64(1_000_000),
		f.app.BankKeeper.GetBalance(ctx, f.recipient, zer0app.BondDenom).Amount.Int64())
	require.Equal(t, int64(10_000_000-5_000),
		f.app.BankKeeper.GetBalance(ctx, f.treasury, zer0app.BondDenom).Amount.Int64(),
		"treasury (paymaster) paid the fee")
}

func TestHybridOnlyEcdsaRejected(t *testing.T) {
	f := setupHybrid(t)
	tx := f.buildTx(t, 0, func(sig *signing.SignatureV2) {
		data := sig.Data.(*signing.MultiSignatureData)
		bitArray := cryptotypes.NewCompactBitArray(2)
		bitArray.SetIndex(0, true) // ML-DSA signature dropped
		data.BitArray = bitArray
		data.Signatures = data.Signatures[:1]
	})
	_, err := f.runAnte(tx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "both signatures")
}

func TestHybridTamperedMlDsaRejected(t *testing.T) {
	f := setupHybrid(t)
	tx := f.buildTx(t, 0, func(sig *signing.SignatureV2) {
		data := sig.Data.(*signing.MultiSignatureData)
		pq := data.Signatures[1].(*signing.SingleSignatureData)
		pq.Signature[0] ^= 0xFF
	})
	_, err := f.runAnte(tx)
	require.Error(t, err, "tampered ML-DSA-65 signature must be refused")
}

func TestHybridTamperedEcdsaRejected(t *testing.T) {
	f := setupHybrid(t)
	tx := f.buildTx(t, 0, func(sig *signing.SignatureV2) {
		data := sig.Data.(*signing.MultiSignatureData)
		ecdsa := data.Signatures[0].(*signing.SingleSignatureData)
		ecdsa.Signature[0] ^= 0xFF
	})
	_, err := f.runAnte(tx)
	require.Error(t, err, "tampered ECDSA signature must be refused")
}

func TestHybridDowngradeMultisigRejected(t *testing.T) {
	// A 1-of-2 multisig with the same keys must not pass as hybrid.
	ecdsaPriv := secp256k1.GenPrivKey()
	pqPriv, err := mldsa65.GenPrivKey()
	require.NoError(t, err)
	downgrade := multisig.NewLegacyAminoPubKey(1, []cryptotypes.PubKey{
		ecdsaPriv.PubKey(), pqPriv.PubKey(),
	})
	require.False(t, hybrid.IsHybrid(downgrade))
	err = hybrid.ValidateSignature(signing.SignatureV2{PubKey: downgrade})
	require.Error(t, err)
	require.Contains(t, err.Error(), "2-of-2")
}
