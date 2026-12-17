// Ghost Mining engine: device registry (1 device = 1 miner,
// 1 wallet = 1 active miner), challenge-response, signed fragment
// batches and daily closing over the Part 2 devnet, so only
// attested fragments ever get paid by the Part 1 emission.
package ghost

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	zerocore "zer0core"
	"zer0devnet/devnet"
)

// Domain separator: batch signatures never cross contexts.
const ctxBatch = "zer0-ghost-batch-v1"

var (
	ErrWalletHasActiveMiner = errors.New("wallet ja tem miner ativo: revogue e aguarde o cooldown")
	ErrCooldown             = errors.New("cooldown de troca ainda nao passou")
	ErrMinerNotFound        = errors.New("miner nao registrado")
	ErrMinerRevoked         = errors.New("miner revogado")
	ErrNotWalletMiner       = errors.New("device nao e o miner ativo desta wallet")
	ErrBadSignature         = errors.New("assinatura do device invalida")
	ErrChallengeUnknown     = errors.New("desafio desconhecido")
	ErrChallengeExpired     = errors.New("desafio expirado")
	ErrChallengeUsed        = errors.New("desafio ja usado (replay)")
	ErrChallengeBinding     = errors.New("desafio emitido para outra wallet/device")
	ErrBadBatch             = errors.New("lote malformado")
	ErrDeviceBoundElsewhere = errors.New("device vinculado a outra wallet")
)

// Config tunes the anti-rotation cooldowns and challenge lifetime.
type Config struct {
	// SwapCooldown: minimum wait between revoking a wallet's miner
	// and activating a different device for the same wallet.
	SwapCooldown int64 // seconds
	// WalletChangeCooldown: minimum wait before a revoked device may
	// bind to a different wallet (spec Part 1: 24h, anti-rotation).
	WalletChangeCooldown int64 // seconds
	// ChallengeTTL: lifetime of a challenge nonce.
	ChallengeTTL int64 // seconds
}

func DefaultConfig() Config {
	return Config{
		SwapCooldown:         24 * 3600,
		WalletChangeCooldown: 24 * 3600,
		ChallengeTTL:         600,
	}
}

// Miner is the registry record of one device bound to one wallet.
type Miner struct {
	DeviceID     string
	Wallet       string
	Kind         zerocore.DeviceType // Mobile | Desktop
	Platform     Platform
	PubKey       *ecdsa.PublicKey // device key (P-256); signs every batch
	KeyID        string           // fingerprint of PubKey, covered by attestation
	Active       bool
	RegisteredAt int64
	RevokedAt    int64 // 0 while active
}

// Challenge is a single-use server nonce. The attestation token and
// the batch signature both bind to it, so neither can be replayed.
type Challenge struct {
	Nonce     string
	Wallet    string
	DeviceID  string
	ExpiresAt int64
	Used      bool
}

// BatchPayload is everything the device key signs. Canonical
// encoding below; any tampering invalidates the signature.
type BatchPayload struct {
	Wallet         string
	DeviceID       string
	Epoch          int64
	WindowStart    int64 // unix seconds, inclusive
	WindowEnd      int64 // unix seconds, exclusive
	Quantity       uint64
	Charging       bool // declared by the client; must match the verdict on mobile
	BatchNonce     uint64
	ChallengeNonce string
}

// SignedBatch is a payload plus the device signature and the opaque
// attestation token answering the challenge.
type SignedBatch struct {
	Payload          BatchPayload
	Signature        []byte // ECDSA ASN.1 over sha256(canonical payload)
	AttestationToken []byte
}

// Engine is the x/ghost reference module state. In the Cosmos
// integration this becomes module state; the rules stay identical.
type Engine struct {
	Chain    *devnet.Chain
	Verifier AttestationVerifier
	Config   Config
	Now      func() int64 // injected clock (unix seconds)

	miners         map[string]*Miner // by device ID
	activeByWallet map[string]string // wallet -> device ID
	walletRevoked  map[string]int64  // wallet -> last revocation time
	challenges     map[string]*Challenge
}

func NewEngine(chain *devnet.Chain, verifier AttestationVerifier, cfg Config, now func() int64) *Engine {
	// Audit A2: explicit verifier injection at app assembly. The
	// core default rejects all proofs; the engine installs the
	// proof check only here, after its own signature+attestation
	// gates have validated the batch (proof = device signature,
	// already verified in SubmitBatch before forwarding).
	chain.Core.VerifyProof = zerocore.AcceptNonEmptyProof
	return &Engine{
		Chain: chain, Verifier: verifier, Config: cfg, Now: now,
		miners: map[string]*Miner{}, activeByWallet: map[string]string{},
		walletRevoked: map[string]int64{}, challenges: map[string]*Challenge{},
	}
}

// KeyIDOf fingerprints a device public key (compressed P-256 point).
func KeyIDOf(pub *ecdsa.PublicKey) string {
	point := elliptic.MarshalCompressed(elliptic.P256(), pub.X, pub.Y)
	sum := sha256.Sum256(append([]byte("zer0-device-key-v1"), point...))
	return hex.EncodeToString(sum[:16])
}

