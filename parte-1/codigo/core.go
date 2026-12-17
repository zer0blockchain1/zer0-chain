// Package zerocore is the deterministic core of ZER0 (Part 1):
// accounts, fragment batches and the smooth proportional emission.
// No consensus, no network, no external dependencies, no floating
// point in any money path. All amounts are integer uzer0.
package zerocore

import (
	"errors"
	"math/big"
	"sort"
)

// Units and genesis constants (spec section 1).
const (
	Uzer0PerZer0    int64 = 1_000_000
	SupplyTotal     int64 = 1_000_000_000 * Uzer0PerZer0 // 1e15 uzer0, fits int64
	PoolGenesis     int64 = 700_000_000 * Uzer0PerZer0   // R0, 70% Faucet/Validation
	TreasuryGenesis int64 = 300_000_000 * Uzer0PerZer0   // 30%, incl. paymaster + bounty reserve

	Scale int64 = 1_000_000 // fixed-point scale for EMA / sqrt / rates
)

// Params are the emission parameters (spec section 2). Beta is fixed
// at 0.5 in Part 1 (square root, integer arithmetic); the governance
// range 0.3-0.6 is enforced on the field for future parts.
type Params struct {
	BetaPermille    int64 // 500 = 0.5
	ERefUzer0       int64 // reference daily budget at NRef, pool full
	NRef            int64 // reference equivalent miners
	BMaxUzer0       int64 // daily budget cap
	RMaxUzer0       int64 // per-fragment reward cap, uzer0
	DeviceDayCap    uint64
	FragReference   uint64 // fragments of one phone for 8h
	WeightMaxBps    int64  // 12500 = 1.25x hard cap
	WeightBaseBps   int64  // 10000 = 1.0x
	MobileRate      uint64 // frag/s
	DesktopRate     uint64 // frag/s
	RateTolerancePc uint64 // 110 = +10%
}

func DefaultParams() Params {
	return Params{
		BetaPermille:    500,
		ERefUzer0:       150_000 * Uzer0PerZer0,
		NRef:            10_000,
		BMaxUzer0:       600_000 * Uzer0PerZer0,
		RMaxUzer0:       1_500, // 0.0015 ZER0
		DeviceDayCap:    100_000,
		FragReference:   57_600,
		WeightMaxBps:    12_500,
		WeightBaseBps:   10_000,
		MobileRate:      2,
		DesktopRate:     5,
		RateTolerancePc: 110,
	}
}

func (p Params) Validate() error {
	if p.BetaPermille < 300 || p.BetaPermille > 600 {
		return errors.New("beta fora da faixa 0.3-0.6")
	}
	if p.BetaPermille != 500 {
		return errors.New("parte 1 implementa beta=0.5 (raiz quadrada inteira)")
	}
	if p.ERefUzer0 <= 0 || p.NRef <= 0 || p.BMaxUzer0 <= 0 || p.RMaxUzer0 <= 0 {
		return errors.New("parametros de emissao devem ser positivos")
	}
	if p.WeightMaxBps > 12_500 || p.WeightBaseBps != 10_000 {
		return errors.New("peso maximo rigido de 1.25x")
	}
	return nil
}

type DeviceType int

const (
	Mobile DeviceType = iota
	Desktop
)

type Attestation int

const (
	AttestationValid Attestation = iota
	AttestationExpired
	AttestationAbsent
)

type Account struct {
	Address     string
	ECDSAKey    []byte
	MLDSA65Key  []byte // may be empty only for legacy pre-migration accounts
	LiquidUzer0 int64
	LockedUzer0 int64 // Vault (Part 6); field + invariant only here
	Nonce       uint64
	ActiveMiner string // device ID, at most one per wallet
	WeightBps   int64
}

type Device struct {
	ID          string
	Wallet      string // one device belongs to one wallet at a time
	Type        DeviceType
	Attestation Attestation
}

// Batch is a fragment batch for one time window (spec section 4).
type Batch struct {
	DeviceID    string
	Wallet      string
	Epoch       int64 // day identifier
	WindowStart int64 // unix seconds, inclusive
	WindowEnd   int64 // unix seconds, exclusive
	Quantity    uint64
	Proof       []byte
	Nonce       uint64 // unique per device+epoch
}

// ProofVerifier is the Part 4 interface. Audit round 1 (A2): the
// default is REJECT-ALL. A permissive default meant any integration
// path submitting batches straight to the core, bypassing x/ghost,
// accepted forged fragments up to the daily cap. The real verifier
// must be injected explicitly at app assembly (ghost.NewEngine does
// it after its signature+attestation gates). A nil verifier also
// rejects (see SubmitBatch).
type ProofVerifier func(Batch) bool

