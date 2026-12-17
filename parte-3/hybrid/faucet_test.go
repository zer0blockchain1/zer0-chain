//go:build !devnet

package hybrid

import "testing"

// Audit A1: without the devnet tag the faucet must refuse.
func TestFaucetDisabledWithoutDevnetTag(t *testing.T) {
	c, err := NewChain()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.FundForTest("z0h-anyone", 1_000_000); err != ErrFaucetDisabled {
		t.Fatalf("faucet sem tag devnet: err=%v, esperado ErrFaucetDisabled", err)
	}
}
