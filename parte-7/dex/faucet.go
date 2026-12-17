//go:build !devnet

package dex

import "errors"

// ErrFaucetDisabled: audit round 1 (A1). Simulated-USDT minting
// exists ONLY under the `devnet` build tag (faucet_devnet.go);
// real USDT arrives via Noble IBC in the integration. A binary
// without the tag has no working mint: this stub always refuses.
var ErrFaucetDisabled = errors.New("faucet desabilitada: build sem tag devnet")

func (c *Chain) MintUsdtForTest(addr string, uusdt int64) error {
	return ErrFaucetDisabled
}
