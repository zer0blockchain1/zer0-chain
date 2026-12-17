package ghost

import (
	"crypto/ecdsa"
	"errors"
	"math"
	"testing"

	zerocore "zer0core"
	"zer0devnet/devnet"
)

// harness: devnet chain + devnet verifier + fake clock at t=36000
// (inside epoch 0, window [0, 86400)).
type harness struct {
	t        *testing.T
	now      int64
	chain    *devnet.Chain
	verifier *DevnetVerifier
	engine   *Engine
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	chain, err := devnet.Genesis()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, now: 36_000, chain: chain}
	clock := func() int64 { return h.now }
	h.verifier = NewDevnetVerifier(clock)
	h.engine = NewEngine(chain, h.verifier, DefaultConfig(), clock)
	return h
}

var devnetToken = []byte("devnet-token")

// register creates a device key, installs the profile and registers.
func (h *harness) register(wallet, device string, kind zerocore.DeviceType, profile DevnetProfile) *ecdsa.PrivateKey {
	h.t.Helper()
	priv, err := GenerateDeviceKey()
	if err != nil {
		h.t.Fatal(err)
	}
	h.verifier.Profiles[KeyIDOf(&priv.PublicKey)] = profile
	h.registerWithKey(wallet, device, kind, priv)
	return priv
}

func (h *harness) registerWithKey(wallet, device string, kind zerocore.DeviceType, priv *ecdsa.PrivateKey) {
	h.t.Helper()
	ch, err := h.engine.IssueChallenge(wallet, device)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.engine.RegisterMiner(wallet, device, kind, PlatformDevnet, &priv.PublicKey, ch.Nonce, devnetToken); err != nil {
		h.t.Fatalf("RegisterMiner(%s,%s): %v", wallet, device, err)
	}
}

// tryRegister is register without failing the test.
func (h *harness) tryRegister(wallet, device string, kind zerocore.DeviceType, profile DevnetProfile) (*ecdsa.PrivateKey, error) {
	h.t.Helper()
	priv, err := GenerateDeviceKey()
	if err != nil {
		h.t.Fatal(err)
	}
	h.verifier.Profiles[KeyIDOf(&priv.PublicKey)] = profile
	ch, err := h.engine.IssueChallenge(wallet, device)
	if err != nil {
		h.t.Fatal(err)
	}
	err = h.engine.RegisterMiner(wallet, device, kind, PlatformDevnet, &priv.PublicKey, ch.Nonce, devnetToken)
	return priv, err
}

// batch builds a signed batch with a fresh challenge.
func (h *harness) batch(priv *ecdsa.PrivateKey, wallet, device string, start, end int64, qty uint64, charging bool, nonce uint64) SignedBatch {
	h.t.Helper()
	ch, err := h.engine.IssueChallenge(wallet, device)
	if err != nil {
		h.t.Fatal(err)
	}
	p := BatchPayload{
		Wallet: wallet, DeviceID: device, Epoch: h.chain.Epoch,
		WindowStart: start, WindowEnd: end, Quantity: qty,
		Charging: charging, BatchNonce: nonce, ChallengeNonce: ch.Nonce,
	}
	sig, err := SignBatch(priv, p)
	if err != nil {
		h.t.Fatal(err)
	}
	return SignedBatch{Payload: p, Signature: sig, AttestationToken: devnetToken}
}

func TestMobileChargingCountsAndPays(t *testing.T) {
	h := newHarness(t)
	priv := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	// 8h at 2 frag/s = 57,600 fragments, charging.
	b := h.batch(priv, "alice", "phone-1", 0, 28_800, 57_600, true, 1)
	if err := h.engine.SubmitBatch(b); err != nil {
		t.Fatalf("lote valido recusado: %v", err)
	}
	res, err := h.engine.CloseDay()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Payments) != 1 || res.Payments[0].Effective != 57_600 {
		t.Fatalf("pagamentos inesperados: %+v", res.Payments)
	}
	// Single miner: r hits r_max (0.0015) => 57,600 x 1,500 uzer0.
	if res.Payments[0].Uzer0 != 86_400_000 {
		t.Fatalf("pagou %d uzer0, esperado 86400000 (86,40 ZER0)", res.Payments[0].Uzer0)
	}
	if bal, _ := h.chain.Balance("alice"); bal != 86_400_000 {
		t.Fatalf("saldo %d", bal)
	}
	if !h.chain.CheckSupply() {
		t.Fatal("supply violado")
	}
}

