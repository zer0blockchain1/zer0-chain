// Package vault is ZER0 Part 6: the native Vault + Vault Power,
// integrated with the live emission chain of Part 5.
//
// Rules implemented (plan Part 6 + emission proposal section 4):
//
//   - Lock is instant: liquid -> locked, same block, no waiting.
//   - Unlock is instant up to the owner's daily limit (value
//     leaving protection per day). Above the remaining limit, the
//     withdrawal enters a 24h cooldown as a pending withdrawal;
//     funds stay locked and reserved until executed or cancelled.
//   - Daily spend limit is configurable by the owner. Spending
//     straight from the Vault (unlock+transfer, atomic) counts
//     against the same limit; a large spend can also go through
//     the cooldown with its destination fixed in advance.
//   - No infinite approvals: allowances are always finite amounts,
//     decremented on every use, and the unlimited sentinel is
//     rejected outright.
//   - Guardian release: the owner may name one guardian. The
//     guardian can approve a pending (cooldown) withdrawal for
//     immediate release TO THE OWNER, and nothing else: it cannot
//     initiate withdrawals, change limits, or receive the funds.
//   - Vault Power = 1 + sqrt(locked/1000), capped at 10x. The big
//     power counts for fees/priority/limits (exposed as queries).
//     In emission it is deliberately small: Vault contributes at
//     most +0.10x and referral at most +0.15x, total weight hard
//     capped at 1.25x in the Part 1 core. Weight only
//     redistributes the fixed daily budget; it never emits more.
//
// Authorization model (reference devnet): holding the miner's
// hybrid keys client-side authorizes owner operations, the same
// model Part 5 uses for Mine/Transfer. Cosmos SDK integration
// turns each operation into a hybrid-signed transaction.
package vault

import (
	"errors"
	"math"
	"math/big"
	"sort"

	zerocore "zer0core"
	"zer0emission/emission"
)

const (
	// DefaultDailyLimitUzer0 is the starting daily limit for a new
	// vault: 1,000 ZER0/day leaving protection without cooldown.
	DefaultDailyLimitUzer0 int64 = 1_000 * zerocore.Uzer0PerZer0
	CooldownSeconds        int64 = 24 * 3600

	// Emission weight split (bps over the 1.0x base). Total is
	// hard capped at 12,500 bps (1.25x) by the Part 1 core.
	VaultEmissionMaxBps    int64 = 1_000 // +0.10x at Vault Power 10x
	ReferralEmissionMaxBps int64 = 1_500 // +0.15x, +0.01x per referral
	ReferralStepBps        int64 = 100

	VaultPowerCapBps int64 = 100_000 // 10x
)

var (
	ErrBadAmount       = errors.New("valor deve ser positivo")
	ErrInsufficient    = errors.New("saldo insuficiente")
	ErrLockedShort     = errors.New("travado insuficiente no vault")
	ErrNotOwner        = errors.New("operacao exige as chaves do dono")
	ErrAccountNotFound = errors.New("conta nao encontrada")
	ErrPendingExists   = errors.New("ja existe saque em cooldown; execute ou cancele antes")
	ErrNoPending       = errors.New("nenhum saque em cooldown")
	ErrCooldown        = errors.New("cooldown de 24h ainda nao terminou")
	ErrNotGuardian     = errors.New("quem aprovou nao e o guardian desta conta")
	ErrInfiniteApprove = errors.New("aprovacao infinita proibida: defina um teto finito")
	ErrAllowanceShort  = errors.New("allowance insuficiente")
	ErrSelfReferral    = errors.New("referral para si mesmo proibido")
	ErrReferralExists  = errors.New("referee ja registrado")
	ErrClockBackwards  = errors.New("relogio nao anda para tras")
)

// PendingWithdrawal is a large withdrawal waiting out its 24h
// cooldown. Amount stays locked (reserved) until execution.
type PendingWithdrawal struct {
	AmountUzer0 int64
	To          string // "" = back to owner's liquid balance
	ReadyAt     int64  // unix seconds
	RequestedAt int64
}

// State is one account's vault configuration and counters.
type State struct {
	DailyLimitUzer0 int64
	Guardian        string
	Allowances      map[string]int64 // spender -> finite remaining cap
	Pending         *PendingWithdrawal

	spentDay   int64 // epoch day of SpentTodayUzer0
	spentToday int64
	referrals  map[string]bool // referees registered by this owner
}

