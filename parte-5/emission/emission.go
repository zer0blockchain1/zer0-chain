// Package emission is ZER0 Part 5: live emission on the chain.
// It wires the four previous parts into one running system:
//
//	Part 1 zerocore   deterministic emission math (EMA, clamp, caps)
//	Part 2 devnet     genesis 70/30, blocks, epochs, balances
//	Part 3 hybrid     ECDSA + ML-DSA-65 accounts that receive rewards
//	Part 4 ghost      attested fragment batches, anti-Sybil gates
//
// Epochs are automatic: Tick(now) closes every elapsed day, and each
// closing pays the smooth proportional emission into the hybrid
// accounts of attested miners. A public query exposes today's
// estimated budget, reward per fragment and remaining pool — the
// "faixa estimada publica do dia" from the plan. Estimates are
// labeled estimates; the exact numbers exist only after closing.
//
// Honesty note: this is still the reference devnet (in memory, one
// process, devnet attestation verifier). Cosmos SDK/CometBFT
// integration and real Play Integrity/App Attest are later parts;
// the emission rules executed here are the production rules.
package emission

import (
	"crypto/ecdsa"
	"errors"
	"fmt"

	zerocore "zer0core"
	"zer0devnet/devnet"
	"zer0ghost/ghost"
	"zer0hybrid/hybrid"
)

const (
	// PhoneFragments8h is one phone charging 8h at ~2 frag/s.
	PhoneFragments8h uint64 = 57_600
	daySeconds       int64  = devnet.SecondsPerDay
)

var ErrClockBackwards = errors.New("relogio nao anda para tras")

// Miner is a registered miner: hybrid account + attested device.
// Private keys live client-side; here they are held by the caller
// (simulation/tests), never by the chain state.
type Miner struct {
	Keys      *hybrid.KeyPair
	Address   string // hybrid z0h... address, receives emission
	DeviceID  string
	DeviceKey *ecdsa.PrivateKey
	Kind      zerocore.DeviceType
}

// DayReport is the public record of one closed epoch.
type DayReport struct {
	Epoch          int64
	MinersPaid     int
	BudgetUzer0    int64 // B, the day's emission budget
	PaidUzer0      int64 // actually emitted (<= budget, r_max may cap)
	PerPhoneUzer0  int64 // paid to a phone that mined the full 8h reference, if any
	PoolAfterUzer0 int64
	NEffScaled     int64
	NEmaScaled     int64
}

// Today is the public estimate for the open epoch. Budget and
// reward are estimates from the current EMA (or, before the first
// closing, from the active miner count); exact values are fixed at
// closing. Pool and epoch are exact.
type Today struct {
	Epoch                     int64
	ActiveMiners              int
	BudgetEstimateUzer0       int64
	RewardPerFragmentEstimate int64 // uzer0 per fragment, scaled by zerocore.Scale
	PoolRemainingUzer0        int64
	PoolGenesisUzer0          int64
	LastDay                   *DayReport // nil before the first closing
}

// Chain is the integrated live-emission chain.
type Chain struct {
	Hybrid   *hybrid.Chain
	Ghost    *ghost.Engine
	verifier *ghost.DevnetVerifier // devnet reference; production swaps this
	now      int64                 // injected clock, unix seconds
	miners   map[string]*Miner     // by address
	history  []DayReport
	batchSeq map[string]uint64 // device -> next batch nonce
}

// New starts the chain at genesis (epoch 0 opens at t=0).
func New() (*Chain, error) {
	hy, err := hybrid.NewChain()
	if err != nil {
		return nil, err
	}
	c := &Chain{
		Hybrid:   hy,
		now:      36_000, // inside epoch 0, like the Part 4 harness
		miners:   map[string]*Miner{},
		batchSeq: map[string]uint64{},
	}
	clock := func() int64 { return c.now }
	c.verifier = ghost.NewDevnetVerifier(clock)
	c.Ghost = ghost.NewEngine(hy.Dev, c.verifier, ghost.DefaultConfig(), clock)
	return c, nil
}

func (c *Chain) Now() int64   { return c.now }
func (c *Chain) Epoch() int64 { return c.Hybrid.Dev.Epoch }

// AddMiner creates a hybrid account and registers an attested
// mobile device for it (devnet profile: real device, charging).
// Production replaces the devnet profile with a real Play
// Integrity/App Attest verdict behind the same interface.
func (c *Chain) AddMiner(deviceID string) (*Miner, error) {
	return c.addMiner(deviceID, ghost.GoodMobileProfile(true), zerocore.Mobile)
}

// AddEmulatorMiner tries to register an emulator (Sybil farm). It
// must always fail: no attestation, no miner, no emission.
func (c *Chain) AddEmulatorMiner(deviceID string) (*Miner, error) {
	return c.addMiner(deviceID, ghost.EmulatorProfile(), zerocore.Mobile)
}

func (c *Chain) addMiner(deviceID string, profile ghost.DevnetProfile, kind zerocore.DeviceType) (*Miner, error) {
	keys, err := hybrid.Generate()
	if err != nil {
		return nil, err
	}
	pub := keys.Public()
	addr := hybrid.Address(pub)
	devKey, err := ghost.GenerateDeviceKey()
	if err != nil {
		return nil, err
	}
	c.verifier.Profiles[ghost.KeyIDOf(&devKey.PublicKey)] = profile
	// The account exists with both public keys committed before the
	// device binds to it, so emission lands in the hybrid account.
	core := c.Hybrid.Dev.Core
	if _, ok := core.Accounts[addr]; !ok {
		if err := core.CreateAccount(addr, pub.ECDSA, pub.MLDSA); err != nil {
			return nil, err
		}
	}
	ch, err := c.Ghost.IssueChallenge(addr, deviceID)
	if err != nil {
		return nil, err
	}
	if err := c.Ghost.RegisterMiner(addr, deviceID, kind, ghost.PlatformDevnet,
		&devKey.PublicKey, ch.Nonce, []byte("devnet-token")); err != nil {
		return nil, err
	}
	m := &Miner{Keys: keys, Address: addr, DeviceID: deviceID, DeviceKey: devKey, Kind: kind}
	c.miners[addr] = m
	return m, nil
}

