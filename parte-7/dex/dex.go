// Package dex is ZER0 Part 7: the native DEX + AntiDump Shield,
// integrated with Parts 1-6 (core, devnet, hybrid accounts, Ghost,
// live emission, Vault).
//
// Rules implemented (plan Part 7 + master dossier):
//
//   - One pool, ZER0/USDT, constant product x*y=k. USDT here is a
//     simulated balance (6 decimals); the real asset arrives via
//     Noble IBC in the Cosmos integration. No third-party exchange.
//   - Liquidity is locked FOREVER: AddLiquidity mints LP shares as
//     a public record of who provided, but there is no removal
//     path. RemoveLiquidity always fails. Rug by pulling liquidity
//     is impossible by construction.
//   - AntiDump Shield, continuous, on ZER0 sells only:
//     drop = 1 - executionPrice/referencePrice, where the
//     execution price is what the gross sell would get from the
//     pool and the reference is the ATH Ratchet:
//     max(TWAP 1h, ATH 24h decayed 0.1%/h, max 5%/24h).
//     drop < 1%  -> shield fee 0
//     drop >= 1% -> shield fee = drop x 10, capped at 100%
//     of the amount sold. Fee proceeds: 50% burn, 50% to LP
//     (added to the ZER0 reserve, raising k for everyone).
//     Measuring the drop on the execution price means the dumper
//     pays for the damage in the same trade, and a market already
//     down vs the reference keeps the shield up for followers.
//   - Receipt before selling: QuoteSell returns the exact receipt
//     (shield fee, base fee, burn, LP, net in, USDT out). The
//     sell only executes against that receipt, with explicit
//     confirmation when the shield fee is non-zero, and only if
//     pool state has not moved since the quote. What the receipt
//     says is exactly what executes.
//   - Base swap fee 0.30% on both directions, staying in the pool.
//     Vault Power discounts the BASE fee up to 50% (Part 6
//     FeeDiscountBps). The discount never touches the Shield fee:
//     no amount of locked ZER0 buys a cheaper dump.
//
// Supply accounting: pool ZER0 reserve and burned ZER0 live in
// dedicated core accounts, so the Part 1 invariant (accounts +
// mining pool + treasury == 1B) keeps holding with burn visible
// as balance of the burn account. Circulating supply falls by
// exactly the burned amount.
package dex

import (
	"errors"
	"math/big"
	"sort"

	zerocore "zer0core"
	"zer0emission/emission"
	"zer0vault/vault"
)

const (
	PoolAddress = "zer0dexpool000000000000000000000000000000"
	BurnAddress = "zer0burn0000000000000000000000000000000000"

	UusdtPerUsdt int64 = 1_000_000 // simulated USDT, 6 decimals

	BaseFeeBps     int64 = 30     // 0.30%
	ShieldStartBps int64 = 100    // drop >= 1% arms the shield
	ShieldMult     int64 = 10     // fee = drop x 10
	ShieldCapBps   int64 = 10_000 // 100%
	BurnShareBps   int64 = 5_000  // 50% of shield fee burns, 50% to LP

	priceScale int64 = 1_000_000 // prices stored as uUSDT per ZER0 x 1e6
)

var (
	ErrBadAmount       = errors.New("valor deve ser positivo")
	ErrInsufficient    = errors.New("saldo insuficiente")
	ErrNoLiquidity     = errors.New("pool sem liquidez")
	ErrLiquidityLocked = errors.New("liquidez travada para sempre: remocao impossivel")
	ErrNoReceipt       = errors.New("recibo nao encontrado; faca uma cotacao antes")
	ErrStaleReceipt    = errors.New("pool mudou desde o recibo; faca um novo QuoteSell")
	ErrConfirmShield   = errors.New("taxa do Shield exige confirmacao explicita do recibo")
	ErrNotOwner        = errors.New("operacao exige as chaves do dono")
	ErrAccountNotFound = errors.New("conta nao encontrada")
)