// RejectAllProof is the safe default installed by NewCore.
func RejectAllProof(Batch) bool { return false }

// AcceptNonEmptyProof is an explicit opt-in for tests/devnet
// simulations ONLY. Never install it in a production assembly:
// it performs no cryptographic check whatsoever.
func AcceptNonEmptyProof(b Batch) bool { return len(b.Proof) > 0 }

var (
	ErrAccountExists   = errors.New("conta ja existe")
	ErrAccountNotFound = errors.New("conta nao encontrada")
	ErrDeviceExists    = errors.New("device ja existe")
	ErrDeviceNotFound  = errors.New("device nao encontrado")
	ErrNotActiveMiner  = errors.New("device nao e o miner ativo da wallet")
	ErrAttestation     = errors.New("atestacao do device nao esta valida")
	ErrReplayNonce     = errors.New("nonce_lote ja usado neste epoch")
	ErrWindowOverlap   = errors.New("janela sobrepoe janela ja aceita")
	ErrWindowOutside   = errors.New("janela fora do epoch ou invertida")
	ErrRateImpossible  = errors.New("quantidade acima da taxa maxima do device")
	ErrBadProof        = errors.New("prova invalida")
	ErrEpochClosed     = errors.New("epoch ja fechado")
	ErrWeightRange     = errors.New("peso fora de 1.0x-1.25x")
)

type epochKey struct {
	epoch  int64
	device string
}

// Core is the whole deterministic state of Part 1.
type Core struct {
	Params   Params
	Pool     int64 // R, remaining mining pool
	Treasury int64
	Accounts map[string]*Account
	Devices  map[string]*Device

	NEmaScaled  int64 // EMA of N_eff, fixed point Scale
	HasEMA      bool
	PrevWeekB   int64 // last weekly budget, for the +-7.5% clamp
	VerifyProof ProofVerifier

	usedNonces   map[epochKey]map[uint64]bool
	windows      map[epochKey][][2]int64
	accepted     map[int64]map[string]uint64 // epoch -> wallet -> claimed accepted
	closedEpochs map[int64]bool
}

func NewCore(p Params) (*Core, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &Core{
		Params:       p,
		Pool:         PoolGenesis,
		Treasury:     TreasuryGenesis,
		Accounts:     map[string]*Account{},
		Devices:      map[string]*Device{},
		VerifyProof:  RejectAllProof, // A2: fail closed; inject explicitly
		usedNonces:   map[epochKey]map[uint64]bool{},
		windows:      map[epochKey][][2]int64{},
		accepted:     map[int64]map[string]uint64{},
		closedEpochs: map[int64]bool{},
	}, nil
}

func (c *Core) CreateAccount(address string, ecdsaKey, mldsa65Key []byte) error {
	if _, ok := c.Accounts[address]; ok {
		return ErrAccountExists
	}
	c.Accounts[address] = &Account{
		Address:    address,
		ECDSAKey:   append([]byte(nil), ecdsaKey...),
		MLDSA65Key: append([]byte(nil), mldsa65Key...),
		WeightBps:  c.Params.WeightBaseBps,
	}
	return nil
}

// RegisterDevice binds a device to a wallet and makes it the wallet's
// single active miner (deactivating any previous one). A device can
// never belong to two wallets: re-registering an existing ID fails.
func (c *Core) RegisterDevice(id, wallet string, t DeviceType, att Attestation) error {
	acc, ok := c.Accounts[wallet]
	if !ok {
		return ErrAccountNotFound
	}
	if _, ok := c.Devices[id]; ok {
		return ErrDeviceExists
	}
	c.Devices[id] = &Device{ID: id, Wallet: wallet, Type: t, Attestation: att}
	acc.ActiveMiner = id
	return nil
}

func (c *Core) SetWeight(wallet string, bps int64) error {
	acc, ok := c.Accounts[wallet]
	if !ok {
		return ErrAccountNotFound
	}
	if bps < c.Params.WeightBaseBps || bps > c.Params.WeightMaxBps {
		return ErrWeightRange
	}
	acc.WeightBps = bps
	return nil
}

