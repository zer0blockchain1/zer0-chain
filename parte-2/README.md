# ZER0 Chain — Parte 2: devnet local com genesis 70/30

Esqueleto executável da chain sobre o núcleo testado da Parte 1
(`../parte-1/codigo`, pacote `zerocore`). Sem dependências externas;
o Cosmos SDK entra na parte de integração, reusando este comportamento
como referência.

## O que tem

- **Genesis**: supply 1.000.000.000 ZER0 = 700.000.000 pool
  Faucet/Validação (70%) + 300.000.000 tesouraria/paymaster (30%),
  com reserva de bug bounty de 5.000.000 dentro dos 30%.
- **Blocos/epochs**: cada transação vira um bloco; cada dia é um epoch
  fechado com a emissão proporcional suave do núcleo (EMA, clamp
  semanal, tetos, pro-rata, cauda).
- **Transações**: registrar minerador (conta + device), submeter lote
  de fragmentos validado pelo núcleo, transferir ZER0 entre contas.
- **Consultas**: saldo por wallet, pool, tesouraria, lista de saldos
  ordenada, invariante de supply conferida a cada fechamento.

## Rodar

Pré-requisito: Go 1.21+.

```sh
cd parte-2
go test ./...          # genesis, dia completo exato, 3 dias + transferência
go run ./cmd/devnet    # simulação de 3 dias, 1.000 celulares 8h/dia
```

Saída da simulação (conferida em 16/12/2026):

```
chain zer0-devnet-1 | genesis: pool 700000000.000000 ZER0 (70%) | tesouraria 300000000.000000 (30%, bounty 5000000.000000 dentro)
dia 1: orcamento 47434.050000 | pago 47434.049971 | por minerador 47.434049 | saldo wallet-00000 47.434050 | pool restante 699952565.950029 | supply ok=true
dia 2: orcamento 47430.835729 | pago 47430.835718 | por minerador 47.430835 | saldo wallet-00000 94.864886 | pool restante 699905135.114311 | supply ok=true
dia 3: orcamento 47427.621677 | pago 47427.621638 | por minerador 47.427621 | saldo wallet-00000 142.292508 | pool restante 699857707.492673 | supply ok=true
altura final: 4003 blocos | epoch atual: 3
```

O orçamento cai um pouco a cada dia porque o pool diminui (cauda
assintótica): quanto menos supply disponível, menor a emissão.

## Limites honestos desta parte

Devnet de referência em memória: sem consenso, sem rede, sem
persistência em disco e sem assinatura real (contas híbridas são a
Parte 3; atestação anti-Sybil, a Parte 4). Nada aqui é mainnet nem
promessa de ganho.