type observation struct {
	at    int64 // unix seconds
	price int64 // scaled
}

// Receipt is the exact pre-sell quote. Executing it moves exactly
// these amounts, or fails stale.
type Receipt struct {
	ID               uint64
	Seller           string
	AmountInUzer0    int64 // gross ZER0 sold
	DropBps          int64 // execution drop vs reference
	ShieldFeeBps     int64
	ShieldFeeUzer0   int64
	BurnUzer0        int64
	ToLPUzer0        int64
	BaseFeeBps       int64 // after Vault discount
	BaseFeeUzer0     int64
	NetInUzer0       int64 // what actually enters the curve
	UsdtOutUusdt     int64
	RefPriceScaled   int64
	ExecPriceScaled  int64
	SpotBeforeScaled int64
	SpotAfterScaled  int64
	version          uint64
}

// BuyReceipt is the exact pre-buy quote (no shield on buys).
// Audit C1: stored in state at quote time and executed ONLY by ID,
// exactly like sell receipts. No caller-supplied value is ever
// accepted at execution; a tampered copy of this struct buys nothing.
type BuyReceipt struct {
	ID               uint64
	Buyer            string
	UsdtInUusdt      int64
	BaseFeeBps       int64
	BaseFeeUusdt     int64
	NetInUusdt       int64
	Zer0OutUzer0     int64
	SpotBeforeScaled int64
	SpotAfterScaled  int64
	version          uint64
}

// Info is the public pool query.
type Info struct {
	ReserveZer0Uzer0 int64
	ReserveUsdtUusdt int64
	SpotScaled       int64
	ReferenceScaled  int64
	TotalShares      int64
	BurnedUzer0      int64
	LiquidityLocked  bool
}

// Chain wraps the Part 6 vault chain with the DEX pool.
type Chain struct {
	Vault *vault.Chain

	reserveZ    int64 // mirrors PoolAddress liquid balance
	reserveU    int64
	shares      map[string]int64
	totalShares int64
	usdt        map[string]int64
	obs         []observation
	receipts    map[uint64]Receipt
	buyReceipts map[uint64]BuyReceipt
	nextID      uint64
	version     uint64
}

func New() (*Chain, error) {
	v, err := vault.New()
	if err != nil {
		return nil, err
	}
	c := &Chain{
		Vault:    v,
		shares:   map[string]int64{},
		usdt:     map[string]int64{},
		receipts: map[uint64]Receipt{}, buyReceipts: map[uint64]BuyReceipt{},
	}
	core := c.core()
	for _, addr := range []string{PoolAddress, BurnAddress} {
		if _, ok := core.Accounts[addr]; !ok {
			if err := core.CreateAccount(addr, nil, nil); err != nil {
				return nil, err
			}
		}
	}
	return c, nil
}

func (c *Chain) core() *zerocore.Core {
	return c.Vault.Emission.Hybrid.Dev.Core
}

func (c *Chain) Now() int64 { return c.Vault.Now() }

// Advance moves the shared clock (closing emission epochs, Part 5).
func (c *Chain) Advance(seconds int64) error { return c.Vault.Advance(seconds) }

func (c *Chain) CheckSupply() bool { return c.Vault.CheckSupply() }

func (c *Chain) UsdtBalance(addr string) int64 { return c.usdt[addr] }

