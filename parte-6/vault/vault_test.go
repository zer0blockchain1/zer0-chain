package vault

import (
	"errors"
	"fmt"
	"math"
	"testing"

	zerocore "zer0core"
	"zer0emission/emission"
)

const z = zerocore.Uzer0PerZer0

func setup(t *testing.T, miners int) (*Chain, []*emission.Miner) {
	t.Helper()
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var ms []*emission.Miner
	for i := 0; i < miners; i++ {
		m, err := c.Emission.AddMiner(fmt.Sprintf("device-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		ms = append(ms, m)
	}
	return c, ms
}

// fund gives liquid ZER0 from treasury (devnet test faucet, Part 3).
func fund(t *testing.T, c *Chain, m *emission.Miner, zer0 int64) {
	t.Helper()
	if err := c.Emission.Hybrid.FundForTest(m.Address, zer0*z); err != nil {
		t.Fatal(err)
	}
}

func info(t *testing.T, c *Chain, addr string) Info {
	t.Helper()
	i, err := c.Info(addr)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestVaultPowerFormulaAndCap(t *testing.T) {
	cases := []struct{ lockedZer0, wantBps int64 }{
		{0, 10_000},          // 1x
		{250, 15_000},        // 1+sqrt(.25)=1.5x
		{1_000, 20_000},      // 2x
		{9_000, 40_000},      // 4x
		{81_000, 100_000},    // 10x exactly
		{1_000_000, 100_000}, // cap holds
	}
	for _, tc := range cases {
		if got := VaultPowerBps(tc.lockedZer0 * z); got != tc.wantBps {
			t.Fatalf("locked %d: power %d bps, esperado %d", tc.lockedZer0, got, tc.wantBps)
		}
	}
}

func TestLockUnlockInstantWithinLimit(t *testing.T) {
	c, ms := setup(t, 2)
	alice := ms[0]
	fund(t, c, alice, 5_000)
	if err := c.Lock(alice, 4_000*z); err != nil {
		t.Fatal(err)
	}
	i := info(t, c, alice.Address)
	if i.LiquidUzer0 != 1_000*z || i.LockedUzer0 != 4_000*z {
		t.Fatalf("apos lock: %+v", i)
	}
	if i.VaultPowerBps != 30_000 { // 1+sqrt(4)=3x
		t.Fatalf("power %d, esperado 30000", i.VaultPowerBps)
	}
	// Default limit 1,000/day: unlock 600 instant, another 600
	// would exceed remaining 400 -> cooldown, nothing moves.
	if err := c.Unlock(alice, 600*z); err != nil {
		t.Fatal(err)
	}
	if err := c.Unlock(alice, 600*z); err != nil {
		t.Fatal(err)
	}
	i = info(t, c, alice.Address)
	if i.LiquidUzer0 != 1_600*z || i.LockedUzer0 != 3_400*z || i.Pending == nil {
		t.Fatalf("cooldown nao segurou: %+v", i)
	}
	if !c.CheckSupply() {
		t.Fatal("supply violado")
	}
	// Over-lock and bad amounts refuse.
	if err := c.Lock(alice, 999_999*z); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("over-lock: %v", err)
	}
	if err := c.Unlock(alice, 0); !errors.Is(err, ErrBadAmount) {
		t.Fatalf("zero: %v", err)
	}
}

func TestCooldown24hAndCancel(t *testing.T) {
	c, ms := setup(t, 1)
	alice := ms[0]
	fund(t, c, alice, 10_000)
	if err := c.SetDailyLimit(alice, 100*z); err != nil {
		t.Fatal(err)
	}
	if err := c.Lock(alice, 10_000*z); err != nil {
		t.Fatal(err)
	}
	if err := c.Unlock(alice, 5_000*z); err != nil { // > limit -> pending
		t.Fatal(err)
	}
	if err := c.ExecutePending(alice); !errors.Is(err, ErrCooldown) {
		t.Fatalf("executou antes das 24h: %v", err)
	}
	// Cancel is the anti-theft brake.
	if err := c.CancelPending(alice); err != nil {
		t.Fatal(err)
	}
	if i := info(t, c, alice.Address); i.LockedUzer0 != 10_000*z || i.Pending != nil {
		t.Fatalf("cancel nao segurou fundos: %+v", i)
	}
	// Request again, wait 24h, execute.
	if err := c.Unlock(alice, 5_000*z); err != nil {
		t.Fatal(err)
	}
	if err := c.Advance(CooldownSeconds - 1); err != nil {
		t.Fatal(err)
	}
	if err := c.ExecutePending(alice); !errors.Is(err, ErrCooldown) {
		t.Fatalf("executou 1s antes: %v", err)
	}
	if err := c.Advance(1); err != nil {
		t.Fatal(err)
	}
	if err := c.ExecutePending(alice); err != nil {
		t.Fatal(err)
	}
	i := info(t, c, alice.Address)
	if i.LiquidUzer0 != 5_000*z || i.LockedUzer0 != 5_000*z {
		t.Fatalf("apos cooldown: %+v", i)
	}
	if !c.CheckSupply() {
		t.Fatal("supply violado")
	}
}

func TestGuardianReleaseOnlyToOwner(t *testing.T) {
	c, ms := setup(t, 3)
	alice, guardian, stranger := ms[0], ms[1], ms[2]
	fund(t, c, alice, 10_000)
	if err := c.SetDailyLimit(alice, 100*z); err != nil {
		t.Fatal(err)
	}
	if err := c.SetGuardian(alice, guardian.Address); err != nil {
		t.Fatal(err)
	}
	if err := c.Lock(alice, 10_000*z); err != nil {
		t.Fatal(err)
	}
	if err := c.Unlock(alice, 8_000*z); err != nil { // pending
		t.Fatal(err)
	}
	// Stranger cannot approve; guardian cannot be bypassed.
	if err := c.GuardianApprove(stranger, alice.Address); !errors.Is(err, ErrNotGuardian) {
		t.Fatalf("estranho aprovou: %v", err)
	}
	guardianBefore, _ := c.Emission.Balance(guardian.Address)
	if err := c.GuardianApprove(guardian, alice.Address); err != nil {
		t.Fatal(err)
	}
	i := info(t, c, alice.Address)
	if i.LiquidUzer0 != 8_000*z || i.LockedUzer0 != 2_000*z {
		t.Fatalf("guardian release: %+v", i)
	}
	if bal, _ := c.Emission.Balance(guardian.Address); bal != guardianBefore {
		t.Fatal("guardian recebeu fundos (proibido)")
	}
	if !c.CheckSupply() {
		t.Fatal("supply violado")
	}
}

func TestNoInfiniteApprovalsFiniteAllowance(t *testing.T) {
	c, ms := setup(t, 3)
	alice, spender, shop := ms[0], ms[1], ms[2]
	fund(t, c, alice, 5_000)
	if err := c.Lock(alice, 5_000*z); err != nil {
		t.Fatal(err)
	}
	if err := c.Approve(alice, spender.Address, math.MaxInt64); !errors.Is(err, ErrInfiniteApprove) {
		t.Fatalf("aprovacao infinita aceita: %v", err)
	}
	if err := c.Approve(alice, spender.Address, 300*z); err != nil {
		t.Fatal(err)
	}
	if err := c.SpendFromAllowance(spender, alice.Address, shop.Address, 200*z); err != nil {
		t.Fatal(err)
	}
	// Remaining allowance is 100: 200 more must refuse.
	if err := c.SpendFromAllowance(spender, alice.Address, shop.Address, 200*z); !errors.Is(err, ErrAllowanceShort) {
		t.Fatalf("allowance nao decrementou: %v", err)
	}
	if bal, _ := c.Emission.Balance(shop.Address); bal != 200*z {
		t.Fatalf("loja recebeu %d", bal)
	}
	if i := info(t, c, alice.Address); i.LockedUzer0 != 4_800*z {
		t.Fatalf("locked %+v", i)
	}
	if !c.CheckSupply() {
		t.Fatal("supply violado")
	}
}

func TestSpendFromVaultDailyLimitResetsNextDay(t *testing.T) {
	c, ms := setup(t, 2)
	alice, bob := ms[0], ms[1]
	fund(t, c, alice, 3_000)
	if err := c.SetDailyLimit(alice, 500*z); err != nil {
		t.Fatal(err)
	}
	if err := c.Lock(alice, 3_000*z); err != nil {
		t.Fatal(err)
	}
	if err := c.SpendFromVault(alice, bob.Address, 500*z); err != nil {
		t.Fatal(err)
	}
	if bal, _ := c.Emission.Balance(bob.Address); bal != 500*z {
		t.Fatalf("bob %d", bal)
	}
	// Limit exhausted today: next spend goes to cooldown with
	// destination fixed; cancel it and wait for tomorrow instead.
	if err := c.SpendFromVault(alice, bob.Address, 1*z); err != nil {
		t.Fatal(err)
	}
	if i := info(t, c, alice.Address); i.Pending == nil || i.Pending.To != bob.Address {
		t.Fatalf("pending sem destino fixo: %+v", i.Pending)
	}
	if err := c.CancelPending(alice); err != nil {
		t.Fatal(err)
	}
	if err := c.Advance(86_400); err != nil {
		t.Fatal(err)
	}
	if err := c.SpendFromVault(alice, bob.Address, 500*z); err != nil {
		t.Fatal(err)
	}
	if bal, _ := c.Emission.Balance(bob.Address); bal != 1_000*z {
		t.Fatalf("bob dia 2: %d", bal)
	}
	if !c.CheckSupply() {
		t.Fatal("supply violado")
	}
}

// The core economic test: 100 identical phones mine one day.
// One locks 81,000 ZER0 (Vault Power 10x) and registers 20
// referrals. Her emission weight caps at 1.25x, she earns more
// than the others, and the TOTAL paid is identical to the same
// day with no vaults at all: weight only redistributes.
func TestWeightRedistributesTotalIdentical(t *testing.T) {
	run := func(withVault bool) (total int64, whale, other int64, weight int64) {
		c, ms := setup(t, 100)
		if withVault {
			fund(t, c, ms[0], 81_000)
			if err := c.Lock(ms[0], 81_000*z); err != nil {
				t.Fatal(err)
			}
			for i := 1; i <= 20; i++ {
				if err := c.RegisterReferral(ms[0], ms[i].Address); err != nil {
					t.Fatal(err)
				}
			}
			i := info(t, c, ms[0].Address)
			if i.VaultPowerBps != 100_000 {
				t.Fatalf("power %d, esperado 10x", i.VaultPowerBps)
			}
			weight = i.EmissionWeightBps
		}
		for _, m := range ms {
			if err := c.Emission.Mine(m, 8); err != nil {
				t.Fatal(err)
			}
		}
		rep, err := c.CloseDay()
		if err != nil {
			t.Fatal(err)
		}
		if !c.CheckSupply() {
			t.Fatal("supply violado")
		}
		whale, _ = c.Emission.Balance(ms[0].Address)
		other, _ = c.Emission.Balance(ms[50].Address)
		if withVault {
			whale -= 0 // locked 81k is not liquid; balance is emission only
		}
		return rep.PaidUzer0, whale, other, weight
	}
	totalPlain, plainWhale, plainOther, _ := run(false)
	totalVault, vaultWhale, vaultOther, weight := run(true)

	if weight != 12_500 {
		t.Fatalf("peso %d bps, esperado teto 12500 (1.25x)", weight)
	}
	if totalPlain != totalVault {
		t.Fatalf("total mudou com peso: sem vault %d, com vault %d", totalPlain, totalVault)
	}
	if plainWhale != 86_400_000 || plainOther != 86_400_000 {
		t.Fatalf("vetor base quebrou: %d %d", plainWhale, plainOther)
	}
	if vaultWhale <= plainWhale || vaultOther >= plainOther {
		t.Fatalf("peso nao redistribuiu: whale %d (base %d), outro %d (base %d)",
			vaultWhale, plainWhale, vaultOther, plainOther)
	}
	t.Logf("total identico %d uzer0; whale 1.25x=%d, outro=%d, base=86400000",
		totalVault, vaultWhale, vaultOther)
}

func TestReferralRulesAndWeightSplit(t *testing.T) {
	c, ms := setup(t, 20)
	alice := ms[0]
	if err := c.RegisterReferral(alice, alice.Address); !errors.Is(err, ErrSelfReferral) {
		t.Fatalf("self referral: %v", err)
	}
	for i := 1; i <= 15; i++ {
		if err := c.RegisterReferral(alice, ms[i].Address); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.RegisterReferral(alice, ms[1].Address); !errors.Is(err, ErrReferralExists) {
		t.Fatalf("referral duplicado: %v", err)
	}
	// 15 referrals = +0.15x exactly, no vault locked.
	if i := info(t, c, alice.Address); i.EmissionWeightBps != 11_500 {
		t.Fatalf("peso referral %d, esperado 11500", i.EmissionWeightBps)
	}
	// Lock 1,000 (power 2x): vault adds (10000/90000)*1000=111bps.
	fund(t, c, alice, 1_000)
	if err := c.Lock(alice, 1_000*z); err != nil {
		t.Fatal(err)
	}
	if i := info(t, c, alice.Address); i.EmissionWeightBps != 11_611 {
		t.Fatalf("peso vault+referral %d, esperado 11611", i.EmissionWeightBps)
	}
	if !c.CheckSupply() {
		t.Fatal("supply violado")
	}
}
