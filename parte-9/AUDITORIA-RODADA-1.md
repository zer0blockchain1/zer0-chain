# ZER0 — Auditoria Aberta, Rodada Multi-IA nº 1 (relatório público)

**Data:** 17/12/2026 · **Escopo:** código de referência das Partes 1–8
(28 arquivos Go, ~6.649 linhas, 56 funções de teste) ·
**Método:** papéis adversariais simulados (atacante econômico, revisor de
criptografia/contas, revisor de estado/determinismo, verificador de
matemática), leitura integral das superfícies de risco, execução da suíte
completa e prova executável do achado crítico.
**Verificação:** `go vet` + `go test ./...` verdes nos 8 módulos nesta rodada.
**Honestidade:** rodada feita por IAs de um mesmo ambiente, não por modelos
independentes de fornecedores diferentes nem por revisor humano externo.
Ela não substitui a testnet pública nem revisão especializada de
criptografia. Nenhum achado abaixo foi inventado: cada um aponta arquivo e
mecanismo, e o crítico foi provado executando.

## Resumo

| Severidade | Quantidade |
|---|---|
| Crítica | 1 |
| Alta | 3 |
| Média | 6 |
| Baixa | 3 |

**Veredito go/no-go para testnet:** NO-GO até corrigir o achado crítico e
remover/neutralizar os três altos. São correções pequenas e conhecidas —
não é um problema de arquitetura, é de superfície de integração.

> **Atualização 17/12/2026 (correções aplicadas):** C1, A1 e A2
> **corrigidos e com testes de regressão** (detalhe em cada achado).
> Suíte completa das Partes 1–8 verde com `go vet` + `go test -tags
> devnet ./...` nos 8 módulos, e `go vet`/`go build ./...` verdes
> também **sem** a tag (binário sem faucet). Restam abertos: A3
> (atestação real, com receita), médios M1–M6 e baixos B1–B3. O
> NO-GO cai para C1/A1/A2; testnet segue condicionada aos demais
> critérios do plano (rodada nº 2, integração Cosmos).

---

## CRÍTICA

### C1 — Recibo de compra forjável drena a pool (DEX e Factory)
- **Arquivos:** `parte-7/dex/dex.go` `ExecuteBuy` · `parte-8/factory/factory.go` `ExecuteBuyToken`
- **Mecanismo:** a venda executa por ID de recibo guardado no estado
  (seguro), mas a compra recebe a struct `BuyReceipt` do chamador e só
  confere comprador e versão da pool. Os campos de valor são exportados:
  quem chama pode pegar uma cotação legítima, alterar `Zer0OutUzer0`
  (ou `TokenOutUnits`) e executar.
- **Prova executada nesta rodada:** pool 950.000 ZER0 / 950.000 USDT;
  cotação honesta de compra com 1.000 USDT = 995,95 ZER0; recibo
  adulterado para 900.000 ZER0 foi **aceito e executado**, supply
  invariante intacto (o roubo é da pool, não de emissão).
- **Correção:** compra igual à venda — recibo guardado no estado,
  execução só por ID, uso único; ou recalcular a cotação dentro da
  execução e recusar divergência. Na integração Cosmos, a regra geral é:
  **nenhum valor calculado pelo cliente entra em mensagem**; o keeper
  recalcula tudo a partir de (conta, ativo, valor de entrada, confirmação).
- **Teste exigido:** recibo adulterado recusado nos dois módulos.
- **Status: CORRIGIDO 17/12/2026.** `BuyReceipt` ganhou `ID` e é
  guardado no estado na cotação (`buyReceipts`); `ExecuteBuy(m,
  receiptID)` e `ExecuteBuyToken(m, symbol, receiptID)` executam só
  por ID, uso único, dono apenas — nenhum valor do chamador entra.
  Regressão: `TestBuyReceiptTamperAttackFails` (DEX, ataque exato
  995,95 → 900.000 ZER0 adulterado não vaza; executado = cotado,
  reuso/ID inexistente/outro comprador recusados, pool intacta) e
  `TestBuyTokenReceiptTamperAttackFails` (Factory, idem).

## ALTAS

### A1 — Torneiras de teste exportadas nos pacotes de produção
- **Arquivos:** `parte-3/hybrid/chain.go` `FundForTest` ·
  `parte-7/dex/dex.go` `MintUsdtForTest`
- **Mecanismo:** funções exportadas que creditam saldo debitando da
  tesouraria / criando USDT simulado. Na referência são faucet de devnet;
  se um handler Cosmos as expuser por descuido, viram mint público.
