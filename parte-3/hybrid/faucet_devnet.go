//go:build devnet

package hybrid

import "errors"

// FundForTest credits an address directly (devnet faucet for tests
// and demos; genesis allocation policy is a later part). Audit A1:
// compiled ONLY with `-tags devnet`; never in testnet/mainnet builds.
func (c *Chain) FundForTest(addr string, amountUzer0 int64) error {
	if _, ok := c.Dev.Core.Accounts[addr]; !ok {
		if err := c.Dev.Core.CreateAccount(addr, nil, nil); err != nil {
			return err
		}
	}
	// Move from treasury so supply invariant holds.
	if c.Dev.Core.Treasury < amountUzer0 {
		return errors.New("tesouraria insuficiente")
	}
	c.Dev.Core.Treasury -= amountUzer0
	c.Dev.Paymaster -= amountUzer0
	c.Dev.Core.Accounts[addr].LiquidUzer0 += amountUzer0
	return nil
}
