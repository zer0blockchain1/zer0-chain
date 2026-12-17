package main

import (
	"fmt"
	"log"

	zerocore "zer0core"
	"zer0dex/dex"
)

const Z = zerocore.Uzer0PerZer0
const U = dex.UusdtPerUsdt

func main() {
	c, err := dex.New()
	if err != nil {
		log.Fatal(err)
	}
	lp, err := c.Vault.Emission.AddMiner("lp-phone")
	if err != nil {
		log.Fatal(err)
	}
	_ = c.Vault.Emission.Hybrid.FundForTest(lp.Address, 950_000*Z)
	_ = c.MintUsdtForTest(lp.Address, 950_000*U)
	if _, err := c.AddLiquidity(lp, 950_000*Z, 950_000*U); err != nil {
		log.Fatal(err)
	}
	seller, err := c.Vault.Emission.AddMiner("seller-phone")
	if err != nil {
		log.Fatal(err)
	}
	_ = c.Vault.Emission.Hybrid.FundForTest(seller.Address, 300_000*Z)

	fmt.Println("pool 950.000 ZER0 / 950.000 USDT, preco 1.00, liquidez travada para sempre")

	r, err := c.QuoteSell(seller, 100*Z)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("venda normal 100 ZER0: drop %dbps, shield %d, sai %.2f USDT\n",
		r.DropBps, r.ShieldFeeUzer0, float64(r.UsdtOutUusdt)/float64(U))
	if _, err := c.ExecuteSell(seller, r.ID, false); err != nil {
		log.Fatal(err)
	}

	r, err = c.QuoteSell(seller, 50_000*Z)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("recibo dump 50.000 ZER0: drop %dbps, shield %dbps = %d ZER0 (burn %d + LP %d), sai %.2f USDT\n",
		r.DropBps, r.ShieldFeeBps, r.ShieldFeeUzer0/Z, r.BurnUzer0/Z, r.ToLPUzer0/Z,
		float64(r.UsdtOutUusdt)/float64(U))
	if _, err := c.ExecuteSell(seller, r.ID, true); err != nil {
		log.Fatal(err)
	}

	info := c.Info()
	fmt.Printf("pool agora: %d ZER0 / %d USDT, burn total %d ZER0, supply ok=%v\n",
		info.ReserveZer0Uzer0/Z, info.ReserveUsdtUusdt/U, info.BurnedUzer0/Z, c.CheckSupply())
	fmt.Println("remover liquidez:", c.RemoveLiquidity(lp, 1))
}
