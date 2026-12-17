// Package ghost implements ZER0 Part 4: Ghost Mining fragment
// batches with device attestation and anti-Sybil rules, on top of
// the Part 1 core (zerocore) and the Part 2 devnet (zer0devnet).
//
// HONESTY NOTE: real Play Integrity (Android) and App Attest (iOS)
// verdicts require store credentials, a published app and server-side
// verification against Google/Apple. None of that exists yet, so this
// package defines the verifier INTERFACE and the strict policy around
// it, plus a clearly-marked devnet reference verifier for tests. It
// does NOT pretend to talk to Google or Apple. Production swaps the
// reference verifier for real ones behind the same interface; the
// policy (no valid attestation = fragments do not count) stays.
package ghost

import (
	"errors"
	"fmt"
)

// Platform identifies where the attestation verdict comes from.
type Platform string

const (
	PlatformAndroid Platform = "android" // Play Integrity (producao, futuro)
	PlatformIOS     Platform = "ios"     // App Attest (producao, futuro)
	PlatformDesktop Platform = "desktop" // sem loja: ver limites no README
	PlatformDevnet  Platform = "devnet"  // verificador de referencia, NAO producao
)

// AttestationRequest is what the client presents: an opaque provider
// token (Play Integrity JWT / App Attest assertion in production)
// bound to a server-issued challenge nonce and to the device key.
type AttestationRequest struct {
	Platform Platform
	Wallet   string
	DeviceID string
	KeyID    string // fingerprint of the device public key being attested
	Nonce    string // challenge nonce the token must be bound to
	Token    []byte // opaque provider token; never trusted without Verify
}

// Verdict is the structured result of verifying an attestation token.
// Every field is a hard gate in ValidateVerdict: anything short of a
// fully valid verdict means the fragments do not count.
type Verdict struct {
	Platform        Platform
	AppIntegrity    bool   // app reconhecido/genuino (nao modificado, nao sideload suspeito)
	DeviceIntegrity bool   // device integro (sem root/jailbreak comprometido)
	Emulator        bool   // true = emulador/VM: recusado sempre
	KeyAttested     bool   // chave de device gerada em hardware/TEE e atestada
	KeyID           string // chave que a atestacao cobre; tem de ser a registrada
	Nonce           string // desafio respondido; tem de ser o emitido
	IssuedAt        int64  // unix seconds
	ExpiresAt       int64  // unix seconds; veredito vencido nao conta
	ChargingKnown   bool   // a plataforma atesta estado de carga?
	Charging        bool   // carregando (relevante p/ mobile: so minera carregando)
}

// AttestationVerifier verifies a provider token and returns the
// structured verdict. Production implementations:
//
//   - Android: Play Integrity API — decode/verify the JWT server-side
//     (Google keys or Google's decode endpoint), check requestDetails
//     nonce, appIntegrity.appRecognitionVerdict, deviceIntegrity
//     deviceRecognitionVerdict (MEETS_DEVICE_INTEGRITY /
//     MEETS_STRONG_INTEGRITY), and bind the device key via the nonce
//     (nonce = hash(challenge || keyID)).
//   - iOS: App Attest — verify attestation object against Apple root
//     CA, then per-batch assertions with the Secure Enclave key;
//     check rpIdHash, counter monotonicity and challenge.
//
// Both need a published app + store accounts (see README). Until
// then, DevnetVerifier below stands in for tests ONLY.
type AttestationVerifier interface {
	Verify(req AttestationRequest) (Verdict, error)
}

var (
	ErrAttestationMissing  = errors.New("atestacao ausente ou token vazio")
	ErrAttestationExpired  = errors.New("atestacao expirada")
	ErrAttestationTooLong  = errors.New("atestacao com validade longa demais")
	ErrAttestationNonce    = errors.New("atestacao nao responde ao desafio emitido")
	ErrAttestationKey      = errors.New("chave do device nao atestada ou diferente da registrada")
	ErrEmulator            = errors.New("emulador nao conta: device real atestado exigido")
	ErrAppIntegrity        = errors.New("integridade do app nao atestada")
	ErrDeviceIntegrity     = errors.New("integridade do device nao atestada")
	ErrUnknownDevice       = errors.New("device desconhecido do verificador")
	ErrNotCharging         = errors.New("mobile so minera carregando")
	ErrChargingNotAttested = errors.New("estado de carga nao atestado para mobile")
)

// MaxVerdictTTL caps how long one verdict may live. Attestation is
// per batch (or per short window), never a long-lived passport: a
// stolen verdict must die fast.
const MaxVerdictTTL int64 = 3600 // 1h

