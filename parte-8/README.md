# Parte 8 — Token/NFT Factory + explorer

Criação de tokens e NFTs dentro da própria chain, negociados na
DEX nativa com o AntiDump Shield herdado, e um explorer de
leitura que mostra o estado real — sem estimativa.

## O que tem

- `factory/factory.go` — a Factory integrada às Partes 1–7:
  - **Token com supply fixo definido na criação.** O supply
    inteiro é emitido uma única vez (criador fica com o supply
    menos o lado token da liquidez inicial). Não existe caminho
    de mint depois: `MintToken` sempre falha. Símbolo único,
    `ZER0`/`USDT` reservados.
  - **Par padrão TOKEN/ZER0** na curva `x*y=k`, liquidez
    **travada para sempre** (sem caminho de remoção) e
    **AntiDump Shield herdado** exatamente como na Parte 7:
    queda < 1% taxa 0; queda ≥ 1% taxa = queda × 10, teto 100%;
    referência ATH Ratchet; recibo exato antes de vender, com
    confirmação explícita se a taxa for > 0 e recusa de recibo
    velho; produto 50% burn do token + 50% LP. Compra nunca
    paga Shield. Taxa base 0,30% com desconto Vault Power só
    na base — o Shield nunca é descontado.
  - **NFT interno:** coleção com max supply (teto duro), mint
    sequencial só pelo criador, transferência só pelo dono,
    metadado público no registro e **royalty 0 por construção**
    — não existe campo para definir royalty, escondido ou não.
  - **Explorer de leitura:** `Explorer()` devolve o snapshot do
    estado real (epoch, alturas, supply/circulante/burn total,
    pool de mineração, tesouraria, emissão do dia, pool
    ZER0/USDT, tokens com supply/burn/pool, coleções, NFTs,
    contas com saldos/tokens/NFTs, blocos da devnet e o log
    público de transações da Factory), `ExplorerJSON()` como
    JSON e `ExplorerHTML()` como relatório HTML simples
    (preto/laranja). Lê o mesmo estado que a chain executa.
  - A reserva ZER0 de cada pool de token vive em conta dedicada
    do núcleo: o invariante de supply de 1B da Parte 1 continua
    fechando.

## Números conferidos nos testes

- CAFE criado: supply fixo 1.000.000 tokens, pool
  950.000 CAFE / 95.000 ZER0 (preço 0,10), criador com 50.000.
  Mint extra recusado; símbolo duplicado e `ZER0` recusados;
  remoção de liquidez recusada.
- Compra de 1.000 ZER0 → 9.866,45 CAFE, sem Shield; venda
  normal de 100 CAFE → 10,18 ZER0, Shield 0.
- Dump de 50.000 CAFE: queda de execução 5% → Shield **50%**
  (25.000 CAFE: burn 12.500 + LP 12.500), sai 2.428,78 ZER0;
  sem confirmação do recibo, recusado; executado = recibo.
  Circulante cai para 987.500; supply fixo intacto.
- NFT ARTE#1 mintado e transferido; mint por não-criador,
  transferência por não-dono e mint acima do max supply
  recusados; royalty 0.
- Explorer após minerar 1 dia + dump + NFT: epoch 1, pool de
  mineração abaixo do genesis (emissão refletida), burn do
  CAFE 12.500 tokens, conta do criador com ARTE#1, JSON
  decodifica igual ao estado, HTML contém token/NFT/liquidez
  travada. Supply ZER0 íntegro em tudo; regressão das
  Partes 1–7 verde.

## Como rodar

```sh
go test -tags devnet ./...        # 6 testes (inclui regressão C1 da auditoria)
go run -tags devnet ./cmd/demo    # cria CAFE, dump com Shield, NFT, explorer.html
```

## Limites honestos

- Devnet em memória, um processo: operações viram transação
  híbrida assinada na integração Cosmos SDK; o explorer vira
  serviço público com indexador na testnet (Parte 9).
- Um par por token (TOKEN/ZER0) e sem roteamento multi-hop
  nesta parte; metadado de NFT é URI pública (conteúdo fora da
  chain, hash/ancoragem entram com a integração).
- Referência ATH/TWAP de cada par usa observações da própria
  pool, como na Parte 7; manipulação em pool de baixa liquidez
  é risco a tratar com testnet pública e rodada multi-IA.
- Shares de LP são registro público, não título resgatável.
- Faucet de testnet e integração ZEROBANX//tools, citados no
  plano da Parte 8, ficam para a testnet pública (Parte 9).
