//go:build !devnet

package dex

import "testing"

// Audit A1: without the devnet tag the USDT mint must refuse.
func TestFaucetDisabledWithoutDevnetTag(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.MintUsdtForTest("z0h-anyone", 1_000_000); err != ErrFaucetDisabled {
		t.Fatalf("mint sem tag devnet: err=%v, esperado ErrFaucetDisabled", err)
	}
	if c.UsdtBalance("z0h-anyone") != 0 {
		t.Fatal("mint desabilitado creditou saldo")
	}
}