func TestMobileNotChargingRefused(t *testing.T) {
	h := newHarness(t)
	// Declared not charging.
	priv := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	b := h.batch(priv, "alice", "phone-1", 0, 3600, 7200, false, 1)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrNotCharging) {
		t.Fatalf("sem carregar (declarado): %v", err)
	}
	// Declared charging but verdict says not charging: verdict wins.
	h.verifier.Profiles[KeyIDOf(&priv.PublicKey)] = GoodMobileProfile(false)
	b = h.batch(priv, "alice", "phone-1", 0, 3600, 7200, true, 2)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrNotCharging) {
		t.Fatalf("sem carregar (atestado): %v", err)
	}
	// Charging state not attested at all on mobile: refused.
	p := GoodMobileProfile(true)
	p.ChargingKnown = false
	h.verifier.Profiles[KeyIDOf(&priv.PublicKey)] = p
	b = h.batch(priv, "alice", "phone-1", 0, 3600, 7200, true, 3)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrChargingNotAttested) {
		t.Fatalf("carga nao atestada: %v", err)
	}
	res, err := h.engine.CloseDay()
	if err != nil {
		t.Fatal(err)
	}
	if res.Paid != 0 || len(res.Payments) != 0 {
		t.Fatalf("fragmento recusado pagou: %+v", res)
	}
}

func TestEmulatorNeverCounts(t *testing.T) {
	h := newHarness(t)
	// Emulator cannot even register.
	if _, err := h.tryRegister("mallory", "emu-1", zerocore.Mobile, EmulatorProfile()); !errors.Is(err, ErrEmulator) {
		t.Fatalf("registro de emulador: %v", err)
	}
	// No attestation profile at all (unknown device): refused.
	priv, err := GenerateDeviceKey()
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := h.engine.IssueChallenge("mallory", "ghost-1")
	err = h.engine.RegisterMiner("mallory", "ghost-1", zerocore.Mobile, PlatformDevnet, &priv.PublicKey, ch.Nonce, devnetToken)
	if !errors.Is(err, ErrUnknownDevice) {
		t.Fatalf("sem atestacao: %v", err)
	}
	// Device that registered healthy but now verdicts as emulator:
	// batch refused, nothing counts.
	alice := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	h.verifier.Profiles[KeyIDOf(&alice.PublicKey)] = EmulatorProfile()
	b := h.batch(alice, "alice", "phone-1", 0, 28_800, 57_600, true, 1)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrEmulator) {
		t.Fatalf("lote de emulador: %v", err)
	}
	res, err := h.engine.CloseDay()
	if err != nil {
		t.Fatal(err)
	}
	if res.Paid != 0 {
		t.Fatalf("emulador capturou emissao: %d", res.Paid)
	}
}

func TestReplayBatchAndNonceRefused(t *testing.T) {
	h := newHarness(t)
	priv := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	b := h.batch(priv, "alice", "phone-1", 0, 3600, 7200, true, 1)
	if err := h.engine.SubmitBatch(b); err != nil {
		t.Fatal(err)
	}
	// Exact replay: challenge already burned.
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrChallengeUsed) {
		t.Fatalf("replay exato: %v", err)
	}
	// Fresh challenge, same batch nonce + same window: core refuses.
	b2 := h.batch(priv, "alice", "phone-1", 0, 3600, 7200, true, 1)
	if err := h.engine.SubmitBatch(b2); !errors.Is(err, zerocore.ErrReplayNonce) {
		t.Fatalf("replay de nonce_lote: %v", err)
	}
	// Fresh challenge + nonce, overlapping window: core refuses.
	b3 := h.batch(priv, "alice", "phone-1", 1800, 5400, 7200, true, 2)
	if err := h.engine.SubmitBatch(b3); !errors.Is(err, zerocore.ErrWindowOverlap) {
		t.Fatalf("janela sobreposta: %v", err)
	}
}

