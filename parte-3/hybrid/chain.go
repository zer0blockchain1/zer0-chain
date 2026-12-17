package hybrid

import (
	"errors"
	"fmt"

	"zer0devnet/devnet"
)

// Chain wraps the Part 2 devnet with hybrid-account enforcement:
// balances live in the devnet keyed by address; a transfer only
// executes with BOTH signatures valid and the next nonce.
type Chain struct {
	Dev    *devnet.Chain
	nonces map[string]uint64
	legacy map[string]bool // legacy addresses already migrated (dead)
}

func NewChain() (*Chain, error) {
	dev, err := devnet.Genesis()
	if err != nil {
		return nil, err
	}
	return &Chain{Dev: dev, nonces: map[string]uint64{}, legacy: map[string]bool{}}, nil
}

var ErrBadNonce = errors.New("nonce incorreto (replay ou fora de ordem)")

// Transfer executes a hybrid-signed transfer. Tampered, missing or
// single signatures are rejected before any balance changes.
func (c *Chain) Transfer(stx SignedTx) error {
	if c.legacy[stx.Tx.From] {
		return ErrLegacyOnly
	}
	if stx.Tx.ChainID != devnet.ChainID {
		return fmt.Errorf("chain errada: %s", stx.Tx.ChainID)
	}
	if err := Verify(stx); err != nil {
		return err
	}
	if stx.Tx.Nonce != c.nonces[stx.Tx.From] {
		return ErrBadNonce
	}
	if _, ok := c.Dev.Core.Accounts[stx.Tx.To]; !ok {
		if err := c.Dev.Core.CreateAccount(stx.Tx.To, nil, nil); err != nil {
			return err
		}
	}
	if err := c.Dev.Transfer(stx.Tx.From, stx.Tx.To, stx.Tx.Amount); err != nil {
		return err
	}
	c.nonces[stx.Tx.From]++
	return nil
}

// MigrateAccount moves the whole legacy balance to the new hybrid
// address and kills the legacy address for future transfers.
func (c *Chain) MigrateAccount(m Migration) (string, error) {
	newAddr, err := VerifyMigration(m)
	if err != nil {
		return "", err
	}
	if c.legacy[m.LegacyAddr] {
		return "", errors.New("conta legada ja migrada")
	}
	bal, ok := c.Dev.Balance(m.LegacyAddr)
	if !ok {
		return "", errors.New("conta legada nao existe")
	}
	if _, ok := c.Dev.Core.Accounts[newAddr]; !ok {
		if err := c.Dev.Core.CreateAccount(newAddr, nil, nil); err != nil {
			return "", err
		}
	}
	if bal > 0 {
		if err := c.Dev.Transfer(m.LegacyAddr, newAddr, bal); err != nil {
			return "", err
		}
	}
	c.legacy[m.LegacyAddr] = true
	return newAddr, nil
}

func (c *Chain) Balance(addr string) (int64, bool) { return c.Dev.Balance(addr) }
func (c *Chain) Nonce(addr string) uint64          { return c.nonces[addr] }
