// Package hybrid implements ZER0 Part 3: hybrid quantum-resistant
// accounts. Every transaction must carry TWO valid signatures:
//   - ECDSA over NIST P-256 (Go stdlib crypto/ecdsa). P-256 chosen
//     over secp256k1 because it is in the standard library, audited
//     and constant-time; secp256k1 would need a third-party package
//     for no security gain here, since the post-quantum half is
//     ML-DSA-65.
//   - ML-DSA-65 (FIPS 204) via Cloudflare CIRCL
//     (github.com/cloudflare/circl/sign/mldsa/mldsa65), a maintained
//     library with NIST ACVP test vectors. No home-grown crypto.
//
// If either signature is missing or invalid, verification fails.
// The address commits to BOTH public keys, so neither key can be
// swapped after the fact.
package hybrid

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

const (
	// Domain separators: signatures never cross contexts.
	ctxTx        = "zer0-tx-v1"
	ctxMigration = "zer0-migrate-v1"
	// AddressPrefix marks hybrid addresses (vs legacy ECDSA-only).
	AddressPrefix       = "z0h"
	LegacyAddressPrefix = "z0e"
)

var (
	ErrBadECDSA   = errors.New("assinatura ECDSA invalida ou ausente")
	ErrBadMLDSA   = errors.New("assinatura ML-DSA-65 invalida ou ausente")
	ErrBadAddress = errors.New("endereco nao corresponde as chaves publicas")
	ErrLegacyOnly = errors.New("conta legada so-ECDSA: migracao necessaria")
)

// KeyPair holds both private keys. Never serialize/log this.
type KeyPair struct {
	ECDSA *ecdsa.PrivateKey
	MLDSA *mldsa65.PrivateKey
}

// PublicKeys is what the chain stores per account.
type PublicKeys struct {
	ECDSA []byte // compressed P-256 point, 33 bytes
	MLDSA []byte // ML-DSA-65 public key, 1952 bytes
}

func Generate() (*KeyPair, error) {
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	_, ml, err := mldsa65.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &KeyPair{ECDSA: ec, MLDSA: ml}, nil
}

func (k *KeyPair) Public() PublicKeys {
	mlPub, ok := k.MLDSA.Public().(*mldsa65.PublicKey)
	if !ok {
		panic("circl mldsa65: tipo de chave publica inesperado")
	}
	return PublicKeys{
		ECDSA: elliptic.MarshalCompressed(elliptic.P256(), k.ECDSA.X, k.ECDSA.Y),
		MLDSA: mlPub.Bytes(),
	}
}

// Address derives the hybrid address from both public keys:
// "z0h" + hex(sha256("zer0-hybrid-addr-v1" || ecdsaPub || mldsaPub)[:20])
func Address(pub PublicKeys) string {
	h := sha256.New()
	h.Write([]byte("zer0-hybrid-addr-v1"))
	h.Write(pub.ECDSA)
	h.Write(pub.MLDSA)
	return AddressPrefix + hex.EncodeToString(h.Sum(nil)[:20])
}

// LegacyAddress is the pre-migration ECDSA-only address.
func LegacyAddress(ecdsaPub []byte) string {
	h := sha256.New()
	h.Write([]byte("zer0-ecdsa-addr-v1"))
	h.Write(ecdsaPub)
	return LegacyAddressPrefix + hex.EncodeToString(h.Sum(nil)[:20])
}

// Tx is the signed transfer payload (canonical encoding below).
type Tx struct {
	ChainID string
	From    string // hybrid address
	To      string
	Amount  int64 // uzer0
	Nonce   uint64
}

// Encode is the canonical byte encoding that gets signed.
// Length-prefixed fields; no ambiguity, no float.
func (tx Tx) Encode() []byte {
	var b []byte
	put := func(s string) {
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(s)))
		b = append(b, l[:]...)
		b = append(b, s...)
	}
	put(ctxTx)
	put(tx.ChainID)
	put(tx.From)
	put(tx.To)
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(tx.Amount))
	b = append(b, n[:]...)
	binary.BigEndian.PutUint64(n[:], tx.Nonce)
	b = append(b, n[:]...)
	return b
}

// SignedTx carries both signatures. Both are mandatory.
type SignedTx struct {
	Tx       Tx
	Pub      PublicKeys
	SigECDSA []byte // ASN.1 DER, stdlib ecdsa.SignASN1
	SigMLDSA []byte // ML-DSA-65, 3309 bytes
}

