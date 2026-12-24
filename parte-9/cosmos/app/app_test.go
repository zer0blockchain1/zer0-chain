package app_test

import (
	"encoding/json"
	"math/big"
	"testing"

	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"

	zer0app "github.com/zer0blockchain1/zer0-chain/cosmos/app"

	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
)

func TestSupplySplit7030(t *testing.T) {
	total, _ := new(big.Int).SetString(zer0app.TotalSupplyUzer0, 10)
	pool, _ := new(big.Int).SetString(zer0app.PoolUzer0, 10)
	treasury, _ := new(big.Int).SetString(zer0app.TreasuryUzer0, 10)
	require.Equal(t, total, new(big.Int).Add(pool, treasury))
	require.Equal(t, "uzer0", zer0app.BondDenom)
}

func TestDefaultGenesisZer0Identity(t *testing.T) {
	a := zer0app.NewZer0App(log.NewNopLogger(), dbm.NewMemDB(), true,
		simtestutil.NewAppOptionsWithFlagHome(t.TempDir()))
	genesis := a.DefaultGenesis()

	var staking struct {
		Params struct {
			BondDenom string `json:"bond_denom"`
		} `json:"params"`
	}
	require.NoError(t, json.Unmarshal(genesis["staking"], &staking))
	require.Equal(t, "uzer0", staking.Params.BondDenom)

	var mint struct {
		Params struct {
			MintDenom    string `json:"mint_denom"`
			InflationMax string `json:"inflation_max"`
		} `json:"params"`
		Minter struct {
			Inflation string `json:"inflation"`
		} `json:"minter"`
	}
	require.NoError(t, json.Unmarshal(genesis["mint"], &mint))
	require.Equal(t, "uzer0", mint.Params.MintDenom)
	require.Equal(t, "0.000000000000000000", mint.Params.InflationMax)
	require.Equal(t, "0.000000000000000000", mint.Minter.Inflation)
}