// Info is the public query for one vault.
type Info struct {
	Address            string
	LiquidUzer0        int64
	LockedUzer0        int64
	VaultPowerBps      int64 // 10,000 = 1x ... 100,000 = 10x
	EmissionWeightBps  int64 // 10,000..12,500, what the core pays with
	Referrals          int
	DailyLimitUzer0    int64
	SpentTodayUzer0    int64
	RemainingTodayUzer int64
	Guardian           string
	Pending            *PendingWithdrawal
	// Where the big Vault Power counts instead of emission:
	FeeDiscountBps int64 // up to 50% fee discount at 10x
	PriorityBps    int64 // = Vault Power, for queue priority
}

// Chain wraps the Part 5 live-emission chain with vaults.
type Chain struct {
	Emission *emission.Chain
	vaults   map[string]*State
	now      int64
}

func New() (*Chain, error) {
	em, err := emission.New()
	if err != nil {
		return nil, err
	}
	return &Chain{Emission: em, vaults: map[string]*State{}, now: em.Now()}, nil
}

func (c *Chain) Now() int64 { return c.now }

// Advance moves the clock forward, closing emission epochs that
// elapsed (Part 5 Tick) so cooldowns and daily limits share one
// clock with the chain.
func (c *Chain) Advance(seconds int64) error {
	if seconds < 0 {
		return ErrClockBackwards
	}
	target := c.now + seconds
	if _, err := c.Emission.Tick(target); err != nil {
		return err
	}
	c.now = target
	return nil
}

func (c *Chain) core() *zerocore.Core { return c.Emission.Hybrid.Dev.Core }

