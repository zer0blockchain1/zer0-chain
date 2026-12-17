// Simulação de 3 dias da devnet ZER0: 1.000 celulares minerando 8h/dia.
package main

import (
	"fmt"
	"log"

	zerocore "zer0core"
	"zer0devnet/devnet"
)

func main() {
	c, err := devnet.Genesis()
	if err != nil {
		log.Fatal(err)
	}
	// Audit A2: explicit test-verifier injection for this devnet
	// simulation only; the core default rejects all proofs.
	c.Core.VerifyProof = zerocore.AcceptNonEmptyProof
	fmt.Printf("chain %s | genesis: pool %s ZER0 (70%%) | tesouraria %s (30%%, bounty %s dentro)\n",
		devnet.ChainID, devnet.FormatZer0(c.Pool()), devnet.FormatZer0(c.Treasury()), devnet.FormatZer0(c.BountyReserve))
	const miners = 1_000
	for i := 0; i < miners; i++ {
		w := fmt.Sprintf("wallet-%05d", i)
		if err := c.RegisterMiner(w, "phone-"+w, zerocore.Mobile); err != nil {
			log.Fatal(err)
		}
	}
	for day := 0; day < 3; day++ {
		start, _ := c.EpochWindow(c.Epoch)
		for i := 0; i < miners; i++ {
			w := fmt.Sprintf("wallet-%05d", i)
			err := c.SubmitBatch(zerocore.Batch{
				DeviceID: "phone-" + w, Wallet: w, Epoch: c.Epoch,
				WindowStart: start, WindowEnd: start + 8*3600,
				Quantity: 57_600, Proof: []byte("proof"), Nonce: 1,
			})
			if err != nil {
				log.Fatal(err)
			}
		}
		res, err := c.CloseDay()
		if err != nil {
			log.Fatal(err)
		}
		bal, _ := c.Balance("wallet-00000")
		fmt.Printf("dia %d: orcamento %s | pago %s | por minerador %s | saldo wallet-00000 %s | pool restante %s | supply ok=%v\n",
			day+1, devnet.FormatZer0(res.Budget), devnet.FormatZer0(res.Paid),
			devnet.FormatZer0(res.Paid/miners), devnet.FormatZer0(bal),
			devnet.FormatZer0(c.Pool()), c.CheckSupply())
	}
	fmt.Printf("altura final: %d blocos | epoch atual: %d\n", c.Height, c.Epoch)
}