- **Correção:** mover para `_test.go`/build tag `devnet`, ou renomear e
  travar atrás de flag de genesis que a mainnet não pode ligar. Checklist
  de integração confere ausência no binário de testnet/mainnet.
- **Status: CORRIGIDO 17/12/2026.** Implementações movidas para
  `parte-3/hybrid/faucet_devnet.go` e `parte-7/dex/faucet_devnet.go`
  (`//go:build devnet`); sem a tag, `faucet.go` expõe stub que sempre
  recusa com `ErrFaucetDisabled`. Testes/demos rodam com
  `-tags devnet` (READMEs atualizados); regressão
  `TestFaucetDisabledWithoutDevnetTag` nos dois pacotes, rodada sem
  a tag. Checklist de integração mantém a conferência no binário.

### A2 — Verificador de prova padrão aceita qualquer prova não vazia
- **Arquivo:** `parte-1/codigo/core.go` `AcceptNonEmptyProof`, instalado
  como padrão em `NewCore`
- **Mecanismo:** a Parte 4 colocou os gates reais de atestação/assinatura
  antes do núcleo, mas o padrão do núcleo continua permissivo. Qualquer
  caminho de integração que submeta lote direto ao núcleo sem passar pelo
  `x/ghost` aceita fragmentos forjados até o teto diário por device.
- **Correção:** padrão que **recusa tudo** (`func(Batch) bool { return false }`)
  e injeção explícita do verificador real na montagem do app; teste de que
  app sem verificador não paga emissão.
- **Status: CORRIGIDO 17/12/2026.** `NewCore` instala
  `RejectAllProof`; verificador `nil` também recusa em `SubmitBatch`
  (antes `nil` passava). Injeção explícita só na montagem:
  `ghost.NewEngine` (após os gates de assinatura/atestação) e, como
  opt-in rotulado de simulação, testes/demo da Parte 2 e testes do
  núcleo. `AcceptNonEmptyProof` permanece apenas como opt-in
  explícito de teste/devnet, documentado como nunca-produção.
  Regressão: `TestDefaultVerifierRejectsAll` (padrão e `nil`: lote
  forjado recusado com `ErrBadProof`, epoch fecha pagando 0).

### A3 — Atestação de device ainda é simulada (risco nº 1 conhecido)
- **Arquivo:** `parte-4/ghost/attestation.go` `DevnetVerifier`
- **Mecanismo:** interface e política estão certas e testadas (emulador
  captura 0), mas Play Integrity/App Attest reais exigem app publicado e
  contas de loja. Sem isso, Sybil com aparelhos reais baratos ou farms
  continua sendo o vetor econômico principal da emissão.
- **Correção/cronograma:** integração real com receita; até lá, testnet
  sem recompensa real de mineração, como já decidido no plano. Mainnet
  não abre sem mitigação mínima demonstrada (go/no-go existente).

## MÉDIAS

### M1 — Liquidez desbalanceada manipula preço e referência do Shield
- **Arquivos:** `parte-7/dex/dex.go` `AddLiquidity` (idem Factory)
- **Mecanismo:** aceita qualquer proporção ZER0/USDT; o excesso vira
  doação e desloca o spot, e a observação entra no histórico que alimenta
  TWAP/ATH Ratchet. Em pool rasa, um atacante infla a referência para
  fazer vendas alheias pagarem Shield, ou deprime para vender barato.
- **Correção:** exigir proporção próxima da pool (ex.: desvio ≤1%, excesso
  devolvido/recusado) e não registrar observação de preço em adição de
  liquidez, só em swaps.

### M2 — Referral conta para vários indicantes e sem atividade do indicado
- **Arquivo:** `parte-6/vault/vault.go` `RegisterReferral`
- **Mecanismo:** unicidade é só por indicante: o mesmo indicado pode gerar
  peso para muitos; e não se exige que o indicado mine ou trave algo.
  Peso é limitado a 1,25× e só redistribui, mas anéis de contas baratas
  capturam redistribuição sem trazer mineradores reais.
- **Correção:** um indicado conta para um único indicante (primeiro
  registro vence) e só depois de atividade mínima atestada do indicado.

### M3 — Relógio fornecido pelo chamador
- **Arquivos:** `parte-5/emission/emission.go` `Tick(now)` ·
  `parte-6/vault/vault.go` `Advance(seconds)`
- **Mecanismo:** na referência, quem chama controla o tempo (epochs,
  cooldown de 24h, janelas do Shield). Correto para simulação; na chain,
  tempo tem de vir do bloco (CometBFT), nunca de campo de mensagem.
