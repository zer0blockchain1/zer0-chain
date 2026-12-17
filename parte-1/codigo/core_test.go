package zerocore

import (
	"fmt"
	"math/rand"
	"testing"
)

const dayStart = int64(1_700_000_000)
const dayEnd = dayStart + 86_400

// newTestCore explicitly injects the permissive test verifier.
// Production default (NewCore) rejects all proofs (audit A2).
func newTestCore() (*Core, error) {
	c, err := NewCore(DefaultParams())
	if err == nil {
		c.VerifyProof = AcceptNonEmptyProof
	}
	return c, err
}

// addPhoneMiner creates account+device and submits one 8h mobile batch
// of 57,600 fragments (2 frag/s), the spec's reference phone.
func addPhoneMiner(t *testing.T, c *Core, i int, epoch int64) string {
	t.Helper()
	wallet := fmt.Sprintf("wallet-%07d", i)
	device := fmt.Sprintf("device-%07d", i)
	if err := c.CreateAccount(wallet, []byte("ecdsa"), []byte("mldsa")); err != nil {
		t.Fatal(err)
	}
	if err := c.RegisterDevice(device, wallet, Mobile, AttestationValid); err != nil {
		t.Fatal(err)
	}
	err := c.SubmitBatch(Batch{
		DeviceID: device, Wallet: wallet, Epoch: epoch,
		WindowStart: dayStart, WindowEnd: dayStart + 8*3600,
		Quantity: 57_600, Proof: []byte("proof"), Nonce: 1,
	}, dayStart, dayEnd)
	if err != nil {
		t.Fatal(err)
	}
	return wallet
}

func closeWithPhones(t *testing.T, n int) (*Core, EpochResult) {
	t.Helper()
	c, err := newTestCore()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		addPhoneMiner(t, c, i, 1)
	}
	res, err := c.CloseEpoch(1, false)
	if err != nil {
		t.Fatal(err)
	}
	return c, res
}

func approxZer0(gotUzer0 int64, wantZer0 float64, tolZer0 float64) bool {
	got := float64(gotUzer0) / float64(Uzer0PerZer0)
	d := got - wantZer0
	if d < 0 {
		d = -d
	}
	return d <= tolZer0
}

// Spec section 7 vectors: pool full, phones of 8h.
func TestVectors(t *testing.T) {
	cases := []struct {
		miners    int
		budget    float64
		paid      float64
		perPhone  float64
		exactPaid bool
	}{
		{100, 15_000, 8_640, 86.40, true}, // r hits r_max, 6,360 unemitted
		{1_000, 47_434.16, 47_434.16, 47.43, false},
		{10_000, 150_000, 150_000, 15.00, false}, // E_ref point
		{100_000, 474_341.65, 474_341.65, 4.74, false},
	}
	for _, tc := range cases {
		c, res := closeWithPhones(t, tc.miners)
		if !approxZer0(res.Budget, tc.budget, 1) {
			t.Errorf("%d miners: budget %d uzer0, want ~%.2f ZER0", tc.miners, res.Budget, tc.budget)
		}
		if !approxZer0(res.Paid, tc.paid, 1) {
			t.Errorf("%d miners: paid %d uzer0, want ~%.2f ZER0", tc.miners, res.Paid, tc.paid)
		}
		if tc.exactPaid && res.Paid != int64(tc.paid)*Uzer0PerZer0 {
			t.Errorf("%d miners: paid must be exactly %.0f ZER0, got %d uzer0", tc.miners, tc.paid, res.Paid)
		}
		if len(res.Payments) != tc.miners {
			t.Fatalf("%d miners: %d payments", tc.miners, len(res.Payments))
		}
		if !approxZer0(res.Payments[0].Uzer0, tc.perPhone, 0.01) {
			t.Errorf("%d miners: per phone %d uzer0, want ~%.2f ZER0", tc.miners, res.Payments[0].Uzer0, tc.perPhone)
		}
		if !c.CheckSupply() {
			t.Errorf("%d miners: I1 supply broken", tc.miners)
		}
	}
}