// GenerateDeviceKey creates a fresh P-256 device key. In production
// the key is generated inside the phone's TEE/Secure Enclave and
// never leaves it; here it lives in memory for devnet/tests.
func GenerateDeviceKey() (*ecdsa.PrivateKey, error) {
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

// IssueChallenge mints a single-use nonce bound to wallet+device.
// Registration and every batch need a fresh one.
func (e *Engine) IssueChallenge(wallet, deviceID string) (Challenge, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Challenge{}, err
	}
	c := &Challenge{
		Nonce:     hex.EncodeToString(raw),
		Wallet:    wallet,
		DeviceID:  deviceID,
		ExpiresAt: e.Now() + e.Config.ChallengeTTL,
	}
	e.challenges[c.Nonce] = c
	return *c, nil
}

// consumeChallenge validates and burns a challenge. It is consumed
// on presentation (once signature checks pass), so a failed batch
// cannot be retried with the same nonce: ask for a new challenge.
func (e *Engine) consumeChallenge(nonce, wallet, deviceID string) error {
	c, ok := e.challenges[nonce]
	if !ok {
		return ErrChallengeUnknown
	}
	if c.Used {
		return ErrChallengeUsed
	}
	if c.Wallet != wallet || c.DeviceID != deviceID {
		return ErrChallengeBinding
	}
	if e.Now() > c.ExpiresAt {
		return ErrChallengeExpired
	}
	c.Used = true
	return nil
}

// RegisterMiner binds a device to a wallet as its single active
// miner, after a strict attestation check. Rules enforced here:
//   - 1 wallet = 1 active miner (second device refused);
//   - device swap only after revocation + SwapCooldown;
//   - 1 device = 1 wallet (moving wallets needs revocation +
//     WalletChangeCooldown);
//   - emulator / unattested key / bad integrity never registers.
func (e *Engine) RegisterMiner(wallet, deviceID string, kind zerocore.DeviceType, platform Platform, pub *ecdsa.PublicKey, challengeNonce string, attestationToken []byte) error {
	if pub == nil || wallet == "" || deviceID == "" {
		return ErrBadBatch
	}
	now := e.Now()
	if active, ok := e.activeByWallet[wallet]; ok {
		return fmt.Errorf("%w (ativo: %s)", ErrWalletHasActiveMiner, active)
	}
	if t, ok := e.walletRevoked[wallet]; ok && now-t < e.Config.SwapCooldown {
		return fmt.Errorf("%w: troca de device em %ds", ErrCooldown, e.Config.SwapCooldown-(now-t))
	}
	existing, isKnown := e.miners[deviceID]
	if isKnown {
		if existing.Active {
			return ErrDeviceBoundElsewhere
		}
		if existing.Wallet != wallet && now-existing.RevokedAt < e.Config.WalletChangeCooldown {
			return fmt.Errorf("%w: device muda de wallet em %ds", ErrCooldown, e.Config.WalletChangeCooldown-(now-existing.RevokedAt))
		}
		if existing.KeyID != KeyIDOf(pub) {
			// A known device ID with a different key is a different
			// device pretending to be the old one.
			return ErrAttestationKey
		}
	}

	keyID := KeyIDOf(pub)
	if err := e.consumeChallenge(challengeNonce, wallet, deviceID); err != nil {
		return err
	}
	verdict, err := e.Verifier.Verify(AttestationRequest{
		Platform: platform, Wallet: wallet, DeviceID: deviceID,
		KeyID: keyID, Nonce: challengeNonce, Token: attestationToken,
	})
	if err != nil {
		return err
	}
	if err := ValidateVerdict(verdict, challengeNonce, keyID, now); err != nil {
		return err
	}

	core := e.Chain.Core
	if _, ok := core.Accounts[wallet]; !ok {
		if err := core.CreateAccount(wallet, nil, nil); err != nil {
			return err
		}
	}
	if dev, ok := core.Devices[deviceID]; ok {
		// Re-activation after revocation/cooldown: update the core
		// record in place (reference layer; the Cosmos module owns
		// this transition in production).
		dev.Wallet = wallet
		dev.Type = kind
		dev.Attestation = zerocore.AttestationValid
		core.Accounts[wallet].ActiveMiner = deviceID
	} else {
		if err := core.RegisterDevice(deviceID, wallet, kind, zerocore.AttestationValid); err != nil {
			return err
		}
	}
	e.miners[deviceID] = &Miner{
		DeviceID: deviceID, Wallet: wallet, Kind: kind, Platform: platform,
		PubKey: pub, KeyID: keyID, Active: true, RegisteredAt: now,
	}
	e.activeByWallet[wallet] = deviceID
	return nil
}

