//go:build !devnet

package hybrid

import "errors"

// ErrFaucetDisabled: audit round 1 (A1). The devnet faucet exists
// ONLY under the `devnet` build tag (faucet_devnet.go). A binary
// built without that tag (testnet/mainnet) has no working faucet:
// this stub always refuses, so no handler can expose a mint.
var ErrFaucetDisabled = errors.New("faucet desabilitada: build sem tag devnet")

func (c *Chain) FundForTest(addr string, amountUzer0 int64) error {
	return ErrFaucetDisabled
}