func TestTamperedSignatureAndSwappedDeviceRefused(t *testing.T) {
	h := newHarness(t)
	alice := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	bob := h.register("bob", "phone-2", zerocore.Mobile, GoodMobileProfile(true))

	// Tamper quantity after signing.
	b := h.batch(alice, "alice", "phone-1", 0, 3600, 7200, true, 1)
	b.Payload.Quantity = 7201
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("quantidade adulterada: %v", err)
	}
	// Bob's key signing a batch for alice's device.
	b = h.batch(bob, "alice", "phone-1", 0, 3600, 7200, true, 1)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("chave trocada: %v", err)
	}
	// Alice's device claiming bob's wallet.
	b = h.batch(alice, "bob", "phone-1", 0, 3600, 7200, true, 1)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrNotWalletMiner) {
		t.Fatalf("device de outra wallet: %v", err)
	}
}

func TestDailyCapRespected(t *testing.T) {
	h := newHarness(t)
	priv := h.register("alice", "pc-1", zerocore.Desktop, GoodDesktopProfile())
	// Desktop 5 frag/s x 24h = 432,000 claimed; cap is 100,000.
	b := h.batch(priv, "alice", "pc-1", 0, 86_400, 432_000, false, 1)
	if err := h.engine.SubmitBatch(b); err != nil {
		t.Fatalf("lote desktop recusado: %v", err)
	}
	res, err := h.engine.CloseDay()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Payments) != 1 || res.Payments[0].Effective != 100_000 {
		t.Fatalf("teto nao respeitado: %+v", res.Payments)
	}
	// r_max binds: 100,000 x 1,500 uzer0 = 150 ZER0.
	if res.Payments[0].Uzer0 != 150_000_000 {
		t.Fatalf("pagou %d, esperado 150000000", res.Payments[0].Uzer0)
	}
}

func TestRateImpossibleRefused(t *testing.T) {
	h := newHarness(t)
	priv := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	// 10,000 fragments in 60s = 166/s >> 2/s x 1.10.
	b := h.batch(priv, "alice", "phone-1", 0, 60, 10_000, true, 1)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, zerocore.ErrRateImpossible) {
		t.Fatalf("taxa impossivel: %v", err)
	}
}

func TestOneWalletOneActiveMinerAndSwapCooldown(t *testing.T) {
	h := newHarness(t)
	h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	// Second active device for the same wallet: refused.
	if _, err := h.tryRegister("alice", "phone-2", zerocore.Mobile, GoodMobileProfile(true)); !errors.Is(err, ErrWalletHasActiveMiner) {
		t.Fatalf("segundo device ativo: %v", err)
	}
	// Revoke, then immediate swap: cooldown refuses.
	if err := h.engine.RevokeMiner("alice", "phone-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.tryRegister("alice", "phone-2", zerocore.Mobile, GoodMobileProfile(true)); !errors.Is(err, ErrCooldown) {
		t.Fatalf("troca sem cooldown: %v", err)
	}
	// After 24h the swap works and the new device mines.
	h.now += 24*3600 + 1
	priv2 := h.register("alice", "phone-2", zerocore.Mobile, GoodMobileProfile(true))
	// Chain epoch is still 0 in the devnet; window inside it.
	b := h.batch(priv2, "alice", "phone-2", 0, 3600, 7200, true, 1)
	if err := h.engine.SubmitBatch(b); err != nil {
		t.Fatalf("device novo apos cooldown: %v", err)
	}
}

