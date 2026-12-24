package app

import sdk "github.com/cosmos/cosmos-sdk/types"

// Chain identity constants for ZER0 (testnet skeleton, Parte 9).
const (
	Bech32Prefix         = "zer0"
	Bech32PrefixValAddr  = "zer0valoper"
	Bech32PrefixConsAddr = "zer0valcons"
	// BondDenom is the staking / native denom: 1 ZER0 = 1_000_000 uzer0.
	BondDenom = "uzer0"
	// ChainID is the testnet chain id (genesis script default).
	ChainID = "zer0-testnet-1"
	// Fixed supply: 1_000_000_000 ZER0 in uzer0. No x/mint module is
	// wired, so nothing mints beyond genesis.
	TotalSupplyUzer0 = "1000000000000000"
	PoolUzer0        = "700000000000000" // 70% Faucet/Validação (Ghost emission pool)
	TreasuryUzer0    = "300000000000000" // 30% Tesouraria/Paymaster (incl. bounty reserve <=5M ZER0)
)

// Set ZER0 bech32 prefixes before any keeper is constructed (bank keeper
// validates the gov authority address against the account prefix).
func init() {
	cfg := sdk.GetConfig()
	cfg.SetBech32PrefixForAccount(Bech32Prefix, Bech32Prefix+"pub")
	cfg.SetBech32PrefixForValidator(Bech32PrefixValAddr, Bech32PrefixValAddr+"pub")
	cfg.SetBech32PrefixForConsensusNode(Bech32PrefixConsAddr, Bech32PrefixConsAddr+"pub")
}