// ValidateVerdict applies the strict policy. expectedNonce is the
// challenge the server issued; expectedKeyID is the registered device
// key fingerprint. Any failure rejects the whole batch.
func ValidateVerdict(v Verdict, expectedNonce, expectedKeyID string, now int64) error {
	if v.Nonce == "" || v.Nonce != expectedNonce {
		return ErrAttestationNonce
	}
	if v.ExpiresAt <= now || v.IssuedAt > now {
		return ErrAttestationExpired
	}
	if v.ExpiresAt-v.IssuedAt > MaxVerdictTTL {
		return ErrAttestationTooLong
	}
	if v.Emulator {
		return ErrEmulator
	}
	if !v.AppIntegrity {
		return ErrAppIntegrity
	}
	if !v.DeviceIntegrity {
		return ErrDeviceIntegrity
	}
	if !v.KeyAttested || v.KeyID == "" || v.KeyID != expectedKeyID {
		return ErrAttestationKey
	}
	return nil
}

// ---------------------------------------------------------------------
// Devnet reference verifier — NOT PRODUCTION.
//
// It does not verify anything cryptographic about a real device: it
// looks the device key up in a table of profiles the test/demo set
// up, and returns the verdict that profile describes, bound to the
// requested nonce. That is exactly enough to exercise the policy,
// challenge-response and Sybil rules end to end, and exactly NOT
// enough to run a network with real value: anyone could claim a
// "good" profile. Production replaces this type; nothing else in
// the package changes.
// ---------------------------------------------------------------------

// DevnetProfile describes what the reference verifier will say about
// one device key. The Override fields exist so tests can simulate a
// verdict bound to the wrong nonce/key or already expired.
type DevnetProfile struct {
	Platform        Platform
	AppIntegrity    bool
	DeviceIntegrity bool
	Emulator        bool
	KeyAttested     bool
	ChargingKnown   bool
	Charging        bool
	TTLSeconds      int64  // <=0 simulates an already-expired verdict
	NonceOverride   string // if set, verdict answers this nonce instead
	KeyIDOverride   string // if set, verdict covers this key instead
}

// GoodMobileProfile is a healthy phone: real device, genuine app,
// hardware-attested key, charging state known.
func GoodMobileProfile(charging bool) DevnetProfile {
	return DevnetProfile{
		Platform: PlatformDevnet, AppIntegrity: true, DeviceIntegrity: true,
		KeyAttested: true, ChargingKnown: true, Charging: charging, TTLSeconds: 600,
	}
}

// GoodDesktopProfile is a healthy desktop. Note ChargingKnown=false:
// desktops have no battery gate.
func GoodDesktopProfile() DevnetProfile {
	return DevnetProfile{
		Platform: PlatformDevnet, AppIntegrity: true, DeviceIntegrity: true,
		KeyAttested: true, TTLSeconds: 600,
	}
}

// EmulatorProfile is what a Sybil farm's emulator looks like: no
// device integrity, no attested key, emulator flag set.
func EmulatorProfile() DevnetProfile {
	return DevnetProfile{
		Platform: PlatformDevnet, AppIntegrity: false, DeviceIntegrity: false,
		Emulator: true, KeyAttested: false, ChargingKnown: true, Charging: true,
		TTLSeconds: 600,
	}
}

type DevnetVerifier struct {
	Profiles map[string]DevnetProfile // by KeyID
	Now      func() int64             // injected clock (unix seconds)
}

func NewDevnetVerifier(now func() int64) *DevnetVerifier {
	return &DevnetVerifier{Profiles: map[string]DevnetProfile{}, Now: now}
}

// Verify implements AttestationVerifier for devnet/tests only.
func (d *DevnetVerifier) Verify(req AttestationRequest) (Verdict, error) {
	if len(req.Token) == 0 {
		return Verdict{}, ErrAttestationMissing
	}
	p, ok := d.Profiles[req.KeyID]
	if !ok {
		return Verdict{}, fmt.Errorf("%w: %s", ErrUnknownDevice, req.KeyID)
	}
	now := d.Now()
	v := Verdict{
		Platform:        p.Platform,
		AppIntegrity:    p.AppIntegrity,
		DeviceIntegrity: p.DeviceIntegrity,
		Emulator:        p.Emulator,
		KeyAttested:     p.KeyAttested,
		KeyID:           req.KeyID,
		Nonce:           req.Nonce,
		IssuedAt:        now,
		ExpiresAt:       now + p.TTLSeconds,
		ChargingKnown:   p.ChargingKnown,
		Charging:        p.Charging,
	}
	if p.NonceOverride != "" {
		v.Nonce = p.NonceOverride
	}
	if p.KeyIDOverride != "" {
		v.KeyID = p.KeyIDOverride
	}
	return v, nil
}