func TestDeviceWalletChangeCooldown(t *testing.T) {
	h := newHarness(t)
	priv := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	if err := h.engine.RevokeMiner("alice", "phone-1"); err != nil {
		t.Fatal(err)
	}
	// Same device, different wallet, before 24h: refused.
	ch, _ := h.engine.IssueChallenge("bob", "phone-1")
	err := h.engine.RegisterMiner("bob", "phone-1", zerocore.Mobile, PlatformDevnet, &priv.PublicKey, ch.Nonce, devnetToken)
	if !errors.Is(err, ErrCooldown) {
		t.Fatalf("device muda de wallet sem cooldown: %v", err)
	}
	// After 24h: allowed.
	h.now += 24*3600 + 1
	h.registerWithKey("bob", "phone-1", zerocore.Mobile, priv)
	if m, ok := h.engine.Miner("phone-1"); !ok || m.Wallet != "bob" || !m.Active {
		t.Fatalf("miner apos troca de wallet: %+v", m)
	}
}

func TestExpiredAttestationAndChallengeRefused(t *testing.T) {
	h := newHarness(t)
	// Expired verdict at registration.
	p := GoodMobileProfile(true)
	p.TTLSeconds = -10
	if _, err := h.tryRegister("alice", "phone-1", zerocore.Mobile, p); !errors.Is(err, ErrAttestationExpired) {
		t.Fatalf("atestacao expirada no registro: %v", err)
	}
	// Verdict answering the wrong nonce.
	p = GoodMobileProfile(true)
	p.NonceOverride = "nonce-errado"
	if _, err := h.tryRegister("alice", "phone-1", zerocore.Mobile, p); !errors.Is(err, ErrAttestationNonce) {
		t.Fatalf("nonce errado: %v", err)
	}
	// Key not attested.
	p = GoodMobileProfile(true)
	p.KeyAttested = false
	if _, err := h.tryRegister("alice", "phone-1", zerocore.Mobile, p); !errors.Is(err, ErrAttestationKey) {
		t.Fatalf("chave nao atestada: %v", err)
	}
	// Healthy registration, then attestation expires before the batch.
	priv := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	p = GoodMobileProfile(true)
	p.TTLSeconds = -10
	h.verifier.Profiles[KeyIDOf(&priv.PublicKey)] = p
	b := h.batch(priv, "alice", "phone-1", 0, 3600, 7200, true, 1)
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrAttestationExpired) {
		t.Fatalf("atestacao expirada no lote: %v", err)
	}
	// Expired challenge.
	h.verifier.Profiles[KeyIDOf(&priv.PublicKey)] = GoodMobileProfile(true)
	b = h.batch(priv, "alice", "phone-1", 0, 3600, 7200, true, 2)
	h.now += DefaultConfig().ChallengeTTL + 1
	if err := h.engine.SubmitBatch(b); !errors.Is(err, ErrChallengeExpired) {
		t.Fatalf("desafio expirado: %v", err)
	}
}

func TestOnlyAttestedFragmentsPaid(t *testing.T) {
	h := newHarness(t)
	alice := h.register("alice", "phone-1", zerocore.Mobile, GoodMobileProfile(true))
	mallory := h.register("mallory", "phone-9", zerocore.Mobile, GoodMobileProfile(true))
	if err := h.engine.SubmitBatch(h.batch(alice, "alice", "phone-1", 0, 28_800, 57_600, true, 1)); err != nil {
		t.Fatal(err)
	}
	// Mallory's device turns emulator before submitting: refused.
	h.verifier.Profiles[KeyIDOf(&mallory.PublicKey)] = EmulatorProfile()
	if err := h.engine.SubmitBatch(h.batch(mallory, "mallory", "phone-9", 0, 28_800, 57_600, true, 1)); !errors.Is(err, ErrEmulator) {
		t.Fatalf("mallory emulador: %v", err)
	}
	res, err := h.engine.CloseDay()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Payments) != 1 || res.Payments[0].Wallet != "alice" {
		t.Fatalf("so alice deveria receber: %+v", res.Payments)
	}
	if bal, _ := h.chain.Balance("mallory"); bal != 0 {
		t.Fatalf("mallory recebeu %d", bal)
	}
	if !h.chain.CheckSupply() {
		t.Fatal("supply violado")
	}
}