// 1M miners: B_max active, 0.60 ZER0/phone. Built directly on the
// budget math to keep the test fast (same formula path as CloseEpoch).
func TestVectorOneMillionBudgetCap(t *testing.T) {
	c, _ := newTestCore()
	nEmaScaled := int64(1_000_000) * Scale
	b := c.Budget(nEmaScaled, false)
	if b != 600_000*Uzer0PerZer0 {
		t.Fatalf("budget at 1M miners = %d, want B_max 600000 ZER0", b)
	}
	perPhone := b / 1_000_000
	if perPhone != 600_000 { // 0.60 ZER0 in uzer0
		t.Fatalf("per phone = %d uzer0, want 600000 (0.60 ZER0)", perPhone)
	}
}

func TestEMA(t *testing.T) {
	got := UpdateEMA(10_000*Scale, 20_000*Scale)
	want := int64(11_333_333_333) // 11,333.33 scaled, floor
	if got != want {
		t.Fatalf("EMA = %d, want %d", got, want)
	}
}

func TestProRataWithWeight(t *testing.T) {
	c, _ := newTestCore()
	// A: 57,600 eff weight 1.0x; B: 100,000 eff (desktop cap) weight 1.25x.
	addPhoneMiner(t, c, 1, 1)
	if err := c.CreateAccount("wallet-b", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.RegisterDevice("device-b", "wallet-b", Desktop, AttestationValid); err != nil {
		t.Fatal(err)
	}
	if err := c.SetWeight("wallet-b", 12_500); err != nil {
		t.Fatal(err)
	}
	// Desktop 24h at 5/s = 432,000 claimed -> capped at 100,000 effective.
	err := c.SubmitBatch(Batch{
		DeviceID: "device-b", Wallet: "wallet-b", Epoch: 1,
		WindowStart: dayStart, WindowEnd: dayEnd,
		Quantity: 432_000, Proof: []byte("p"), Nonce: 1,
	}, dayStart, dayEnd)
	if err != nil {
		t.Fatal(err)
	}
	// Force B_pago = 15,000 ZER0 by shrinking E_ref for this unit test:
	// with N_eff = (57600+100000)/57600 = 2.736, budget would differ,
	// so instead verify shares of whatever was paid match spec ratios.
	res, err := c.CloseEpoch(1, false)
	if err != nil {
		t.Fatal(err)
	}
	var aPay, bPay int64
	for _, p := range res.Payments {
		if p.Wallet == "wallet-b" {
			bPay = p.Uzer0
			if p.Effective != 100_000 {
				t.Fatalf("I5: desktop effective = %d, want 100000", p.Effective)
			}
		} else {
			aPay = p.Uzer0
		}
	}
	// Spec vector at B_pago=15,000: A 4,731.65 / B 10,268.35.
	// Here assert the same proportions of the actual paid total.
	total := aPay + bPay
	if total == 0 {
		t.Fatal("nothing paid")
	}
	shareA := float64(aPay) / float64(total)
	wantShareA := 4731.65 / 15000.0
	if d := shareA - wantShareA; d > 0.001 || d < -0.001 {
		t.Fatalf("A share %.5f, want %.5f", shareA, wantShareA)
	}
	if !c.CheckSupply() {
		t.Fatal("I1 broken")
	}
}

func TestRateImpossibleRejected(t *testing.T) {
	c, _ := newTestCore()
	_ = c.CreateAccount("w", nil, nil)
	_ = c.RegisterDevice("d", "w", Mobile, AttestationValid)
	err := c.SubmitBatch(Batch{
		DeviceID: "d", Wallet: "w", Epoch: 1,
		WindowStart: dayStart, WindowEnd: dayStart + 60,
		Quantity: 10_000, Proof: []byte("p"), Nonce: 1,
	}, dayStart, dayEnd)
	if err != ErrRateImpossible {
		t.Fatalf("want ErrRateImpossible, got %v", err)
	}
}

func TestEmptyEpoch(t *testing.T) {
	c, _ := newTestCore()
	res, err := c.CloseEpoch(1, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Paid != 0 || c.Pool != PoolGenesis || !c.CheckSupply() {
		t.Fatalf("empty epoch must emit 0 and keep pool: paid=%d pool=%d", res.Paid, c.Pool)
	}
}

func TestReplayAndOverlapAndActiveMiner(t *testing.T) {
	c, _ := newTestCore()
	_ = c.CreateAccount("w", nil, nil)
	_ = c.RegisterDevice("d1", "w", Mobile, AttestationValid)
	b := Batch{DeviceID: "d1", Wallet: "w", Epoch: 1,
		WindowStart: dayStart, WindowEnd: dayStart + 3600,
		Quantity: 7_200, Proof: []byte("p"), Nonce: 7}
	if err := c.SubmitBatch(b, dayStart, dayEnd); err != nil {
		t.Fatal(err)
	}
	if err := c.SubmitBatch(b, dayStart, dayEnd); err != ErrReplayNonce {
		t.Fatalf("I7 replay: got %v", err)
	}
	b2 := b
	b2.Nonce = 8
	b2.WindowStart = dayStart + 1800
	b2.WindowEnd = dayStart + 5400
	if err := c.SubmitBatch(b2, dayStart, dayEnd); err != ErrWindowOverlap {
		t.Fatalf("I7 overlap: got %v", err)
	}
	// Second device becomes active miner; old device batches rejected (I6).
	_ = c.RegisterDevice("d2", "w", Mobile, AttestationValid)
	b3 := b
	b3.Nonce = 9
	b3.WindowStart = dayStart + 7200
	b3.WindowEnd = dayStart + 10800
	if err := c.SubmitBatch(b3, dayStart, dayEnd); err != ErrNotActiveMiner {
		t.Fatalf("I6: got %v", err)
	}
	// Device cannot move to another wallet (I6 by construction).
	_ = c.CreateAccount("w2", nil, nil)
	if err := c.RegisterDevice("d1", "w2", Mobile, AttestationValid); err != ErrDeviceExists {
		t.Fatalf("I6 device reuse: got %v", err)
	}
}

func TestWeightCapAndRedistribution(t *testing.T) {
	// I8: weights redistribute, never change the total.
	run := func(weightB int64) (total int64) {
		c, _ := newTestCore()
		for i := 0; i < 100; i++ {
			w := addPhoneMiner(t, c, i, 1)
			if i == 0 {
				_ = c.SetWeight(w, weightB)
			}
		}
		res, _ := c.CloseEpoch(1, false)
		for _, p := range res.Payments {
			total += p.Uzer0
		}
		return total
	}
	base := run(10_000)
	boosted := run(12_500)
	if base != boosted {
		t.Fatalf("I8: total changed with weights: %d vs %d", base, boosted)
	}
	c, _ := newTestCore()
	_ = c.CreateAccount("w", nil, nil)
	if err := c.SetWeight("w", 12_501); err != ErrWeightRange {
		t.Fatalf("I8 cap: got %v", err)
	}
}

func TestWeeklyClamp(t *testing.T) {
	// I10: N_eff x100 in a day, weekly budget moves at most 7.5%.
	c, _ := newTestCore()
	c.PrevWeekB = 150_000 * Uzer0PerZer0
	huge := c.Budget(int64(1_000_000)*Scale, true)
	hi := c.PrevWeekB * 1075 / 1000
	if huge != hi {
		t.Fatalf("I10 clamp up: budget %d, want %d", huge, hi)
	}
	tiny := c.Budget(int64(10)*Scale, true)
	lo := c.PrevWeekB * 925 / 1000
	if tiny != lo {
		t.Fatalf("I10 clamp down: budget %d, want %d", tiny, lo)
	}
}

func TestDeterminism(t *testing.T) {
	// I9: same inputs, bit-identical payments.
	_, r1 := closeWithPhones(t, 500)
	_, r2 := closeWithPhones(t, 500)
	if r1.Paid != r2.Paid || len(r1.Payments) != len(r2.Payments) {
		t.Fatal("I9: totals differ")
	}
	for i := range r1.Payments {
		if r1.Payments[i] != r2.Payments[i] {
			t.Fatalf("I9: payment %d differs", i)
		}
	}
}

// Property-style sweep with a fixed seed: random miners, weights and
// epochs; invariants I1-I5 and I8 checked after every close.
func TestInvariantsRandomEpochs(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	c, _ := newTestCore()
	const miners = 300
	for i := 0; i < miners; i++ {
		wallet := fmt.Sprintf("wallet-%07d", i)
		device := fmt.Sprintf("device-%07d", i)
		_ = c.CreateAccount(wallet, nil, nil)
		_ = c.RegisterDevice(device, wallet, Mobile, AttestationValid)
		_ = c.SetWeight(wallet, 10_000+int64(rng.Intn(2501)))
	}
	prevPool := c.Pool
	for epoch := int64(1); epoch <= 60; epoch++ {
		start := dayStart + (epoch-1)*86_400
		for i := 0; i < miners; i++ {
			if rng.Intn(3) == 0 {
				continue // offline today
			}
			hours := int64(1 + rng.Intn(12))
			qty := uint64(hours) * 7200 // 2 frag/s
			err := c.SubmitBatch(Batch{
				DeviceID: fmt.Sprintf("device-%07d", i),
				Wallet:   fmt.Sprintf("wallet-%07d", i),
				Epoch:    epoch, WindowStart: start, WindowEnd: start + hours*3600,
				Quantity: qty, Proof: []byte("p"), Nonce: uint64(epoch),
			}, start, start+86_400)
			if err != nil {
				t.Fatalf("epoch %d miner %d: %v", epoch, i, err)
			}
		}
		res, err := c.CloseEpoch(epoch, epoch%7 == 0)
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, p := range res.Payments {
			sum += p.Uzer0
			if p.Effective > c.Params.DeviceDayCap {
				t.Fatalf("I5 violated epoch %d", epoch)
			}
			if p.WeightBps > 12_500 {
				t.Fatalf("I8 violated epoch %d", epoch)
			}
		}
		if sum > res.Budget || res.Budget > c.Params.BMaxUzer0 {
			t.Fatalf("I2 violated epoch %d: sum %d budget %d", epoch, sum, res.Budget)
		}
		if c.Pool > prevPool || c.Pool < 0 {
			t.Fatalf("I4 violated epoch %d: pool %d prev %d", epoch, c.Pool, prevPool)
		}
		prevPool = c.Pool
		if !c.CheckSupply() {
			t.Fatalf("I1 violated epoch %d", epoch)
		}
	}
}

// Long-run sanity at budget level: 10,000 constant phones.
// Spec: 50% of pool in ~8.9 years. r_max does not bind at this scale
// (r ~260 uzer0 < 1,500), so paid ~= budget each day.
func TestLongRunHalfPool(t *testing.T) {
	c, _ := newTestCore()
	nEma := int64(10_000) * Scale
	half := PoolGenesis / 2
	dayHalf := -1
	for day := 1; day <= 365*12; day++ {
		b := c.Budget(nEma, day%7 == 0)
		if day%7 == 0 {
			c.PrevWeekB = b
		}
		c.Pool -= b
		if c.Pool <= half {
			dayHalf = day
			break
		}
	}
	years := float64(dayHalf) / 365
	if dayHalf < 0 || years < 8 || years > 10 {
		t.Fatalf("pool half at day %d (%.2f years), want ~8.9y", dayHalf, years)
	}
}

// Audit round 1, A2 regression: an app assembled WITHOUT injecting a
// proof verifier must accept no batch and pay no emission; a nil
// verifier rejects too. Only explicit injection enables mining.
func TestDefaultVerifierRejectsAll(t *testing.T) {
	for _, nilVerifier := range []bool{false, true} {
		c, err := NewCore(DefaultParams())
		if err != nil {
			t.Fatal(err)
		}
		if nilVerifier {
			c.VerifyProof = nil
		}
		if err := c.CreateAccount("wallet-a2", nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := c.RegisterDevice("device-a2", "wallet-a2", Mobile, AttestationValid); err != nil {
			t.Fatal(err)
		}
		err = c.SubmitBatch(Batch{
			DeviceID: "device-a2", Wallet: "wallet-a2", Epoch: 1,
			WindowStart: dayStart, WindowEnd: dayStart + 8*3600,
			Quantity: 57_600, Proof: []byte("forged"), Nonce: 1,
		}, dayStart, dayEnd)
		if err != ErrBadProof {
			t.Fatalf("nilVerifier=%v: forged batch err = %v, want ErrBadProof", nilVerifier, err)
		}
		res, err := c.CloseEpoch(1, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Paid != 0 || len(res.Payments) != 0 {
			t.Fatalf("nilVerifier=%v: paid %d with no verifier, want 0", nilVerifier, res.Paid)
		}
		if !c.CheckSupply() {
			t.Fatal("supply broken")
		}
	}
}