- **Correção:** na integração, proibir timestamp em mensagens; keeper lê
  `ctx.BlockTime()`; teste de mensagem com tempo forjado ignorado.

### M4 — Crescimento de estado sem expiração (DoS de estado)
- **Arquivos:** recibos de cotação (`parte-7`, `parte-8`), observações de
  preço 48h (`recordObs` a cada operação), nonces/janelas por epoch
  (`parte-1/codigo/core.go`)
- **Mecanismo:** cotações nunca executadas ficam para sempre; spam de
  cotações/observações infla estado e o custo de `ReferenceScaled` é
  O(n) sobre as observações. Em chain pública isso é vetor de DoS e de
  custo de nó.
- **Correção:** recibo com expiração curta e poda; observações agregadas
  por minuto (não por operação); poda de nonces/janelas de epochs fechados.

### M5 — `mulDiv` trunca silenciosamente acima de int64
- **Arquivos:** `parte-7/dex/dex.go`, `parte-8/factory/factory.go`
- **Mecanismo:** usa `big.Int` na multiplicação (bom), mas devolve
  `Int64()` sem checar estouro; valores extremos de token criado na
  Factory (supply definido pelo criador) podem truncar para número
  pequeno/negativo em vez de erro.
- **Correção:** checar `IsInt64()` e propagar erro; teto de supply/unidades
  na criação de token; testes de fronteira.

### M6 — Guardian único e sem prova de vida
- **Arquivo:** `parte-6/vault/vault.go` `SetGuardian`/`GuardianApprove`
- **Mecanismo:** um guardian só, trocável instantaneamente pelo dono —
  se a chave do dono vaza, o atacante troca o guardian e aprova o saque
  em cooldown, anulando o freio anti-roubo.
- **Correção:** troca de guardian também com cooldown de 24h e aviso;
  multisig/social recovery antes da mainnet (já no plano).

## BAIXAS

### B1 — `panic` em tipo inesperado de chave ML-DSA
- `parte-3/hybrid/hybrid.go:73`. Em nó validador, panic é parada de rede.
  Trocar por erro propagado; regra geral: nenhum panic alcançável por
  entrada externa.

### B2 — Saída do explorer não determinística em coleções/NFTs
- `parte-8/factory/factory.go` `Explorer()` itera mapas sem ordenar
  coleções e NFTs (tokens e contas já ordenam). Não afeta consenso na
  referência, mas explorer público deve ser estável e comparável.

### B3 — Float só em simulação, mas sem cerca no CI
- `parte-4/ghost/sybil.go` e `parte-5/emission/sim.go` usam float64 fora
  do caminho de dinheiro, documentado. Adicionar checagem no CI para
  float nunca entrar em pacote de estado/keeper.

## O que foi atacado e resistiu (registro positivo)

- Emissão: orçamento nunca excedido, pool nunca negativa, peso ≤1,25× só
  redistribui com total idêntico, clamp/EMA sem salto explorável na
  simulação de 30 dias com crescimento 100×.
- Venda na DEX/Factory: recibo exato prévio, uso único, recibo velho
  recusado, Shield nunca descontado por Vault Power, liquidez irremovível.
- Contas híbridas: adulteração de qualquer assinatura recusada, replay
  por nonce recusado, migração mata o endereço legado.
- Ghost: replay, janela sobreposta, taxa impossível, 2º device e
  emulador sem atestação recusados; teto diário respeitado.
- Vault: cooldown recusa 1s antes e executa no prazo, guardian recebe 0
  e não inicia saque, allowance infinita recusada.
- Factory: mint extra impossível, símbolo reservado/duplicado recusado,
  royalty 0 por construção, HTML do explorer com escape de campos.
- Supply: invariante de 1B íntegra em todos os testes e na prova do C1.
- Segredos: nenhum segredo/chave/endereço de tesouraria no código.

## Fila de correção antes do go da testnet

1. ~~C1 (recibo de compra por ID) + testes de adulteração~~ — **corrigido 17/12/2026**.
2. ~~A1/A2 (torneiras e verificador padrão)~~ — **corrigidos 17/12/2026**.
3. M1/M2/M4/M5 — corrigir ou aceitar publicamente com justificativa.
4. A3/M3/M6 — resolvidos pela integração Cosmos e pelo cronograma
   (atestação real com receita; tempo de bloco; guardian com cooldown).
5. B1–B3 — correções rápidas junto do pacote acima.
