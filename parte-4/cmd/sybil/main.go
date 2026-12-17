// Simulacao executavel de ataque Sybil (Parte 4). Imprime a tabela
// publicada em SIBYL.md: quantos devices falsos capturam 10/25/50%
// da emissao para redes honestas de 100 / 1.000 / 10.000 mineradores,
// com e sem atestacao. Modelo analitico sobre as formulas da Parte 1
// (pool cheio, celular de referencia 57.600 frag/dia, peso 1,0x).
package main

import (
	"fmt"

	"zer0ghost/ghost"
)

func main() {
	fmt.Println("== Simulacao Sybil ZER0 (emissao proporcional, beta=0,5, pool cheio) ==")
	fmt.Println("device atacante = celular equivalente (57.600 frag/dia); teto desktop 100.000 no fim")
	fmt.Printf("\n%-10s %-8s %-12s %-14s %-16s %-16s\n",
		"honestos", "captura", "devices", "orcamento/dia", "capturado/dia", "por device/dia")
	for _, r := range ghost.SybilTable() {
		fmt.Printf("%-10.0f %-8s %-12.0f %-14.0f %-16.0f %-16.2f\n",
			r.Honest, fmt.Sprintf("%.0f%%", r.Share*100), r.Attacker,
			r.Budget, r.AttackerPerDay, r.PerDevicePerDay)
	}

	fmt.Println("\n== Leitura com/sem atestacao ==")
	fmt.Println("SEM atestacao: 'devices' = emuladores, custo marginal ~zero.")
	fmt.Println("  1.000 emuladores contra 10.000 honestos capturam ~9,1% (~14.302 ZER0/dia).")
	fmt.Println("COM atestacao (Play Integrity/App Attest + chave em hardware):")
	fmt.Println("  os mesmos 9,1% exigem 1.000 celulares reais atestados, carregando,")
	fmt.Println("  1 por wallet; 50% contra 10.000 honestos exige 10.000 aparelhos reais.")
	fmt.Printf("  atacante desktop no teto de 100.000 frag/dia: 50%% contra 10.000 honestos = %.0f PCs reais.\n",
		ghost.DevicesForShare(10_000, 0.50, 100_000))
	fmt.Printf("\nvalvulas: dobrar N cresce o orcamento %.3fx (beta=0,5) ou %.3fx (beta=0,35);\n",
		ghost.BudgetGrowthFactor(2, 0.5), ghost.BudgetGrowthFactor(2, 0.35))
	fmt.Println("EMA de 14 dias + clamp semanal de +-7,5% atrasam esse crescimento;")
	fmt.Println("teto de 100.000 frag/dia/device e peso <=1,25x limitam cada identidade.")
	fmt.Println("\nlimites honestos e mitigacoes: SIBYL.md")
}
