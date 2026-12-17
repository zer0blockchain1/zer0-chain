# Parte 7 — DEX nativa + AntiDump Shield

Pool ZER0/USDT `x*y=k` dentro da própria chain, liquidez travada
para sempre e o Shield cobrando de quem derruba o preço — com o
recibo exato mostrado antes de vender.

## O que tem

- `dex/dex.go` — a DEX integrada às Partes 1–6:
  - **Pool `x*y=k` ZER0/USDT.** USDT aqui é saldo simulado
    (6 casas); o ativo real entra via Noble IBC na integração
    Cosmos. Sem exchange terceirizada.
  - **Liquidez travada para sempre.** `AddLiquidity` registra
    shares de LP como prova pública de quem proveu, mas não
    existe caminho de remoção: `RemoveLiquidity` sempre falha.
    Rug puxando liquidez é impossível por construção.
  - **AntiDump Shield contínuo, só em vendas de ZER0.**
    `queda = 1 - preçoDeExecução/preçoDeReferência`, onde a
    referência é o ATH Ratchet: `max(TWAP 1h, ATH 24h com decay
    de 0,1%/h, teto 5%/24h)`. Queda < 1% → taxa 0. Queda ≥ 1% →
    taxa = queda × 10, teto 100% do vendido. Medir no preço de
    execução faz o dumper pagar pelo estrago no mesmo trade; e
    com o mercado já abaixo da referência, o Shield continua
    armado para quem vem atrás.
  - **Produto da taxa: 50% burn, 50% LP** (entra na reserva
    ZER0, sobe o `k` para todo mundo). Burn vai para conta de
    burn pública: o invariante de supply da Parte 1 continua
    fechando em 1B e o circulante cai exatamente pelo queimado.
  - **Recibo antes de vender.** `QuoteSell` devolve o recibo
    exato (queda, taxa Shield, burn, LP, taxa base, líquido,
    USDT que sai). `ExecuteSell` só executa contra esse recibo,
    exige confirmação explícita se a taxa Shield for > 0, e
    recusa recibo velho se a pool se mexeu desde a cotação.
    Recibo é de uso único. O que o recibo diz é o que executa.
  - **Taxa base 0,30%** nos dois sentidos, fica na pool.
    Vault Power desconta a taxa **base** até 50% (Parte 6).
    O desconto nunca toca a taxa do Shield: nenhum lock compra
    dump mais barato. Compra de ZER0 nunca paga Shield.

## Números conferidos nos testes (pool 950.000/950.000, preço 1,00)

- Venda normal de 100 ZER0: queda ~0, Shield 0, sai 99,69 USDT.
- Dump com queda de execução de **5%** (vender 50.000): Shield
  **50%** = 25.000 ZER0 (burn 12.500 + LP 12.500), sai
  24.287,77 USDT.
- Dump com queda de **20%** (vender 237.500): Shield no teto
  **100%**, sai 0 USDT, burn 118.750 ZER0.
- Whale Vault Power 10× (81.000 travados): Shield intacto em
  50%, taxa base cai de 30 para 15 bps.
- Depois do dump, venda pequena de 100 ZER0 ainda paga Shield
  de 62,60% (mercado abaixo da referência); compra de
  10.000 USDT sai sem Shield.
- Dump coordenado (10 vendas de 20.000): pool nunca negativa,
  taxa nunca acima do teto, burn total 84.350 ZER0, spot cai
  para 0,863 contra referência 1,000, supply íntegro.

## Como rodar

```sh
go test -tags devnet ./...        # 9 testes (inclui regressão C1 da auditoria)
go run -tags devnet ./cmd/demo    # pool, venda normal, recibo de dump, burn
```

## Limites honestos

- Devnet em memória, um processo: operações viram transação
  híbrida assinada na integração Cosmos SDK; USDT real é
  Noble IBC, aqui é saldo simulado com torneira de teste.
- Um par só (ZER0/USDT). Pares de tokens da Factory herdam o
  Shield na Parte 8.
- Referência ATH/TWAP usa observações da própria pool (sem
  oráculo externo nesta parte); manipulação de referência via
  wash trading de baixa liquidez é risco a tratar com a
  testnet pública e a rodada multi-IA.
- Shares de LP são registro público, não título resgatável —
  liquidez travada para sempre é a regra, não um bug.
- Split burn/LP 50/50 é parâmetro inicial; fundo de cauda
  (reciclagem para emissão) entra quando a cauda for ativada.
