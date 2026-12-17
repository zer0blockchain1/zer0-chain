# ZER0 — Parte 1: núcleo determinístico (Go)

Implementação de referência da especificação em `../ESPECIFICACAO.md`:
contas, lotes de fragmentos (validação de taxa, teto de 100 mil
efetivos/dia, anti-replay de nonce e janela, 1 device = 1 miner,
1 wallet = 1 miner ativo) e fechamento diário da emissão proporcional
suave (EMA 14 dias, clamp semanal de ±7,5%, `B_max`, `r_max`,
pro-rata com peso Vault+referral ≤ 1,25× só redistribuindo, cauda
assintótica pelo fator `R/R0`).

- Go puro, **sem dependências externas**, sem float em caminho de
  dinheiro: tudo inteiro em uzer0 (1 ZER0 = 1.000.000 uzer0),
  raiz quadrada e EMA em ponto fixo com piso a favor do pool.
- `beta` fixo em 0,5 nesta parte (faixa de governança 0,3–0,6
  validada; outros valores entram quando houver raiz n-ésima inteira).
- Prova de fragmento é interface (`ProofVerifier`); o formato real
  e a atestação de device são a Parte 4.

## Como rodar

```sh
go test ./...        # vetores da especificação + invariantes I1–I10
go vet ./...
```

Os testes reproduzem os vetores: 100 mineradores → 86,40 ZER0/dia
cada (teto por fragmento ativo, excedente fica no pool), 10 mil →
15,00, 1 milhão → 0,60 com `B_max`; EMA, pro-rata com peso, taxa
impossível recusada, epoch vazio, replay/sobreposição, clamp semanal,
determinismo, varredura aleatória de 60 epochs conferindo os
invariantes e meia-vida do pool em ~8,9 anos a 10 mil mineradores.

Parâmetros são hipótese interna para decisão — nada aqui é promessa
de ganho, preço ou retorno.
