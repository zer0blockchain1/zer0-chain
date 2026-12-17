// Demo da Parte 6: Vault + Vault Power sobre a emissao ao vivo.
// 100 celulares mineram 8h; um trava 81.000 ZER0 (Power 10x) e
// registra referrals. O total pago nao muda: peso so redistribui.
// Depois, saque grande cai no cooldown de 24h e o guardian libera.
package main

import (
	"fmt"
	"log"

	zerocore "zer0core"
	"zer0devnet/devnet"
	"zer0emission/emission"
	"zer0vault/vault"
)

func main() {
	c, err := vault.New()
	if err != nil {
		log.Fatal(err)
	}
	var ms []*emission.Miner
	for i := 0; i < 100; i++ {
		m, err := c.Emission.AddMiner(fmt.Sprintf("device-%d", i))
		if err != nil {
			log.Fatal(err)
		}
		ms = append(ms, m)
	}
	whale, guardian := ms[0], ms[1]
	z := zerocore.Uzer0PerZer0
	if err := c.Emission.Hybrid.FundForTest(whale.Address, 81_000*z); err != nil {
		log.Fatal(err)
	}
	if err := c.Lock(whale, 81_000*z); err != nil {
		log.Fatal(err)
	}
	for i := 1; i <= 20; i++ {
		if err := c.RegisterReferral(whale, ms[i].Address); err != nil {
			log.Fatal(err)
		}
	}
	info, _ := c.Info(whale.Address)
	fmt.Printf("whale: locked=%s ZER0 power=%.2fx peso_emissao=%.4fx desconto_taxa=%.2f%%\n",
		devnet.FormatZer0(info.LockedUzer0), float64(info.VaultPowerBps)/10000,
		float64(info.EmissionWeightBps)/10000, float64(info.FeeDiscountBps)/100)

	for _, m := range ms {
		if err := c.Emission.Mine(m, 8); err != nil {
			log.Fatal(err)
		}
	}
	rep, err := c.CloseDay()
	if err != nil {
		log.Fatal(err)
	}
	whaleBal, _ := c.Emission.Balance(whale.Address)
	otherBal, _ := c.Emission.Balance(ms[50].Address)
	fmt.Printf("dia %d: pago total=%s ZER0 (orcamento %s) whale=%s outro=%s base_sem_vault=86.400000\n",
		rep.Epoch, devnet.FormatZer0(rep.PaidUzer0), devnet.FormatZer0(rep.BudgetUzer0),
		devnet.FormatZer0(whaleBal), devnet.FormatZer0(otherBal))

	// Saque grande: limite padrao 1.000/dia -> cooldown de 24h.
	if err := c.SetGuardian(whale, guardian.Address); err != nil {
		log.Fatal(err)
	}
	if err := c.Unlock(whale, 50_000*z); err != nil {
		log.Fatal(err)
	}
	info, _ = c.Info(whale.Address)
	fmt.Printf("saque 50.000: pending=%v locked=%s (nada moveu)\n",
		info.Pending != nil, devnet.FormatZer0(info.LockedUzer0))
	if err := c.ExecutePending(whale); err == nil {
		log.Fatal("executou antes das 24h")
	} else {
		fmt.Printf("executar antes das 24h recusado: %v\n", err)
	}
	if err := c.GuardianApprove(guardian, whale.Address); err != nil {
		log.Fatal(err)
	}
	info, _ = c.Info(whale.Address)
	fmt.Printf("guardian liberou para a dona: liquid=%s locked=%s power=%.2fx supply_ok=%v\n",
		devnet.FormatZer0(info.LiquidUzer0), devnet.FormatZer0(info.LockedUzer0),
		float64(info.VaultPowerBps)/10000, c.CheckSupply())
}
