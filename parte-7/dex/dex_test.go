package dex

import (
	"testing"

	zerocore "zer0core"
	"zer0emission/emission"
)

const Z = zerocore.Uzer0PerZer0
const U = UusdtPerUsdt

// setup seeds a 950,000 ZER0 / 950,000 USDT pool (price 1.00).
// With reserveZ=950k, selling 50k gives execution price exactly
// 0.95 (drop 5%) and selling 237.5k gives exactly 0.80 (drop 20%).
func setup(t *testing.T) (*Chain, *emission.Miner) {
	t.Helper()
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	lp, err := c.Vault.Emission.AddMiner("lp-phone")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Vault.Emission.Hybrid.FundForTest(lp.Address, 950_000*Z); err != nil {
		t.Fatal(err)
	}
	if err := c.MintUsdtForTest(lp.Address, 950_000*U); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddLiquidity(lp, 950_000*Z, 950_000*U); err != nil {
		t.Fatal(err)
	}
	seller, err := c.Vault.Emission.AddMiner("seller-phone")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Vault.Emission.Hybrid.FundForTest(seller.Address, 300_000*Z); err != nil {
		t.Fatal(err)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado no setup")
	}
	return c, seller
}

func TestNormalSwapNoShield(t *testing.T) {
	c, seller := setup(t)
	r, err := c.QuoteSell(seller, 100*Z)
	if err != nil {
		t.Fatal(err)
	}
	if r.DropBps >= ShieldStartBps || r.ShieldFeeUzer0 != 0 {
		t.Fatalf("swap normal pagou shield: drop=%dbps fee=%d", r.DropBps, r.ShieldFeeUzer0)
	}
	// base fee 0.30% of 100 = 0.3 ZER0; out just under 99.7 USDT
	if r.BaseFeeUzer0 != 300_000 {
		t.Fatalf("base fee=%d, esperado 300000 uzer0", r.BaseFeeUzer0)
	}
	before := c.UsdtBalance(seller.Address)
	done, err := c.ExecuteSell(seller, r.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if done != r {
		t.Fatal("executado difere do recibo")
	}
	if got := c.UsdtBalance(seller.Address) - before; got != r.UsdtOutUusdt {
		t.Fatalf("usdt recebido=%d recibo=%d", got, r.UsdtOutUusdt)
	}
	if r.UsdtOutUusdt < 99*U || r.UsdtOutUusdt > 100*U {
		t.Fatalf("out fora do esperado: %d", r.UsdtOutUusdt)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
	t.Logf("swap 100 ZER0 -> %d uUSDT, shield 0, base %d uzer0", r.UsdtOutUusdt, r.BaseFeeUzer0)
}

func TestDump5PercentPays50(t *testing.T) {
	c, seller := setup(t)
	r, err := c.QuoteSell(seller, 50_000*Z)
	if err != nil {
		t.Fatal(err)
	}
	if r.DropBps != 500 {
		t.Fatalf("drop=%dbps, esperado 500 (5%%)", r.DropBps)
	}
	if r.ShieldFeeBps != 5_000 || r.ShieldFeeUzer0 != 25_000*Z {
		t.Fatalf("shield=%dbps %d uzer0, esperado 50%% = 25000 ZER0", r.ShieldFeeBps, r.ShieldFeeUzer0)
	}
	if r.BurnUzer0 != 12_500*Z || r.ToLPUzer0 != 12_500*Z {
		t.Fatalf("burn/LP=%d/%d, esperado 12500/12500 ZER0", r.BurnUzer0, r.ToLPUzer0)
	}
	// no confirmation, no execution
	if _, err := c.ExecuteSell(seller, r.ID, false); err != ErrConfirmShield {
		t.Fatalf("sem confirmacao deveria recusar, err=%v", err)
	}
	balBefore, _ := c.Vault.Emission.Balance(seller.Address)
	done, err := c.ExecuteSell(seller, r.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if done != r {
		t.Fatal("executado difere do recibo")
	}
	balAfter, _ := c.Vault.Emission.Balance(seller.Address)
	if balBefore-balAfter != 50_000*Z {
		t.Fatalf("vendedor perdeu %d, esperado 50000 ZER0", balBefore-balAfter)
	}
	if c.Info().BurnedUzer0 != 12_500*Z {
		t.Fatalf("burn=%d, esperado 12500 ZER0", c.Info().BurnedUzer0)
	}
	if c.CirculatingUzer0() != zerocore.SupplyTotal-12_500*Z {
		t.Fatal("circulante nao caiu pelo burn")
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado com burn")
	}
	t.Logf("dump 5%%: fee 25000 ZER0 (burn 12500 + LP 12500), out %d uUSDT", r.UsdtOutUusdt)
}

func TestDump20PercentPays100Cap(t *testing.T) {
	c, seller := setup(t)
	r, err := c.QuoteSell(seller, 237_500*Z)
	if err != nil {
		t.Fatal(err)
	}
	if r.DropBps != 2_000 {
		t.Fatalf("drop=%dbps, esperado 2000 (20%%)", r.DropBps)
	}
	if r.ShieldFeeBps != 10_000 || r.ShieldFeeUzer0 != 237_500*Z {
		t.Fatalf("shield=%dbps, esperado teto 100%%", r.ShieldFeeBps)
	}
	if r.UsdtOutUusdt != 0 || r.NetInUzer0 != 0 {
		t.Fatalf("dump 20%% deveria sair com 0, out=%d net=%d", r.UsdtOutUusdt, r.NetInUzer0)
	}
	if _, err := c.ExecuteSell(seller, r.ID, true); err != nil {
		t.Fatal(err)
	}
	if c.Info().BurnedUzer0 != 118_750*Z {
		t.Fatalf("burn=%d, esperado 118750 ZER0", c.Info().BurnedUzer0)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
	t.Logf("dump 20%%: fee 100%% teto, burn 118750 ZER0, out 0")
}

func TestReceiptStaleAndExact(t *testing.T) {
	c, seller := setup(t)
	r1, err := c.QuoteSell(seller, 50_000*Z)
	if err != nil {
		t.Fatal(err)
	}
	// another trade moves the pool -> receipt stale
	r2, err := c.QuoteSell(seller, 100*Z)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteSell(seller, r2.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteSell(seller, r1.ID, true); err != ErrStaleReceipt {
		t.Fatalf("recibo velho deveria recusar, err=%v", err)
	}
	// fresh receipt executes exactly as quoted
	r3, err := c.QuoteSell(seller, 50_000*Z)
	if err != nil {
		t.Fatal(err)
	}
	usdtBefore := c.UsdtBalance(seller.Address)
	done, err := c.ExecuteSell(seller, r3.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if done != r3 || c.UsdtBalance(seller.Address)-usdtBefore != r3.UsdtOutUusdt {
		t.Fatal("recibo previo != executado")
	}
	// receipt is single-use
	if _, err := c.ExecuteSell(seller, r3.ID, true); err != ErrNoReceipt {
		t.Fatalf("reuso de recibo deveria recusar, err=%v", err)
	}
}

func TestLiquidityLockedForever(t *testing.T) {
	c, seller := setup(t)
	if err := c.RemoveLiquidity(seller, 1); err != ErrLiquidityLocked {
		t.Fatalf("remocao deveria ser impossivel, err=%v", err)
	}
	if !c.Info().LiquidityLocked || c.Info().TotalShares == 0 {
		t.Fatal("info deveria mostrar liquidez travada com shares")
	}
}

func TestVaultDiscountNeverTouchesShield(t *testing.T) {
	c, seller := setup(t)
	// lock 81,000 ZER0 -> Vault Power 10x -> 50% base-fee discount
	if err := c.Vault.Lock(seller, 81_000*Z); err != nil {
		t.Fatal(err)
	}
	info, err := c.Vault.Info(seller.Address)
	if err != nil {
		t.Fatal(err)
	}
	if info.FeeDiscountBps != 5_000 {
		t.Fatalf("desconto=%dbps, esperado 5000 (50%%)", info.FeeDiscountBps)
	}
	r, err := c.QuoteSell(seller, 50_000*Z)
	if err != nil {
		t.Fatal(err)
	}
	if r.ShieldFeeBps != 5_000 || r.ShieldFeeUzer0 != 25_000*Z {
		t.Fatalf("whale furou o shield: %dbps %d", r.ShieldFeeBps, r.ShieldFeeUzer0)
	}
	if r.BaseFeeBps != 15 {
		t.Fatalf("base fee com desconto=%dbps, esperado 15 (metade de 30)", r.BaseFeeBps)
	}
	t.Logf("whale 10x: shield intacto 50%%, base fee 30->15bps")
}

func TestBuyNoShieldAndShieldStaysUp(t *testing.T) {
	c, seller := setup(t)
	// dump 5% first
	r, err := c.QuoteSell(seller, 50_000*Z)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteSell(seller, r.ID, true); err != nil {
		t.Fatal(err)
	}
	// market now below reference: even a small sell keeps shield up
	small, err := c.QuoteSell(seller, 100*Z)
	if err != nil {
		t.Fatal(err)
	}
	if small.ShieldFeeBps == 0 {
		t.Fatalf("shield deveria continuar armado apos dump, drop=%dbps", small.DropBps)
	}
	// buy never pays shield
	if err := c.MintUsdtForTest(seller.Address, 10_000*U); err != nil {
		t.Fatal(err)
	}
	bq, err := c.QuoteBuy(seller, 10_000*U)
	if err != nil {
		t.Fatal(err)
	}
	balBefore, _ := c.Vault.Emission.Balance(seller.Address)
	if _, err := c.ExecuteBuy(seller, bq.ID); err != nil {
		t.Fatal(err)
	}
	balAfter, _ := c.Vault.Emission.Balance(seller.Address)
	if balAfter-balBefore != bq.Zer0OutUzer0 {
		t.Fatal("compra executada difere do recibo")
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
	t.Logf("pos-dump: venda pequena shield=%dbps; compra 10000 USDT -> %d uzer0 sem shield",
		small.ShieldFeeBps, bq.Zer0OutUzer0)
}

func TestCoordinatedDumpPoolNeverNegative(t *testing.T) {
	c, seller := setup(t)
	// 10 coordinated dumps of 20k each: shield escalates, pool holds
	for i := 0; i < 10; i++ {
		r, err := c.QuoteSell(seller, 20_000*Z)
		if err != nil {
			// seller may run out of liquid after fees; that is fine
			break
		}
		if r.ShieldFeeBps > ShieldCapBps {
			t.Fatalf("taxa acima do teto: %dbps", r.ShieldFeeBps)
		}
		if _, err := c.ExecuteSell(seller, r.ID, true); err != nil {
			t.Fatal(err)
		}
		info := c.Info()
		if info.ReserveZer0Uzer0 < 0 || info.ReserveUsdtUusdt < 0 {
			t.Fatal("pool negativa")
		}
		if !c.CheckSupply() {
			t.Fatal("supply quebrado no dump coordenado")
		}
	}
	info := c.Info()
	t.Logf("dump coordenado: reserva Z=%d U=%d burn=%d spot=%d ref=%d",
		info.ReserveZer0Uzer0, info.ReserveUsdtUusdt, info.BurnedUzer0,
		info.SpotScaled, info.ReferenceScaled)
}

// Audit round 1, C1 regression: the exact attack that drained the
// pool. Honest quote 1,000 USDT -> ~995.95 ZER0; attacker tampers
// the receipt copy to 900,000 ZER0. Execution is by ID from state,
// so the tampered copy buys nothing: exactly the quoted amount
// moves, reuse and unknown IDs fail, another buyer cannot execute.
func TestBuyReceiptTamperAttackFails(t *testing.T) {
	c, seller := setup(t)
	if err := c.MintUsdtForTest(seller.Address, 1_000*U); err != nil {
		t.Fatal(err)
	}
	q, err := c.QuoteBuy(seller, 1_000*U)
	if err != nil {
		t.Fatal(err)
	}
	if q.Zer0OutUzer0 < 990*Z || q.Zer0OutUzer0 > 1_000*Z {
		t.Fatalf("cotacao honesta inesperada: %d uzer0", q.Zer0OutUzer0)
	}
	forged := q
	forged.Zer0OutUzer0 = 900_000 * Z // C1 attack payload
	forged.UsdtInUusdt = 1
	_ = forged // no API accepts caller values anymore; ID only

	other, err := c.Vault.Emission.AddMiner("attacker-phone")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteBuy(other, q.ID); err != ErrNotOwner {
		t.Fatalf("outro comprador executou: err=%v", err)
	}
	if _, err := c.ExecuteBuy(seller, 999_999); err != ErrNoReceipt {
		t.Fatalf("ID inexistente executou: err=%v", err)
	}
	before, _ := c.Vault.Emission.Balance(seller.Address)
	done, err := c.ExecuteBuy(seller, q.ID)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := c.Vault.Emission.Balance(seller.Address)
	if after-before != q.Zer0OutUzer0 || done.Zer0OutUzer0 != q.Zer0OutUzer0 {
		t.Fatalf("executado %d, cotado %d: adulteracao vazou", after-before, q.Zer0OutUzer0)
	}
	if _, err := c.ExecuteBuy(seller, q.ID); err != ErrNoReceipt {
		t.Fatalf("reuso de recibo executou: err=%v", err)
	}
	if c.Info().ReserveZer0Uzer0 < 940_000*Z {
		t.Fatalf("pool drenada: reserva %d", c.Info().ReserveZer0Uzer0)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
}
