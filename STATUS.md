# ZER0 BLOCKCHAIN — Estado da chain de referência

**Atualizado:** 17/12/2026, após correções C1/A1/A2 da rodada de auditoria nº 1 (Parte 9).
**Verificação:** suíte completa verde nos 8 módulos — `go vet` + `go test -tags devnet ./...` (61 funções de teste), e `go vet`/`go build ./...` verdes sem a tag (binário sem faucet).

## O que existe hoje

| Parte | Entrega | Estado |
|---|---|---|
| 1 | Núcleo determinístico: contas, fragmentos, emissão proporcional suave, 10 invariantes | ✅ testado |
| 2 | Devnet em memória, genesis 70/30 (pool Faucet/Validação / Tesouraria-Paymaster) | ✅ testado |
| 3 | Contas híbridas ECDSA + ML-DSA-65 real (CIRCL/Cloudflare), migração de conta antiga | ✅ testado |
| 4 | Ghost Mining + anti-Sybil (só carregando, 1 device = 1 miner, replay recusado) | ✅ testado |
| 5 | Emissão ao vivo nas contas híbridas, epochs diários, simulação de 30 dias | ✅ testado |
| 6 | Vault (limite diário, cooldown 24h cancelável, guardian só para o dono, sem aprovação infinita) + Vault Power cap 10×, peso na emissão ≤1,25× só redistribuindo | ✅ testado |
| 7 | DEX nativa x*y=k, liquidez travada para sempre, AntiDump Shield contínuo com recibo exato antes de vender | ✅ testado |
| 8 | Token Factory supply fixo + Shield herdado, NFT interno royalty 0, explorer de leitura (JSON/HTML) | ✅ testado |

**Tamanho:** 34 arquivos Go, 61 funções de teste (56 originais + 5 de regressão da auditoria: C1×2, A1×2, A2×1).
**Segredos:** varredura feita — nenhum segredo, senha, chave ou endereço de tesouraria no código.

## Limites honestos (o que isto ainda NÃO é)

- É a **implementação de referência em memória, um processo só**: sem consenso, rede ou persistência. A integração Cosmos SDK + CometBFT (transações híbridas assinadas, validadores, IBC/Noble para USDT real) é o trabalho da Parte 9.
- **Atestação real de device** (Play Integrity / App Attest) continua pendente — entra com receita; sem ela, testnet abre sem recompensa real de mineração.
- USDT é simulado; torneiras (`FundForTest`/`MintUsdtForTest`) só compilam com a build tag `devnet` (auditoria A1) — sem a tag, stub recusa. Faucet de testnet e integração ZEROBANX//tools ficam para a Parte 9.
- Referência ATH/TWAP usa observações da própria pool; manipulação em pool de baixa liquidez é risco nomeado para a rodada multi-IA e a testnet pública.
- Guardian é uma conta só; multisig/social recovery completo antes da mainnet.

## O ponto que a Open Audit cobra agora

A seção **Open Audit, Always On** já está no site prometendo "código 100% aberto, sem teste não entra". Hoje o código das 8 partes vive só aqui dentro, sem commit público. Publicar é o que transforma a promessa em prova — e é também o ativo de autoridade mais forte para o anúncio do site novo.

**Recomendação:** repositório público separado `zer0blockchain1/zer0-chain` (o repo atual é o do site; misturar chain e site confunde auditor e contribuidor), com este STATUS como README de entrada, PLANO.md e as 8 partes. Pacote pronto em `zer0-chain-referencia.zip`, ao lado desta pasta.

## Parte 9 — testnet pública (alvo 20/01/2027), em passos pequenos

1. Publicar o código de referência (decisão acima) — destrava a camada 1 da Open Audit.
2. ~~Rodada multi-IA nº 1~~ — feita (`parte-9/AUDITORIA-RODADA-1.md`): 1 crítico + 3 altos + 6 médios + 3 baixos. **C1/A1/A2 corrigidos com regressão em 17/12/2026**; restam A3 (atestação real), médios e baixos.
3. Integração Cosmos SDK: módulos x/ghost, x/emission, x/vault, x/antidump, x/dex, x/factory sobre o núcleo testado.
4. Nó devnet persistente + explorer público com indexador + faucet de testnet.
5. Desafios nomeados de quebra por módulo + bug bounty ativo (reserva até 5M ZER0).
6. Go/no-go público: testes verdes, zero crítico aberto, relatórios publicados. No-go atrasa anunciando 14 dias antes.

O cronograma original previa as Partes 1–8 ao longo de cinco semanas; elas fecharam na primeira noite. Isso não antecipa promessa nenhuma — vira folga para integração e auditoria, que é onde o risco real mora.