// --- Sybil simulation numbers (conferidos por calculo) ---

func approx(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.4f want %.4f (tol %.4f)", name, got, want, tol)
	}
}

func TestSybilNumbers(t *testing.T) {
	// Devices needed for a share (phone-equivalent attacker).
	approx(t, "10% de 100", DevicesForShare(100, 0.10, 57_600), 11.111, 0.01)
	approx(t, "25% de 1000", DevicesForShare(1_000, 0.25, 57_600), 333.333, 0.01)
	approx(t, "50% de 10000", DevicesForShare(10_000, 0.50, 57_600), 10_000, 0.01)
	// Desktop attacker at the 100k cap needs fewer devices.
	approx(t, "50% de 10000 desktop", DevicesForShare(10_000, 0.50, 100_000), 5_760, 0.01)

	// Honest-only baselines match Part 1 vectors.
	s := Simulate(100, 0, 57_600)
	approx(t, "B 100", s.Budget, 15_000, 0.01)
	approx(t, "pago 100 (r_max)", s.Paid, 8_640, 0.01)
	approx(t, "por celular 100", s.PerHonestPerDay, 86.40, 0.01)
	s = Simulate(10_000, 0, 57_600)
	approx(t, "B 10k", s.Budget, 150_000, 0.01)
	approx(t, "por celular 10k", s.PerHonestPerDay, 15.00, 0.01)

	// 1,000 fake devices against 10,000 honest: ~9,09% share.
	s = Simulate(10_000, 1_000, 57_600)
	approx(t, "share 1k/10k", s.Share, 1.0/11.0, 1e-9)
	approx(t, "B 11k", s.Budget, 157_320.94, 0.5)
	approx(t, "captura 1k/10k", s.AttackerPerDay, 14_301.90, 0.5)
	approx(t, "honesto apos ataque", s.PerHonestPerDay, 14.30, 0.01)

	// 50% capture at 10k honest needs 10k devices and pays ~106k/day
	// split across them (~10,61/device) — with attestation that is
	// 10k real phones; without, 10k emulators.
	s = Simulate(10_000, 10_000, 57_600)
	approx(t, "captura 50% 10k", s.AttackerPerDay, 106_066.02, 0.5)
	approx(t, "por device 50% 10k", s.PerDevicePerDay, 10.61, 0.01)

	// Small network is fragile: 100 fakes vs 100 honest = 50%, and
	// r_max region means paid doubles while honest per-phone stays.
	s = Simulate(100, 100, 57_600)
	approx(t, "share 100/100", s.Share, 0.5, 1e-9)
	approx(t, "captura 100/100", s.AttackerPerDay, 8_640, 0.01)

	// Beta valve: doubling N grows B 1,414x at beta=0.5, 1,275x at 0.35.
	approx(t, "crescimento beta .5", BudgetGrowthFactor(2, 0.5), 1.41421, 1e-4)
	approx(t, "crescimento beta .35", BudgetGrowthFactor(2, 0.35), 1.27456, 1e-4)

	// Table shape: 3 network sizes x 3 shares, shares exact.
	rows := SybilTable()
	if len(rows) != 9 {
		t.Fatalf("tabela com %d linhas", len(rows))
	}
	for _, r := range rows {
		if r.Share <= 0 || r.Share > 0.5 || r.AttackerPerDay <= 0 {
			t.Fatalf("linha invalida: %+v", r)
		}
	}
}