func (c *Chain) account(addr string) (*zerocore.Account, error) {
	acc, ok := c.core().Accounts[addr]
	if !ok {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

// SpotScaled is uUSDT per ZER0 x 1e6, 0 when pool is empty.
func (c *Chain) SpotScaled() int64 {
	if c.reserveZ == 0 {
		return 0
	}
	return mulDiv(c.reserveU, priceScale, c.reserveZ)
}

func (c *Chain) recordObs() {
	if p := c.SpotScaled(); p > 0 {
		c.obs = append(c.obs, observation{at: c.Now(), price: p})
		// keep 48h
		cut := c.Now() - 48*3600
		i := sort.Search(len(c.obs), func(i int) bool { return c.obs[i].at >= cut })
		c.obs = append([]observation{}, c.obs[i:]...)
	}
}

// ReferenceScaled is the ATH Ratchet: max(TWAP 1h, ATH 24h decayed
// 0.1%/h capped at 5%). Falls back to spot with no history.
func (c *Chain) ReferenceScaled() int64 {
	now := c.Now()
	var ath int64
	for _, o := range c.obs {
		if o.at < now-24*3600 {
			continue
		}
		hours := (now - o.at) / 3600
		decayBps := hours * 10 // 0.1%/h
		if decayBps > 500 {
			decayBps = 500 // max 5%/24h
		}
		decayed := o.price * (10_000 - decayBps) / 10_000
		if decayed > ath {
			ath = decayed
		}
	}
	// TWAP over the last hour: weight each price by how long it held.
	var twap int64
	start := now - 3600
	var weighted, totalW int64
	for i, o := range c.obs {
		end := now
		if i+1 < len(c.obs) {
			end = c.obs[i+1].at
		}
		s := o.at
		if s < start {
			s = start
		}
		if end <= s {
			continue
		}
		w := end - s
		weighted += o.price * w
		totalW += w
	}
	if totalW > 0 {
		twap = weighted / totalW
	}
	ref := ath
	if twap > ref {
		ref = twap
	}
	if ref == 0 {
		ref = c.SpotScaled()
	}
	return ref
}

// AddLiquidity locks ZER0+USDT into the pool FOREVER and records
// LP shares. There is no removal path.
func (c *Chain) AddLiquidity(m *emission.Miner, zer0Uzer0, usdtUusdt int64) (int64, error) {
	if zer0Uzer0 <= 0 || usdtUusdt <= 0 {
		return 0, ErrBadAmount
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return 0, err
	}
	if acc.LiquidUzer0 < zer0Uzer0 || c.usdt[m.Address] < usdtUusdt {
		return 0, ErrInsufficient
	}
	var minted int64
	if c.totalShares == 0 {
		minted = isqrt(zer0Uzer0 / 1000 * (usdtUusdt / 1000)) // scaled sqrt, record only
		if minted == 0 {
			minted = 1
		}
	} else {
		byZ := mulDiv(zer0Uzer0, c.totalShares, c.reserveZ)
		byU := mulDiv(usdtUusdt, c.totalShares, c.reserveU)
		minted = byZ
		if byU < minted {
			minted = byU
		}
	}
	acc.LiquidUzer0 -= zer0Uzer0
	c.core().Accounts[PoolAddress].LiquidUzer0 += zer0Uzer0
	c.usdt[m.Address] -= usdtUusdt
	c.reserveZ += zer0Uzer0
	c.reserveU += usdtUusdt
	c.shares[m.Address] += minted
	c.totalShares += minted
	c.version++
	c.recordObs()
	return minted, nil
}

// RemoveLiquidity always fails: liquidity is locked forever.
func (c *Chain) RemoveLiquidity(m *emission.Miner, shares int64) error {
	return ErrLiquidityLocked
}

func (c *Chain) Shares(addr string) int64 { return c.shares[addr] }

// baseFeeBps applies the Vault Power discount (up to 50%) to the
// base fee only. The Shield fee is never discounted.
func (c *Chain) baseFeeBps(addr string) int64 {
	info, err := c.Vault.Info(addr)
	if err != nil {
		return BaseFeeBps
	}
	return BaseFeeBps * (10_000 - info.FeeDiscountBps) / 10_000
}

// QuoteSell computes the exact receipt for selling amountIn ZER0.
func (c *Chain) QuoteSell(m *emission.Miner, amountInUzer0 int64) (Receipt, error) {
	if amountInUzer0 <= 0 {
		return Receipt{}, ErrBadAmount
	}
	if c.reserveZ == 0 || c.reserveU == 0 {
		return Receipt{}, ErrNoLiquidity
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return Receipt{}, err
	}
	if acc.LiquidUzer0 < amountInUzer0 {
		return Receipt{}, ErrInsufficient
	}
	// Gross execution price: what the full amount would get.
	grossOut := mulDiv(c.reserveU, amountInUzer0, c.reserveZ+amountInUzer0)
	execPrice := mulDiv(grossOut, priceScale, amountInUzer0)
	ref := c.ReferenceScaled()
	var dropBps int64
	if ref > 0 && execPrice < ref {
		dropBps = (ref - execPrice) * 10_000 / ref
	}
	var shieldBps int64
	if dropBps >= ShieldStartBps {
		shieldBps = dropBps * ShieldMult
		if shieldBps > ShieldCapBps {
			shieldBps = ShieldCapBps
		}
	}
	shieldFee := amountInUzer0 * shieldBps / 10_000
	burn := shieldFee * BurnShareBps / 10_000
	toLP := shieldFee - burn
	afterShield := amountInUzer0 - shieldFee
	baseBps := c.baseFeeBps(m.Address)
	baseFee := afterShield * baseBps / 10_000
	netIn := afterShield - baseFee
	var usdtOut int64
	if netIn > 0 {
		usdtOut = mulDiv(c.reserveU, netIn, c.reserveZ+netIn)
	}
	spotAfter := c.SpotScaled()
	if c.reserveZ+netIn > 0 {
		spotAfter = mulDiv(c.reserveU-usdtOut, priceScale, c.reserveZ+netIn+toLP+baseFee)
	}
	c.nextID++
	r := Receipt{
		ID: c.nextID, Seller: m.Address, AmountInUzer0: amountInUzer0,
		DropBps: dropBps, ShieldFeeBps: shieldBps, ShieldFeeUzer0: shieldFee,
		BurnUzer0: burn, ToLPUzer0: toLP,
		BaseFeeBps: baseBps, BaseFeeUzer0: baseFee,
		NetInUzer0: netIn, UsdtOutUusdt: usdtOut,
		RefPriceScaled: ref, ExecPriceScaled: execPrice,
		SpotBeforeScaled: c.SpotScaled(), SpotAfterScaled: spotAfter,
		version: c.version,
	}
	c.receipts[r.ID] = r
	return r, nil
}

// ExecuteSell executes a quoted receipt exactly as quoted. Shield
// fee > 0 requires explicit confirmation of the receipt.
func (c *Chain) ExecuteSell(m *emission.Miner, receiptID uint64, confirmShield bool) (Receipt, error) {
	r, ok := c.receipts[receiptID]
	if !ok {
		return Receipt{}, ErrNoReceipt
	}
	if r.Seller != m.Address {
		return Receipt{}, ErrNotOwner
	}
	if r.version != c.version {
		return Receipt{}, ErrStaleReceipt
	}
	if r.ShieldFeeUzer0 > 0 && !confirmShield {
		return Receipt{}, ErrConfirmShield
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return Receipt{}, err
	}
	if acc.LiquidUzer0 < r.AmountInUzer0 {
		return Receipt{}, ErrInsufficient
	}
	// Move exactly the receipt amounts.
	acc.LiquidUzer0 -= r.AmountInUzer0
	c.core().Accounts[BurnAddress].LiquidUzer0 += r.BurnUzer0
	poolAcc := c.core().Accounts[PoolAddress]
	poolAcc.LiquidUzer0 += r.ToLPUzer0 + r.BaseFeeUzer0 + r.NetInUzer0
	c.reserveZ += r.ToLPUzer0 + r.BaseFeeUzer0 + r.NetInUzer0
	c.reserveU -= r.UsdtOutUusdt
	c.usdt[m.Address] += r.UsdtOutUusdt
	delete(c.receipts, receiptID)
	c.version++
	c.recordObs()
	return r, nil
}

// QuoteBuy computes the exact receipt for buying ZER0 with USDT.
// Buys never pay the Shield.
func (c *Chain) QuoteBuy(m *emission.Miner, usdtInUusdt int64) (BuyReceipt, error) {
	if usdtInUusdt <= 0 {
		return BuyReceipt{}, ErrBadAmount
	}
	if c.reserveZ == 0 || c.reserveU == 0 {
		return BuyReceipt{}, ErrNoLiquidity
	}
	if c.usdt[m.Address] < usdtInUusdt {
		return BuyReceipt{}, ErrInsufficient
	}
	baseBps := c.baseFeeBps(m.Address)
	baseFee := usdtInUusdt * baseBps / 10_000
	netIn := usdtInUusdt - baseFee
	zer0Out := mulDiv(c.reserveZ, netIn, c.reserveU+netIn)
	spotAfter := mulDiv(c.reserveU+usdtInUusdt, priceScale, c.reserveZ-zer0Out)
	c.nextID++
	r := BuyReceipt{
		ID: c.nextID, Buyer: m.Address, UsdtInUusdt: usdtInUusdt,
		BaseFeeBps: baseBps, BaseFeeUusdt: baseFee, NetInUusdt: netIn,
		Zer0OutUzer0: zer0Out, SpotBeforeScaled: c.SpotScaled(),
		SpotAfterScaled: spotAfter, version: c.version,
	}
	c.buyReceipts[r.ID] = r
	return r, nil
}

// ExecuteBuy executes a quoted buy by receipt ID only (audit C1):
// amounts come from state, never from the caller. Single use;
// stale quotes fail.
func (c *Chain) ExecuteBuy(m *emission.Miner, receiptID uint64) (BuyReceipt, error) {
	q, ok := c.buyReceipts[receiptID]
	if !ok {
		return BuyReceipt{}, ErrNoReceipt
	}
	if q.Buyer != m.Address {
		return BuyReceipt{}, ErrNotOwner
	}
	if q.version != c.version {
		return BuyReceipt{}, ErrStaleReceipt
	}
	if c.usdt[m.Address] < q.UsdtInUusdt {
		return BuyReceipt{}, ErrInsufficient
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return BuyReceipt{}, err
	}
	c.usdt[m.Address] -= q.UsdtInUusdt
	c.reserveU += q.UsdtInUusdt // base fee stays in pool
	c.reserveZ -= q.Zer0OutUzer0
	c.core().Accounts[PoolAddress].LiquidUzer0 -= q.Zer0OutUzer0
	acc.LiquidUzer0 += q.Zer0OutUzer0
	delete(c.buyReceipts, receiptID)
	c.version++
	c.recordObs()
	return q, nil
}

// Info is the public pool query.
func (c *Chain) Info() Info {
	return Info{
		ReserveZer0Uzer0: c.reserveZ,
		ReserveUsdtUusdt: c.reserveU,
		SpotScaled:       c.SpotScaled(),
		ReferenceScaled:  c.ReferenceScaled(),
		TotalShares:      c.totalShares,
		BurnedUzer0:      c.core().Accounts[BurnAddress].LiquidUzer0,
		LiquidityLocked:  true,
	}
}

// CirculatingUzer0 is supply minus burned.
func (c *Chain) CirculatingUzer0() int64 {
	return zerocore.SupplyTotal - c.Info().BurnedUzer0
}

func mulDiv(a, b, den int64) int64 {
	if den == 0 {
		return 0
	}
	r := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	r.Quo(r, big.NewInt(den))
	return r.Int64()
}

func isqrt(n int64) int64 {
	if n <= 0 {
		return 0
	}
	r := new(big.Int).Sqrt(big.NewInt(n))
	return r.Int64()
}
