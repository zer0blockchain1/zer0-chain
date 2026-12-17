# Parte 6 — Vault + Vault Power

Vault nativo sobre a emissão ao vivo da Parte 5: travar ZER0 dá
Vault Power, protege contra saque impulsivo/roubo e pesa um
pouco na emissão — sem nunca emitir um ZER0 a mais.

## O que tem

- `vault/vault.go` — o Vault integrado à chain das Partes 1–5:
  - **Lock instantâneo**: líquido → travado, sem espera.
  - **Unlock instantâneo até o limite diário** (padrão
    1.000 ZER0/dia saindo da proteção, configurável pelo dono;
    limite zero/negativo é recusado). Acima do limite restante, o
    saque inteiro entra em **cooldown de 24h** como pendente:
    fundos continuam travados e reservados, nada move.
  - **Gasto direto do Vault** (`SpendFromVault`): destrava e
    transfere atomicamente sob o mesmo limite; saque grande em
    cooldown mantém o destino fixo, sem redirecionar depois.
  - **Cancelar pendente** é o freio anti-roubo: mesmo com as
    chaves roubadas, saque grande espera 24h e pode ser cancelado
    antes de qualquer fundo mover.
  - **Guardian release**: o dono nomeia um guardian que pode
    aprovar o saque em cooldown para liberação imediata **para o
    dono** — e só isso. Guardian não inicia saque, não muda
    limite e nunca recebe os fundos.
  - **Sem aprovações infinitas**: allowance é sempre teto finito
    explícito, decrementado a cada uso e limitado também pelo
    limite diário do dono; o sentinela de infinito é recusado.
  - **Vault Power = 1 + sqrt(locked/1000)**, teto 10× (81.000
    ZER0 travados = 10×; 1.000 = 2×; 250 = 1,5×), aritmética
    inteira. O Power grande vale para desconto de taxa (até 50%)
    e prioridade — consultas públicas em `Info()`.
  - **Peso na emissão pequeno de propósito**: Vault contribui no
    máximo +0,10× (escalado pelo Power) e referral +0,01× por
    indicado até +0,15×; total com teto rígido de **1,25×** no
    núcleo da Parte 1. Peso só redistribui o orçamento fixo do
    dia — não cria emissão, não drena o pool mais rápido e não
    vende a mineração para quem tem dinheiro.
- `cmd/demo` — 100 celulares minerando, uma whale com Power 10×,
  saque grande em cooldown e liberação pelo guardian.

## Como rodar

```sh
go test -tags devnet ./...      # 8 testes
go run -tags devnet ./cmd/demo  # demo narrada
```

## Números conferidos (testes + demo)

| cenário | resultado |
|---|---|
| Power: 250 / 1.000 / 9.000 / 81.000 travados | 1,5× / 2× / 4× / 10× (teto) |
| 100 celulares 8h, sem vault | 86,40 ZER0 cada, total 8.640 |
| mesmos 100, whale Power 10× + 20 referrals | peso 1,25×, whale **107,73**, outro **86,18**, **total idêntico 8.640** |
| saque 50.000 com limite 1.000/dia | cooldown 24h, nada move; executar antes recusado |
| guardian aprova | libera para a dona na hora; guardian recebe 0 |
| allowance 300, gastar 200 + 200 | segundo recusa (restam 100); infinito recusado |

O total idêntico com e sem peso é o invariante central desta
parte: Vault Power e referral redistribuem dentro do orçamento,
nunca aumentam a emissão.

## Limites honestos

- Devnet de referência em memória, um processo só: sem consenso,
  rede ou persistência. Na integração Cosmos SDK, cada operação
  do Vault vira transação assinada pelas duas chaves híbridas
  (aqui, deter as chaves do minerador autoriza, como na Parte 5).
- O limite diário governa o que sai do Vault; saldo líquido fora
  do Vault transfere pelas regras normais da conta híbrida. A
  proteção vale para o que está travado — travar é a decisão.
- Guardian é uma conta só nesta parte; guardian multisig/social
  recovery completo é evolução posterior, antes da mainnet.
- Desconto de taxa e prioridade são consultas do Power; a taxa
  em si nasce com a DEX (Parte 7).
- `FundForTest` (torneira da tesouraria) só existe para testes e
  demo na devnet; não é faucet de produção.
