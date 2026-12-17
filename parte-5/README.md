# Parte 5 — Emissão ao vivo na chain

Integra as Partes 1–4 num sistema rodando: epochs automáticos,
fechamento diário pagando a emissão proporcional suave nas contas
híbridas dos mineradores atestados, e consulta pública do dia.

## O que tem

- `emission/emission.go` — a chain integrada:
  - `AddMiner` cria conta híbrida ECDSA + ML-DSA-65 (Parte 3) e
    registra device atestado (Parte 4); `AddEmulatorMiner` sempre
    falha (Sybil captura 0).
  - `Mine` submete lote assinado/atestado de celular carregando,
    com todos os gates da Parte 4.
  - `Tick(now)` fecha automaticamente todo epoch decorrido, em
    ordem; dia vazio emite 0; relógio nunca anda para trás.
  - `CloseDay` paga pro-rata (EMA 14d, clamp ±7,5%/semana, tetos
    `B_max`/`r_max`, peso ≤1,25× só redistribuindo — Parte 1) direto
    nas contas híbridas; recompensa só sai com as duas assinaturas.
  - `Today()` é a faixa estimada pública: epoch, mineradores
    ativos, orçamento estimado do dia, recompensa estimada por
    fragmento, pool restante exato e o relatório do último dia.
    Estimativa é estimativa; número exato só no fechamento.
  - `History()` devolve o registro público de cada dia fechado.
- `emission/sim.go` — simulação de crescimento sem atalho: cada
  minerador é conta híbrida real + device atestado minerando 8h/dia
  pelos gates completos.
- `cmd/sim` — roda 30 dias, 100 → 10.000 celulares.

## Como rodar

```sh
go test ./...        # 4 testes, inclui os 30 dias completos
go run ./cmd/sim     # tabela dia a dia
```

## Números da simulação (30 dias, 100 → 10.000 celulares 8h/dia)

| dia | mineradores | orçamento ZER0 | por celular | pool restante |
|---|---|---|---|---|
| 0 | 100 | 15.000 | **86,40** | 699.991.360 |
| 7 | 304 | 16.125 | 53,04 | 699.891.004 |
| 14 | 924 | 17.334 | 18,76 | 699.769.663 |
| 21 | 2.807 | 18.634 | 6,64 | 699.639.222 |
| 29 | 10.000 | 21.534 | **2,15** | 699.477.464 |

Leitura honesta: crescimento de 100× em 30 dias é extremo, e o
clamp de ±7,5%/semana (I10) segura o orçamento de propósito —
a recompensa por celular cai forte durante a explosão e se
recupera nas semanas seguintes se o número de mineradores
estabilizar, conforme EMA e clamp alcançam a rede (regime
estável a 10 mil = 15,00 ZER0/dia, vetor da Parte 1). É o preço
da suavização: ninguém ganha choque de emissão, nem para cima
nem para baixo. Em 30 dias saíram 522.536 ZER0 do pool de
700 milhões (0,075%); nenhum dia emitiu acima do orçamento e o
supply ficou íntegro em todos os fechamentos.

## Correção encontrada por esta parte

A primeira rodada da simulação expôs um defeito do núcleo
(Parte 1): o clamp semanal só era aplicado no dia do recálculo,
fazendo o orçamento despencar nesse dia e rebater no seguinte
(dia 28 pagaria 2,35 e o dia 29, 10,71 por celular). Corrigido em
`parte-1/codigo/core.go`: o clamp vale em todo fechamento contra
o orçamento fixado no início da semana. Testes das Partes 1–5
rodados de novo, todos verdes, e o teste dos 30 dias agora
também exige ausência de salto de orçamento dia a dia.

## Limites honestos

- Devnet de referência em memória, um processo só: sem consenso,
  rede ou persistência. Cosmos SDK + CometBFT é a integração
  seguinte; as regras de emissão executadas aqui são as de produção.
- Atestação ainda é o verificador de referência da Parte 4
  (Play Integrity/App Attest reais entram com app publicado e
  receita). Sem atestação válida, fragmento não conta — a regra
  já vale; falta o provedor real atrás da interface.
- `Today()` estima com a EMA atual; se a rede explodir hoje, o
  fechamento pode pagar diferente da estimativa. A faixa pública
  deve ser comunicada como estimativa, nunca como promessa.
- Peso Vault+referral (≤1,25×) já redistribui no núcleo, mas
  Vault é a Parte 6; aqui todo minerador está em 1,0×.