// RevokeMiner deactivates a wallet's miner (lost/stolen/replaced
// phone). The device stops counting immediately; cooldowns start now.
func (e *Engine) RevokeMiner(wallet, deviceID string) error {
	m, ok := e.miners[deviceID]
	if !ok {
		return ErrMinerNotFound
	}
	if !m.Active || m.Wallet != wallet || e.activeByWallet[wallet] != deviceID {
		return ErrNotWalletMiner
	}
	now := e.Now()
	m.Active = false
	m.RevokedAt = now
	delete(e.activeByWallet, wallet)
	e.walletRevoked[wallet] = now
	core := e.Chain.Core
	if acc, ok := core.Accounts[wallet]; ok && acc.ActiveMiner == deviceID {
		acc.ActiveMiner = ""
	}
	if dev, ok := core.Devices[deviceID]; ok {
		dev.Attestation = zerocore.AttestationAbsent
	}
	return nil
}

// Miner returns the registry record of a device, if any.
func (e *Engine) Miner(deviceID string) (Miner, bool) {
	m, ok := e.miners[deviceID]
	if !ok {
		return Miner{}, false
	}
	return *m, true
}

// CanonicalBatch is the exact byte string the device key signs:
// domain separator + length-prefixed fields, same style as Part 3.
func CanonicalBatch(p BatchPayload) []byte {
	var out []byte
	putStr := func(s string) {
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(s)))
		out = append(out, l[:]...)
		out = append(out, s...)
	}
	putU64 := func(n uint64) {
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], n)
		out = append(out, b[:]...)
	}
	putStr(ctxBatch)
	putStr(p.Wallet)
	putStr(p.DeviceID)
	putU64(uint64(p.Epoch))
	putU64(uint64(p.WindowStart))
	putU64(uint64(p.WindowEnd))
	putU64(p.Quantity)
	if p.Charging {
		out = append(out, 1)
	} else {
		out = append(out, 0)
	}
	putU64(p.BatchNonce)
	putStr(p.ChallengeNonce)
	return out
}

// SignBatch signs a payload with the device private key (client side).
func SignBatch(priv *ecdsa.PrivateKey, p BatchPayload) ([]byte, error) {
	digest := sha256.Sum256(CanonicalBatch(p))
	return ecdsa.SignASN1(rand.Reader, priv, digest[:])
}

// SubmitBatch validates a signed, attested batch and, only if every
// gate passes, forwards it to the devnet/core, which re-checks rate
// sanity (mobile ~2 frag/s, desktop ~5 frag/s, +10% tolerance),
// window overlap, batch-nonce replay and the epoch window. The
// 100,000 effective/day cap is applied by the core at closing.
//
// Gates, in order: active miner of this wallet -> device signature
// -> challenge single-use/expiry/binding -> attestation verdict
// (emulator, integrity, attested key, nonce, expiry) -> mobile
// charging (declared AND attested) -> core rules.
func (e *Engine) SubmitBatch(b SignedBatch) error {
	p := b.Payload
	if p.Quantity == 0 || p.WindowEnd <= p.WindowStart {
		return ErrBadBatch
	}
	m, ok := e.miners[p.DeviceID]
	if !ok {
		return ErrMinerNotFound
	}
	if !m.Active {
		return ErrMinerRevoked
	}
	if m.Wallet != p.Wallet || e.activeByWallet[p.Wallet] != p.DeviceID {
		return ErrNotWalletMiner
	}
	digest := sha256.Sum256(CanonicalBatch(p))
	if !ecdsa.VerifyASN1(m.PubKey, digest[:], b.Signature) {
		return ErrBadSignature
	}
	if err := e.consumeChallenge(p.ChallengeNonce, p.Wallet, p.DeviceID); err != nil {
		return err
	}
	verdict, err := e.Verifier.Verify(AttestationRequest{
		Platform: m.Platform, Wallet: p.Wallet, DeviceID: p.DeviceID,
		KeyID: m.KeyID, Nonce: p.ChallengeNonce, Token: b.AttestationToken,
	})
	if err != nil {
		return err
	}
	if err := ValidateVerdict(verdict, p.ChallengeNonce, m.KeyID, e.Now()); err != nil {
		return err
	}
	if m.Kind == zerocore.Mobile {
		if !verdict.ChargingKnown {
			return ErrChargingNotAttested
		}
		if !p.Charging || !verdict.Charging {
			return ErrNotCharging
		}
	}
	return e.Chain.SubmitBatch(zerocore.Batch{
		DeviceID:    p.DeviceID,
		Wallet:      p.Wallet,
		Epoch:       p.Epoch,
		WindowStart: p.WindowStart,
		WindowEnd:   p.WindowEnd,
		Quantity:    p.Quantity,
		Proof:       b.Signature, // proof = device signature over the payload
		Nonce:       p.BatchNonce,
	})
}

// CloseDay closes the epoch on the devnet: the Part 1 emission pays
// only wallets whose attested batches were accepted, pro-rata, with
// the per-device cap and weight <= 1.25x applied by the core.
func (e *Engine) CloseDay() (zerocore.EpochResult, error) {
	return e.Chain.CloseDay()
}
