// Package devnet is the Part 2 reference devnet: a deterministic
// local chain skeleton over the tested Part 1 core (zerocore).
// Blocks group transactions; each day is one epoch closed with the
// smooth proportional emission. No Cosmos SDK yet (integration
// part), no external dependencies.
package devnet

import (
	"errors"
	"fmt"
	"sort"

	zerocore "zer0core"
)

const (
	ChainID       = "zer0-devnet-1"
	SecondsPerDay = 86_400
	// BountyReserve is carved inside the 30% treasury (plan Part 2).
	BountyReserveUzer0 int64 = 5_000_000 * zerocore.Uzer0PerZer0
)

type TxKind int

const (
	TxRegisterMiner TxKind = iota
	TxSubmitBatch
	TxTransfer
)

type Tx struct {
	Kind   TxKind
	Wallet string
	Device string
	Type   zerocore.DeviceType
	Batch  zerocore.Batch
	To     string
	Amount int64 // uzer0, transfers only
}

type Block struct {
	Height int64
	Epoch  int64
	Txs    []Tx
}

type Chain struct {
	Core   *zerocore.Core
	Height int64
	Epoch  int64 // current open day, 0-based
	Blocks []Block
	// Treasury split, tracked inside Core.Treasury.
	BountyReserve int64
	Paymaster     int64
}

var (
	ErrInsufficient = errors.New("saldo insuficiente")
	ErrBadAmount    = errors.New("valor deve ser positivo")
)

// Genesis creates the chain: supply 1B, 700M pool, 300M treasury
// (5M bounty reserve inside it, rest paymaster/treasury).
func Genesis() (*Chain, error) {
	core, err := zerocore.NewCore(zerocore.DefaultParams())
	if err != nil {
		return nil, err
	}
	c := &Chain{Core: core, BountyReserve: BountyReserveUzer0}
	c.Paymaster = core.Treasury - c.BountyReserve
	if !c.CheckSupply() {
		return nil, errors.New("genesis viola invariante de supply")
	}
	return c, nil
}

func (c *Chain) EpochWindow(epoch int64) (int64, int64) {
	return epoch * SecondsPerDay, (epoch + 1) * SecondsPerDay
}

// ApplyTx validates and applies one transaction, appending it to a
// new block. Failed transactions change nothing and make no block.
func (c *Chain) ApplyTx(tx Tx) error {
	switch tx.Kind {
	case TxRegisterMiner:
		if _, ok := c.Core.Accounts[tx.Wallet]; !ok {
			if err := c.Core.CreateAccount(tx.Wallet, nil, nil); err != nil {
				return err
			}
		}
		if err := c.Core.RegisterDevice(tx.Device, tx.Wallet, tx.Type, zerocore.AttestationValid); err != nil {
			return err
		}
	case TxSubmitBatch:
		start, end := c.EpochWindow(c.Epoch)
		if tx.Batch.Epoch != c.Epoch {
			return fmt.Errorf("lote do epoch %d, epoch aberto e %d", tx.Batch.Epoch, c.Epoch)
		}
		if err := c.Core.SubmitBatch(tx.Batch, start, end); err != nil {
			return err
		}
	case TxTransfer:
		if tx.Amount <= 0 {
			return ErrBadAmount
		}
		from, ok := c.Core.Accounts[tx.Wallet]
		if !ok {
			return zerocore.ErrAccountNotFound
		}
		to, ok := c.Core.Accounts[tx.To]
		if !ok {
			return zerocore.ErrAccountNotFound
		}
		if from.LiquidUzer0 < tx.Amount {
			return ErrInsufficient
		}
		from.LiquidUzer0 -= tx.Amount
		to.LiquidUzer0 += tx.Amount
	default:
		return errors.New("tipo de transacao desconhecido")
	}
	c.Height++
	c.Blocks = append(c.Blocks, Block{Height: c.Height, Epoch: c.Epoch, Txs: []Tx{tx}})
	return nil
}

func (c *Chain) RegisterMiner(wallet, device string, t zerocore.DeviceType) error {
	return c.ApplyTx(Tx{Kind: TxRegisterMiner, Wallet: wallet, Device: device, Type: t})
}

func (c *Chain) SubmitBatch(b zerocore.Batch) error {
	return c.ApplyTx(Tx{Kind: TxSubmitBatch, Wallet: b.Wallet, Device: b.DeviceID, Batch: b})
}

func (c *Chain) Transfer(from, to string, amountUzer0 int64) error {
	return c.ApplyTx(Tx{Kind: TxTransfer, Wallet: from, To: to, Amount: amountUzer0})
}

// CloseDay closes the current epoch, paying emission via the core,
// and opens the next day. Weekly clamp recalcs every 7 epochs.
func (c *Chain) CloseDay() (zerocore.EpochResult, error) {
	res, err := c.Core.CloseEpoch(c.Epoch, c.Epoch%7 == 0)
	if err != nil {
		return res, err
	}
	c.Epoch++
	c.Height++
	c.Blocks = append(c.Blocks, Block{Height: c.Height, Epoch: res.Epoch})
	if !c.CheckSupply() {
		return res, errors.New("supply violado apos fechamento")
	}
	return res, nil
}

// Queries.
func (c *Chain) Balance(wallet string) (int64, bool) {
	acc, ok := c.Core.Accounts[wallet]
	if !ok {
		return 0, false
	}
	return acc.LiquidUzer0, true
}

func (c *Chain) Pool() int64     { return c.Core.Pool }
func (c *Chain) Treasury() int64 { return c.Core.Treasury }

func (c *Chain) CheckSupply() bool {
	return c.Core.CheckSupply() &&
		c.BountyReserve+c.Paymaster == c.Core.Treasury &&
		c.BountyReserve >= 0 && c.Paymaster >= 0
}

// Balances returns all balances sorted by wallet (deterministic).
func (c *Chain) Balances() []zerocore.Payment {
	out := make([]zerocore.Payment, 0, len(c.Core.Accounts))
	for w, a := range c.Core.Accounts {
		out = append(out, zerocore.Payment{Wallet: w, Uzer0: a.LiquidUzer0})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Wallet < out[j].Wallet })
	return out
}

// FormatZer0 renders uzer0 as ZER0 with 6 decimals, integer only.
func FormatZer0(uzer0 int64) string {
	sign := ""
	if uzer0 < 0 {
		sign, uzer0 = "-", -uzer0
	}
	return fmt.Sprintf("%s%d.%06d", sign, uzer0/zerocore.Uzer0PerZer0, uzer0%zerocore.Uzer0PerZer0)
}