// SubmitBatch validates a batch against every rule of spec section 4.
// Any failure rejects the whole batch; nothing is counted.
func (c *Core) SubmitBatch(b Batch, epochStart, epochEnd int64) error {
	if c.closedEpochs[b.Epoch] {
		return ErrEpochClosed
	}
	dev, ok := c.Devices[b.DeviceID]
	if !ok {
		return ErrDeviceNotFound
	}
	acc, ok := c.Accounts[b.Wallet]
	if !ok {
		return ErrAccountNotFound
	}
	if dev.Wallet != b.Wallet || acc.ActiveMiner != b.DeviceID {
		return ErrNotActiveMiner
	}
	if dev.Attestation != AttestationValid {
		return ErrAttestation
	}
	if b.WindowEnd <= b.WindowStart || b.WindowStart < epochStart || b.WindowEnd > epochEnd {
		return ErrWindowOutside
	}
	key := epochKey{epoch: b.Epoch, device: b.DeviceID}
	if c.usedNonces[key][b.Nonce] {
		return ErrReplayNonce
	}
	for _, w := range c.windows[key] {
		if b.WindowStart < w[1] && w[0] < b.WindowEnd {
			return ErrWindowOverlap
		}
	}
	rate := c.Params.MobileRate
	if dev.Type == Desktop {
		rate = c.Params.DesktopRate
	}
	duration := uint64(b.WindowEnd - b.WindowStart)
	maxQty := rate * duration * c.Params.RateTolerancePc / 100
	if b.Quantity > maxQty {
		return ErrRateImpossible
	}
	if c.VerifyProof == nil || !c.VerifyProof(b) { // A2: nil verifier rejects too
		return ErrBadProof
	}
	if c.usedNonces[key] == nil {
		c.usedNonces[key] = map[uint64]bool{}
	}
	c.usedNonces[key][b.Nonce] = true
	c.windows[key] = append(c.windows[key], [2]int64{b.WindowStart, b.WindowEnd})
	if c.accepted[b.Epoch] == nil {
		c.accepted[b.Epoch] = map[string]uint64{}
	}
	c.accepted[b.Epoch][b.Wallet] += b.Quantity
	return nil
}

// EffectiveFragments applies the per-device daily cap (I5).
func (c *Core) EffectiveFragments(claimed uint64) uint64 {
	if claimed > c.Params.DeviceDayCap {
		return c.Params.DeviceDayCap
	}
	return claimed
}

// --- fixed-point helpers (floor, in favor of the pool) ---

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// UpdateEMA applies EMA14 with alpha = 2/15 to a scaled N_eff value.
func UpdateEMA(prevScaled, todayScaled int64) int64 {
	return prevScaled + floorDiv((todayScaled-prevScaled)*2, 15)
}

// sqrtRatioScaled returns floor(sqrt(nEma/NRef) * Scale).
// nEma is fixed point: nEma = nEmaScaled/Scale.
// sqrt(nEma/NRef)*Scale = sqrt(nEmaScaled*Scale/NRef).
func sqrtRatioScaled(nEmaScaled, nRef int64) int64 {
	if nEmaScaled <= 0 {
		return 0
	}
	num := new(big.Int).Mul(big.NewInt(nEmaScaled), big.NewInt(Scale))
	num.Quo(num, big.NewInt(nRef))
	root := new(big.Int).Sqrt(num)
	return root.Int64()
}

// Budget computes B for the epoch (spec section 5, steps 3-5).
// applyClamp enforces the weekly +-7.5% band against PrevWeekB.
func (c *Core) Budget(nEmaScaled int64, applyClamp bool) int64 {
	// B_bruto = ERef * sqrt(Nema/NRef) * R/R0, big-int intermediate.
	b := new(big.Int).SetInt64(c.Params.ERefUzer0)
	b.Mul(b, big.NewInt(sqrtRatioScaled(nEmaScaled, c.Params.NRef)))
	b.Quo(b, big.NewInt(Scale))
	b.Mul(b, big.NewInt(c.Pool))
	b.Quo(b, big.NewInt(PoolGenesis))
	budget := b.Int64()
	if budget > c.Params.BMaxUzer0 {
		budget = c.Params.BMaxUzer0
	}
	if applyClamp && c.PrevWeekB > 0 {
		lo := c.PrevWeekB * 925 / 1000
		hi := c.PrevWeekB * 1075 / 1000
		if budget < lo {
			budget = lo
		}
		if budget > hi {
			budget = hi
		}
		if budget > c.Params.BMaxUzer0 {
			budget = c.Params.BMaxUzer0
		}
	}
	if budget < 0 {
		budget = 0
	}
	return budget
}

// Payment is one wallet's epoch payment, in deterministic order.
type Payment struct {
	Wallet    string
	Effective uint64
	WeightBps int64
	Uzer0     int64
}

type EpochResult struct {
	Epoch      int64
	NEffScaled int64
	NEmaScaled int64
	Budget     int64 // B
	Paid       int64 // B_pago actually emitted
	PoolAfter  int64
	Payments   []Payment // sorted by wallet
}

