package main

import (
	"fmt"
	"log"

	"zer0devnet/devnet"
	"zer0hybrid/hybrid"
)

func main() {
	c, err := hybrid.NewChain()
	if err != nil {
		log.Fatal(err)
	}
	alice, _ := hybrid.Generate()
	bob, _ := hybrid.Generate()
	a, b := hybrid.Address(alice.Public()), hybrid.Address(bob.Public())
	fmt.Println("alice:", a)
	fmt.Println("bob:  ", b)
	if err := c.FundForTest(a, 10_000_000); err != nil {
		log.Fatal(err)
	}
	tx := hybrid.Tx{ChainID: devnet.ChainID, From: a, To: b, Amount: 3_000_000, Nonce: 0}
	stx, err := alice.Sign(tx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("assinaturas: ECDSA %d bytes + ML-DSA-65 %d bytes\n", len(stx.SigECDSA), len(stx.SigMLDSA))
	if err := c.Transfer(stx); err != nil {
		log.Fatal(err)
	}
	ab, _ := c.Balance(a)
	bb, _ := c.Balance(b)
	fmt.Printf("alice %s ZER0 | bob %s ZER0 | supply ok=%v\n",
		devnet.FormatZer0(ab), devnet.FormatZer0(bb), c.Dev.CheckSupply())
}
