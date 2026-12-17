// Command sim runs the Part 5 growth simulation: 30 days,
// 100 -> 10,000 attested phones charging 8h/day, printing the
// public numbers of each epoch (budget, paid, per phone, pool).
package main

import (
	"fmt"
	"os"

	"zer0devnet/devnet"
	"zer0emission/emission"
)

func main() {
	chain, days, err := emission.SimulateGrowth(30, 100, 10_000)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
	fmt.Println("ZER0 emissao ao vivo — 30 dias, 100 -> 10.000 celulares (8h/dia)")
	fmt.Printf("%-4s %-9s %-16s %-16s %-16s %s\n", "dia", "miner.", "orcamento ZER0", "pago ZER0", "por celular", "pool restante ZER0")
	for _, d := range days {
		fmt.Printf("%-4d %-9d %-16s %-16s %-16s %s\n", d.Day, d.Miners,
			devnet.FormatZer0(d.BudgetUzer0), devnet.FormatZer0(d.PaidUzer0),
			devnet.FormatZer0(d.PerPhoneUzer0), devnet.FormatZer0(d.PoolAfter))
	}
	today := chain.Today()
	fmt.Printf("\nHoje (epoch %d): %d mineradores ativos, orcamento estimado %s ZER0, pool %s ZER0\n",
		today.Epoch, today.ActiveMiners,
		devnet.FormatZer0(today.BudgetEstimateUzer0),
		devnet.FormatZer0(today.PoolRemainingUzer0))
	fmt.Println("supply integro:", chain.CheckSupply())
}
