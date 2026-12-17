//go:build devnet

package dex

// MintUsdtForTest credits simulated USDT (IBC Noble in integration).
// Audit A1: compiled ONLY with `-tags devnet`.
func (c *Chain) MintUsdtForTest(addr string, uusdt int64) error {
	if uusdt <= 0 {
		return ErrBadAmount
	}
	c.usdt[addr] += uusdt
	return nil
}