func (c *Chain) account(addr string) (*zerocore.Account, error) {
	acc, ok := c.core().Accounts[addr]
	if !ok {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

func (c *Chain) state(addr string) *State {
	st, ok := c.vaults[addr]
	if !ok {
		st = &State{
			DailyLimitUzer0: DefaultDailyLimitUzer0,
			Allowances:      map[string]int64{},
			referrals:       map[string]bool{},
			spentDay:        c.day(),
		}
		c.vaults[addr] = st
	}
	if st.spentDay != c.day() {
		st.spentDay = c.day()
		st.spentToday = 0
	}
	return st
}

func (c *Chain) day() int64 { return c.now / 86_400 }

func owner(m *emission.Miner, addr string) error {
	if m == nil || m.Address != addr {
		return ErrNotOwner
	}
	return nil
}

// VaultPowerBps computes 1+sqrt(locked/1000) in bps, cap 10x,
// integer arithmetic only: bonus = sqrt(lockedUzer0/10).
func VaultPowerBps(lockedUzer0 int64) int64 {
	if lockedUzer0 <= 0 {
		return 10_000
	}
	bonus := isqrt(lockedUzer0 / 10)
	power := 10_000 + bonus
	if power > VaultPowerCapBps {
		power = VaultPowerCapBps
	}
	return power
}

func isqrt(n int64) int64 {
	if n <= 0 {
		return 0
	}
	r := new(big.Int).Sqrt(big.NewInt(n))
	return r.Int64()
}

// emissionWeightBps maps Vault Power + referrals into the small
// emission weight: Vault at most +0.10x (scaled by power-1 over
// the 9x range), referral +0.01x each up to +0.15x.
func (c *Chain) emissionWeightBps(addr string) int64 {
	acc, err := c.account(addr)
	if err != nil {
		return 10_000
	}
	power := VaultPowerBps(acc.LockedUzer0)
	vaultBps := (power - 10_000) * VaultEmissionMaxBps / 90_000
	st := c.state(addr)
	refBps := int64(len(st.referrals)) * ReferralStepBps
	if refBps > ReferralEmissionMaxBps {
		refBps = ReferralEmissionMaxBps
	}
	w := 10_000 + vaultBps + refBps
	if w > 12_500 {
		w = 12_500
	}
	return w
}

// SyncWeight pushes the current emission weight into the Part 1
// core, which enforces the hard 1.25x cap itself.
func (c *Chain) SyncWeight(addr string) error {
	return c.core().SetWeight(addr, c.emissionWeightBps(addr))
}

func (c *Chain) syncAll() {
	for addr := range c.core().Accounts {
		_ = c.SyncWeight(addr)
	}
}

// Info returns the public vault query for an account.
func (c *Chain) Info(addr string) (Info, error) {
	acc, err := c.account(addr)
	if err != nil {
		return Info{}, err
	}
	st := c.state(addr)
	power := VaultPowerBps(acc.LockedUzer0)
	remaining := st.DailyLimitUzer0 - st.spentToday
	if remaining < 0 {
		remaining = 0
	}
	var pending *PendingWithdrawal
	if st.Pending != nil {
		p := *st.Pending
		pending = &p
	}
	return Info{
		Address:            addr,
		LiquidUzer0:        acc.LiquidUzer0,
		LockedUzer0:        acc.LockedUzer0,
		VaultPowerBps:      power,
		EmissionWeightBps:  c.emissionWeightBps(addr),
		Referrals:          len(st.referrals),
		DailyLimitUzer0:    st.DailyLimitUzer0,
		SpentTodayUzer0:    st.spentToday,
		RemainingTodayUzer: remaining,
		Guardian:           st.Guardian,
		Pending:            pending,
		FeeDiscountBps:     (power - 10_000) * 5_000 / 90_000,
		PriorityBps:        power,
	}, nil
}

// Lock moves liquid -> locked instantly.
func (c *Chain) Lock(m *emission.Miner, amountUzer0 int64) error {
	if err := owner(m, m.Address); err != nil {
		return err
	}
	if amountUzer0 <= 0 {
		return ErrBadAmount
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return err
	}
	if acc.LiquidUzer0 < amountUzer0 {
		return ErrInsufficient
	}
	acc.LiquidUzer0 -= amountUzer0
	acc.LockedUzer0 += amountUzer0
	return c.SyncWeight(m.Address)
}

// SetDailyLimit configures the owner's daily limit (value leaving
// protection per day without cooldown). Must be positive: a vault
// with no limit is exactly what the limit exists to prevent.
func (c *Chain) SetDailyLimit(m *emission.Miner, limitUzer0 int64) error {
	if limitUzer0 <= 0 {
		return ErrBadAmount
	}
	c.state(m.Address).DailyLimitUzer0 = limitUzer0
	return nil
}

// SetGuardian names (or clears, with "") the guardian who may
// approve cooldown withdrawals for immediate release to the owner.
func (c *Chain) SetGuardian(m *emission.Miner, guardianAddr string) error {
	if guardianAddr == m.Address {
		return ErrNotGuardian
	}
	c.state(m.Address).Guardian = guardianAddr
	return nil
}

// RegisterReferral records a referee brought by this owner. One
// referee counts once, never for themselves.
func (c *Chain) RegisterReferral(m *emission.Miner, refereeAddr string) error {
	if refereeAddr == m.Address {
		return ErrSelfReferral
	}
	if _, err := c.account(refereeAddr); err != nil {
		return err
	}
	st := c.state(m.Address)
	if st.referrals[refereeAddr] {
		return ErrReferralExists
	}
	st.referrals[refereeAddr] = true
	return c.SyncWeight(m.Address)
}

// Unlock moves locked -> liquid. Within the remaining daily
// limit it is instant; above it, the full amount enters the 24h
// cooldown as a pending withdrawal (returned via Info) and
// nothing moves yet.
func (c *Chain) Unlock(m *emission.Miner, amountUzer0 int64) error {
	return c.withdraw(m, "", amountUzer0)
}

// SpendFromVault unlocks and transfers atomically to `to`, under
// the same daily-limit / cooldown rules as Unlock. A pending
// spend keeps its destination fixed: cooldown cannot be used to
// redirect funds afterwards.
func (c *Chain) SpendFromVault(m *emission.Miner, to string, amountUzer0 int64) error {
	if _, err := c.account(to); err != nil {
		return err
	}
	return c.withdraw(m, to, amountUzer0)
}

func (c *Chain) withdraw(m *emission.Miner, to string, amountUzer0 int64) error {
	if amountUzer0 <= 0 {
		return ErrBadAmount
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return err
	}
	if acc.LockedUzer0 < amountUzer0 {
		return ErrLockedShort
	}
	st := c.state(m.Address)
	if st.Pending != nil {
		return ErrPendingExists
	}
	if st.spentToday+amountUzer0 <= st.DailyLimitUzer0 {
		c.release(m.Address, to, amountUzer0)
		st.spentToday += amountUzer0
		return c.SyncWeight(m.Address)
	}
	st.Pending = &PendingWithdrawal{
		AmountUzer0: amountUzer0,
		To:          to,
		RequestedAt: c.now,
		ReadyAt:     c.now + CooldownSeconds,
	}
	return nil
}

// release moves locked funds to the owner's liquid (to=="") or
// directly to a destination account. Callers validate first; the
// vault never releases more than locked.
func (c *Chain) release(from, to string, amountUzer0 int64) {
	acc := c.core().Accounts[from]
	acc.LockedUzer0 -= amountUzer0
	if to == "" || to == from {
		acc.LiquidUzer0 += amountUzer0
	} else {
		c.core().Accounts[to].LiquidUzer0 += amountUzer0
	}
}

// ExecutePending executes the cooldown withdrawal once 24h have
// passed. Before that it refuses and nothing moves.
func (c *Chain) ExecutePending(m *emission.Miner) error {
	st := c.state(m.Address)
	if st.Pending == nil {
		return ErrNoPending
	}
	if c.now < st.Pending.ReadyAt {
		return ErrCooldown
	}
	return c.executePending(m.Address)
}

// GuardianApprove is the guardian release: the named guardian
// approves the pending withdrawal for immediate release. Funds
// go to the pending destination (owner liquid by default), never
// to the guardian. The guardian cannot initiate anything.
func (c *Chain) GuardianApprove(guardian *emission.Miner, ownerAddr string) error {
	st := c.state(ownerAddr)
	if st.Guardian == "" || guardian == nil || guardian.Address != st.Guardian {
		return ErrNotGuardian
	}
	if st.Pending == nil {
		return ErrNoPending
	}
	return c.executePending(ownerAddr)
}

func (c *Chain) executePending(ownerAddr string) error {
	st := c.state(ownerAddr)
	p := st.Pending
	acc, err := c.account(ownerAddr)
	if err != nil {
		return err
	}
	if acc.LockedUzer0 < p.AmountUzer0 {
		return ErrLockedShort
	}
	st.Pending = nil
	c.release(ownerAddr, p.To, p.AmountUzer0)
	// A cooldown withdrawal does not consume today's instant
	// limit: the 24h wait was the protection.
	return c.SyncWeight(ownerAddr)
}

// CancelPending cancels the cooldown withdrawal; funds simply
// stay locked. This is the anti-theft brake: even if an attacker
// with the keys requests a large withdrawal, the owner (or the
// wait itself) stops it before anything moves.
func (c *Chain) CancelPending(m *emission.Miner) error {
	st := c.state(m.Address)
	if st.Pending == nil {
		return ErrNoPending
	}
	st.Pending = nil
	return nil
}

// Approve grants a spender a finite allowance over the vault.
// Infinite approvals are rejected: every allowance is an explicit
// cap, decremented on use, never silently renewed.
func (c *Chain) Approve(m *emission.Miner, spenderAddr string, capUzer0 int64) error {
	if capUzer0 == math.MaxInt64 {
		return ErrInfiniteApprove
	}
	if capUzer0 < 0 {
		return ErrBadAmount
	}
	if _, err := c.account(spenderAddr); err != nil {
		return err
	}
	c.state(m.Address).Allowances[spenderAddr] = capUzer0
	return nil
}

// SpendFromAllowance lets an approved spender draw from the
// owner's vault to a destination, bounded by BOTH the remaining
// finite allowance and the owner's remaining daily limit. No
// cooldown path here: above the daily limit it simply refuses.
func (c *Chain) SpendFromAllowance(spender *emission.Miner, ownerAddr, to string, amountUzer0 int64) error {
	if amountUzer0 <= 0 {
		return ErrBadAmount
	}
	if _, err := c.account(to); err != nil {
		return err
	}
	acc, err := c.account(ownerAddr)
	if err != nil {
		return err
	}
	st := c.state(ownerAddr)
	if st.Allowances[spender.Address] < amountUzer0 {
		return ErrAllowanceShort
	}
	if acc.LockedUzer0 < amountUzer0 {
		return ErrLockedShort
	}
	if st.spentToday+amountUzer0 > st.DailyLimitUzer0 {
		return ErrCooldown
	}
	st.Allowances[spender.Address] -= amountUzer0
	st.spentToday += amountUzer0
	c.release(ownerAddr, to, amountUzer0)
	return c.SyncWeight(ownerAddr)
}

// CloseDay syncs every vault weight, then closes the emission
// epoch (Part 5): weights redistribute the fixed budget.
func (c *Chain) CloseDay() (emission.DayReport, error) {
	c.syncAll()
	rep, err := c.Emission.CloseDay()
	if err == nil {
		c.now = c.Emission.Now()
	}
	return rep, err
}

func (c *Chain) CheckSupply() bool { return c.Emission.CheckSupply() }

// Addresses returns every account address, sorted (deterministic
// demos/tests).
func (c *Chain) Addresses() []string {
	out := make([]string, 0, len(c.core().Accounts))
	for a := range c.core().Accounts {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}
