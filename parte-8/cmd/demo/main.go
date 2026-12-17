// Demo: create a fixed-supply token, trade it with the Shield,
// mint/transfer an NFT, and print the explorer summary.
package main

import (
	"fmt"
	"log"
	"os"

	zerocore "zer0core"
	"zer0factory/factory"
)

const Z = zerocore.Uzer0PerZer0
const T = factory.UnitsPerToken

func main() {
	c, err := factory.New()
	if err != nil {
		log.Fatal(err)
	}
	creator, err := c.Dex.Vault.Emission.AddMiner("creator-phone")
	if err != nil {
		log.Fatal(err)
	}
	if err := c.Dex.Vault.Emission.Hybrid.FundForTest(creator.Address, 200_000*Z); err != nil {
		log.Fatal(err)
	}
	if _, err := c.CreateToken(creator, "CAFE", "Cafe Token", 1_000_000*T, 950_000*T, 95_000*Z); err != nil {
		log.Fatal(err)
	}
	fmt.Println("CAFE criado: supply fixo 1.000.000, pool 950.000 CAFE / 95.000 ZER0 travada para sempre")
	fmt.Println("mint extra:", c.MintToken(creator, "CAFE", 1*T))

	r, err := c.QuoteSellToken(creator, "CAFE", 50_000*T)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("recibo dump 50.000 CAFE: queda %d bps, Shield %d bps, burn %d units, sai %d uzer0\n",
		r.DropBps, r.ShieldFeeBps, r.BurnUnits, r.Zer0OutUzer0)
	if _, err := c.ExecuteSellToken(creator, "CAFE", r.ID, true); err != nil {
		log.Fatal(err)
	}

	other, err := c.Dex.Vault.Emission.AddMiner("collector-phone")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := c.CreateCollection(creator, "ARTE", "Arte ZER0", 100); err != nil {
		log.Fatal(err)
	}
	nft, err := c.MintNFT(creator, "ARTE", creator.Address, "ipfs://arte/1")
	if err != nil {
		log.Fatal(err)
	}
	if err := c.TransferNFT(creator, "ARTE", nft.ID, other.Address); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("ARTE#%d mintado e transferido, royalty 0\n", nft.ID)

	snap := c.Explorer()
	fmt.Printf("explorer: epoch %d, tokens %d (burn %d units), nfts %d, factory txs %d, supply OK %v\n",
		snap.Epoch, len(snap.Tokens), snap.Tokens[0].BurnedUnits, len(snap.NFTs), len(snap.FactoryTxs), snap.SupplyInvariantOK)
	if err := os.WriteFile("explorer.html", []byte(c.ExplorerHTML()), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("relatorio HTML gravado em explorer.html")
}