func (k *KeyPair) Sign(tx Tx) (SignedTx, error) {
	pub := k.Public()
	if tx.From != Address(pub) {
		return SignedTx{}, ErrBadAddress
	}
	msg := tx.Encode()
	digest := sha256.Sum256(msg)
	sigEC, err := ecdsa.SignASN1(rand.Reader, k.ECDSA, digest[:])
	if err != nil {
		return SignedTx{}, err
	}
	sigML := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(k.MLDSA, msg, []byte(ctxTx), true, sigML); err != nil {
		return SignedTx{}, err
	}
	return SignedTx{Tx: tx, Pub: pub, SigECDSA: sigEC, SigMLDSA: sigML}, nil
}

// Verify checks address binding AND both signatures. Any failure
// rejects the transaction: a quantum attacker breaking ECDSA still
// faces ML-DSA-65, and vice versa.
func Verify(stx SignedTx) error {
	if stx.Tx.From != Address(stx.Pub) {
		return ErrBadAddress
	}
	x, y := elliptic.UnmarshalCompressed(elliptic.P256(), stx.Pub.ECDSA)
	if x == nil {
		return ErrBadECDSA
	}
	msg := stx.Tx.Encode()
	digest := sha256.Sum256(msg)
	if len(stx.SigECDSA) == 0 ||
		!ecdsa.VerifyASN1(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, digest[:], stx.SigECDSA) {
		return ErrBadECDSA
	}
	var mlPub mldsa65.PublicKey
	if err := mlPub.UnmarshalBinary(stx.Pub.MLDSA); err != nil {
		return ErrBadMLDSA
	}
	if len(stx.SigMLDSA) != mldsa65.SignatureSize ||
		!mldsa65.Verify(&mlPub, msg, []byte(ctxTx), stx.SigMLDSA) {
		return ErrBadMLDSA
	}
	return nil
}

// --- Migration: ECDSA-only account -> hybrid account ---

// Migration is signed by the OLD ECDSA key (proving ownership of the
// legacy account) and by the NEW ML-DSA key (proving the new key is
// live and consents). After migration the legacy address is dead:
// only hybrid-signed transactions move the funds.
type Migration struct {
	LegacyAddr string
	NewPub     PublicKeys
	SigOldEC   []byte // old ECDSA key over migration payload
	SigNewML   []byte // new ML-DSA key over migration payload
}

func migrationPayload(legacyAddr string, pub PublicKeys) []byte {
	h := sha256.New()
	h.Write([]byte(ctxMigration))
	h.Write([]byte(legacyAddr))
	h.Write(pub.ECDSA)
	h.Write(pub.MLDSA)
	return h.Sum(nil)
}

// Migrate builds a migration from a legacy ECDSA key to a fresh
// hybrid keypair that REUSES the same ECDSA key (so the user keeps
// one secret they already back up, and adds the ML-DSA secret).
func Migrate(oldEC *ecdsa.PrivateKey) (*KeyPair, Migration, error) {
	_, ml, err := mldsa65.GenerateKey(rand.Reader)
	if err != nil {
		return nil, Migration{}, err
	}
	kp := &KeyPair{ECDSA: oldEC, MLDSA: ml}
	pub := kp.Public()
	legacy := LegacyAddress(pub.ECDSA)
	payload := migrationPayload(legacy, pub)
	sigOld, err := ecdsa.SignASN1(rand.Reader, oldEC, payload)
	if err != nil {
		return nil, Migration{}, err
	}
	sigNew := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(ml, payload, []byte(ctxMigration), true, sigNew); err != nil {
		return nil, Migration{}, err
	}
	return kp, Migration{LegacyAddr: legacy, NewPub: pub, SigOldEC: sigOld, SigNewML: sigNew}, nil
}

// VerifyMigration returns the new hybrid address if both proofs hold.
func VerifyMigration(m Migration) (string, error) {
	if m.LegacyAddr != LegacyAddress(m.NewPub.ECDSA) {
		return "", fmt.Errorf("%w: chave ECDSA nova nao e a dona do endereco legado", ErrBadAddress)
	}
	x, y := elliptic.UnmarshalCompressed(elliptic.P256(), m.NewPub.ECDSA)
	if x == nil {
		return "", ErrBadECDSA
	}
	payload := migrationPayload(m.LegacyAddr, m.NewPub)
	if !ecdsa.VerifyASN1(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, payload, m.SigOldEC) {
		return "", ErrBadECDSA
	}
	var mlPub mldsa65.PublicKey
	if err := mlPub.UnmarshalBinary(m.NewPub.MLDSA); err != nil {
		return "", ErrBadMLDSA
	}
	if len(m.SigNewML) != mldsa65.SignatureSize ||
		!mldsa65.Verify(&mlPub, payload, []byte(ctxMigration), m.SigNewML) {
		return "", ErrBadMLDSA
	}
	return Address(m.NewPub), nil
}