// Mine submits one signed, attested fragment batch for the open
// epoch: a phone charging `hours` at ~2 frag/s. Every Part 4 gate
// applies (signature, single-use challenge, attestation, charging,
// rate sanity, window, replay).
func (c *Chain) Mine(m *Miner, hours int64) error {
	if hours <= 0 || hours > 24 {
		return fmt.Errorf("horas fora de 1..24: %d", hours)
	}
	epoch := c.Epoch()
	start := epoch * daySeconds
	rate := int64(2) // mobile frag/s
	if m.Kind == zerocore.Desktop {
		rate = 5
	}
	ch, err := c.Ghost.IssueChallenge(m.Address, m.DeviceID)
	if err != nil {
		return err
	}
	c.batchSeq[m.DeviceID]++
	p := ghost.BatchPayload{
		Wallet: m.Address, DeviceID: m.DeviceID, Epoch: epoch,
		WindowStart: start, WindowEnd: start + hours*3600,
		Quantity: uint64(rate * hours * 3600), Charging: true,
		BatchNonce: c.batchSeq[m.DeviceID], ChallengeNonce: ch.Nonce,
	}
	sig, err := ghost.SignBatch(m.DeviceKey, p)
	if err != nil {
		return err
	}
	return c.Ghost.SubmitBatch(ghost.SignedBatch{
		Payload: p, Signature: sig, AttestationToken: []byte("devnet-token"),
	})
}

// CloseDay closes the open epoch now: emission pays attested miners
// pro-rata into their hybrid accounts, the next epoch opens and the
// clock moves inside it.
func (c *Chain) CloseDay() (DayReport, error) {
	res, err := c.Ghost.CloseDay()
	if err != nil {
		return DayReport{}, err
	}
	rep := DayReport{
		Epoch: res.Epoch, MinersPaid: len(res.Payments),
		BudgetUzer0: res.Budget, PaidUzer0: res.Paid,
		PoolAfterUzer0: res.PoolAfter,
		NEffScaled:     res.NEffScaled, NEmaScaled: res.NEmaScaled,
	}
	for _, p := range res.Payments {
		if p.Effective == PhoneFragments8h {
			rep.PerPhoneUzer0 = p.Uzer0
			break
		}
	}
	c.history = append(c.history, rep)
	c.now = c.Epoch()*daySeconds + 36_000
	if !c.CheckSupply() {
		return rep, errors.New("supply violado apos fechamento")
	}
	return rep, nil
}

// Tick is the automatic epoch clock: given the current unix time it
// closes every fully elapsed epoch, in order, and returns their
// reports. Empty days emit 0 and still advance the EMA signal.
func (c *Chain) Tick(nowUnix int64) ([]DayReport, error) {
	if nowUnix < c.now {
		return nil, ErrClockBackwards
	}
	var closed []DayReport
	for (c.Epoch()+1)*daySeconds <= nowUnix {
		rep, err := c.CloseDay()
		if err != nil {
			return closed, err
		}
		closed = append(closed, rep)
	}
	if nowUnix > c.now {
		c.now = nowUnix
	}
	return closed, nil
}

// Today returns the public estimate for the open epoch.
func (c *Chain) Today() Today {
	core := c.Hybrid.Dev.Core
	active := len(c.miners)
	nEma := core.NEmaScaled
	if !core.HasEMA {
		// Before the first closing, project N_eff from active
		// miners each mining the 8h reference.
		nEma = int64(active) * zerocore.Scale
	}
	budget := core.Budget(nEma, true)
	reward := core.Params.RMaxUzer0 * zerocore.Scale
	if active > 0 {
		frags := int64(active) * int64(PhoneFragments8h)
		if r := budget * zerocore.Scale / frags; r < reward {
			reward = r
		}
	}
	t := Today{
		Epoch: c.Epoch(), ActiveMiners: active,
		BudgetEstimateUzer0:       budget,
		RewardPerFragmentEstimate: reward,
		PoolRemainingUzer0:        core.Pool,
		PoolGenesisUzer0:          zerocore.PoolGenesis,
	}
	if n := len(c.history); n > 0 {
		last := c.history[n-1]
		t.LastDay = &last
	}
	return t
}

// History returns every closed day, oldest first.
func (c *Chain) History() []DayReport {
	return append([]DayReport(nil), c.history...)
}

func (c *Chain) Balance(addr string) (int64, bool) { return c.Hybrid.Balance(addr) }
func (c *Chain) Pool() int64                       { return c.Hybrid.Dev.Pool() }
func (c *Chain) CheckSupply() bool                 { return c.Hybrid.Dev.CheckSupply() }

// Transfer spends emission with both hybrid signatures (Part 3).
func (c *Chain) Transfer(m *Miner, to string, amountUzer0 int64) error {
	stx, err := m.Keys.Sign(hybrid.Tx{
		ChainID: devnet.ChainID, From: m.Address, To: to,
		Amount: amountUzer0, Nonce: c.Hybrid.Nonce(m.Address),
	})
	if err != nil {
		return err
	}
	return c.Hybrid.Transfer(stx)
}