// CloseEpoch runs spec section 5 over the accepted batches of the
// epoch, credits balances and debits the pool. Empty epoch emits 0.
func (c *Core) CloseEpoch(epoch int64, weeklyRecalc bool) (EpochResult, error) {
	if c.closedEpochs[epoch] {
		return EpochResult{}, ErrEpochClosed
	}
	claimed := c.accepted[epoch]
	wallets := make([]string, 0, len(claimed))
	for w := range claimed {
		wallets = append(wallets, w)
	}
	sort.Strings(wallets) // determinism: never map order (I9)

	type entry struct {
		wallet string
		eff    uint64
		weight int64
	}
	var entries []entry
	var totalEff uint64
	for _, w := range wallets {
		eff := c.EffectiveFragments(claimed[w])
		if eff == 0 {
			continue
		}
		entries = append(entries, entry{w, eff, c.Accounts[w].WeightBps})
		totalEff += eff
	}

	// N_eff and EMA update happen even on empty epochs (network size
	// signal), but an empty epoch emits nothing (step 7).
	nEffScaled := int64(0)
	if totalEff > 0 {
		nEffScaled = int64(totalEff) * Scale / int64(c.Params.FragReference)
	}
	if !c.HasEMA {
		c.NEmaScaled = nEffScaled
		c.HasEMA = true
	} else {
		c.NEmaScaled = UpdateEMA(c.NEmaScaled, nEffScaled)
	}

	res := EpochResult{Epoch: epoch, NEffScaled: nEffScaled, NEmaScaled: c.NEmaScaled}
	// The +-7.5% clamp applies at EVERY closing against the budget
	// fixed at the start of the current week (PrevWeekB, updated
	// only on weekly recalc). Clamping only on the recalc day made
	// the budget dip that day and rebound the next (found by the
	// Part 5 growth simulation); clamping daily keeps I10 smooth.
	budget := c.Budget(c.NEmaScaled, true)
	res.Budget = budget
	if weeklyRecalc {
		c.PrevWeekB = budget
	}
	c.closedEpochs[epoch] = true
	if totalEff == 0 || budget == 0 {
		res.PoolAfter = c.Pool
		return res, nil
	}

	// r = min(r_max, B/F) in fixed point; B_pago = r*F <= B.
	// Unpaid budget is never emitted; it stays in the pool (I3).
	rScaled := budget * Scale / int64(totalEff) // uzer0 per fragment * Scale
	if maxScaled := c.Params.RMaxUzer0 * Scale; rScaled > maxScaled {
		rScaled = maxScaled
	}
	paid := rScaled * int64(totalEff) / Scale
	if paid > c.Pool {
		paid = c.Pool
	}
	res.Paid = paid

	// Pro-rata by effective*weight; weights only redistribute (I8).
	var totalWeight big.Int
	for _, e := range entries {
		w := new(big.Int).Mul(big.NewInt(int64(e.eff)), big.NewInt(e.weight))
		totalWeight.Add(&totalWeight, w)
	}
	pays := make([]int64, len(entries))
	var distributed int64
	for i, e := range entries {
		w := new(big.Int).Mul(big.NewInt(int64(e.eff)), big.NewInt(e.weight))
		amt := new(big.Int).Mul(big.NewInt(paid), w)
		amt.Quo(amt, &totalWeight) // floor
		pays[i] = amt.Int64()
		distributed += pays[i]
	}
	// Floor dust (< 1 uzer0 per miner) goes 1 uzer0 at a time in
	// sorted wallet order, so weights only redistribute and the
	// total paid never depends on weights (I8, exact).
	for i := 0; distributed < paid && len(pays) > 0; i = (i + 1) % len(pays) {
		pays[i]++
		distributed++
	}
	for i, e := range entries {
		c.Accounts[e.wallet].LiquidUzer0 += pays[i]
		res.Payments = append(res.Payments, Payment{
			Wallet: e.wallet, Effective: e.eff, WeightBps: e.weight, Uzer0: pays[i],
		})
	}
	c.Pool -= distributed // only what was actually paid leaves R (I1, I4)
	res.PoolAfter = c.Pool
	return res, nil
}

// CheckSupply verifies I1: balances + pool + treasury == supply.
func (c *Core) CheckSupply() bool {
	var sum int64 = c.Pool + c.Treasury
	for _, a := range c.Accounts {
		if a.LiquidUzer0 < 0 || a.LockedUzer0 < 0 {
			return false
		}
		sum += a.LiquidUzer0 + a.LockedUzer0
	}
	return sum == SupplyTotal && c.Pool >= 0
}
