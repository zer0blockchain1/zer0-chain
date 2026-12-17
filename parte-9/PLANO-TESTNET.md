# ZER0 — Parte 9: integração Cosmos SDK + testnet pública

**Alvo:** testnet pública em **20/01/2027** (alvo, não garantia).
**Regra dos 14 dias:** se em **06/01/2027** o go/no-go parcial não estiver
verde, anuncia-se o atraso com nova data — nunca em silêncio.
**Pré-condição imediata:** corrigir o achado crítico C1 e os altos A1/A2 da
`AUDITORIA-RODADA-1.md` antes de qualquer nó público.

## 1. Arquitetura de integração

Princípio: o núcleo de referência testado (Partes 1–8) vira a lógica dos
keepers; o Cosmos SDK entra como casca de consenso, estado persistente,
transações assinadas e rede. **Nenhuma regra econômica é reescrita** — se um
vetor da referência mudar na integração, é bug da integração.

```
Cliente (PWA/WASM minerador · ZEROBANX · /tools · explorer)
        │  tx assinada híbrida ECDSA+ML-DSA-65 · consultas gRPC/REST
App Cosmos SDK (binário único zer0d)
  x/ghost     lotes de fragmentos, atestação, 1 device = 1 miner
  x/emission  epoch diária, EPS, orçamento público do dia
  x/vault     lock/limite/cooldown/guardian, Vault Power
  x/antidump  referência ATH Ratchet, recibo de Shield
  x/dex       pool x*y=k ZER0/USDT, liquidez travada
  x/factory   token supply fixo + Shield herdado, NFT royalty 0
  contas híbridas (ante-handler) · paymaster de gas (tesouraria)
Consenso CometBFT · IBC (Noble USDT — testnet pode abrir sem canal)
```

Regras de integração vindas da rodada de auditoria nº 1:
- Nenhum valor calculado pelo cliente entra em mensagem; keeper recalcula
  (correção estrutural do C1).
- Tempo só do bloco (`ctx.BlockTime()`), nunca de campo de mensagem (M3).
- Sem torneiras de teste no binário público; faucet é serviço externo com
  conta própria e limite, não função do keeper (A1).
- Verificador de prova injetado explicitamente; padrão recusa tudo (A2).
- Estado com poda: recibos expiram, observações agregadas por minuto,
  nonces de epoch fechado são podados (M4).

### Genesis da testnet
- Chain ID `zer0-testnet-1`, denominação `uzer0` (1 ZER0 = 1.000.000 uzer0).
- Supply 1.000.000.000 ZER0 de testnet: 700M pool Faucet/Validação,
  300M Tesouraria/Paymaster, reserva de bounty de até 5M dentro dos 30%.
- Sem valor real: página e faucet dizem isso em destaque; recompensa de
  mineração na testnet é só de testnet até atestação real existir.
- Genesis pública e reproduzível: arquivo no repo + hash publicado no site.

### Validadores iniciais a custo zero
- 4 validadores no lançamento: 2 operados pelo projeto em máquinas
  existentes/free tier, 2 da comunidade convidados publicamente.
- Sem promessa de recompensa em dinheiro; reconhecimento público e
  registro de operador fundador da testnet.
- Sentry/seed simples, chaves de validador fora de qualquer repo,
  runbook público de como entrar/sair do conjunto.
- Honestidade: 4 validadores é descentralização inicial fraca — aceitável
  em testnet sem valor, insuficiente para mainnet (go/no-go da Parte 10).

### Faucet
- Serviço externo (Cloudflare Worker, custo zero) com conta de testnet
  própria, limite por endereço e por IP, captcha simples se abusarem.
- Entrega o bastante para testar conta híbrida, Vault, DEX e Factory.
- Nunca pede seed, nunca pede pagamento, nunca promete conversão para mainnet.

### Explorer público
- Indexador leve lendo o nó (blocos, txs, contas, emissão do dia, pool,
  burn) + página estática no Cloudflare Pages, reaproveitando o relatório
  da Parte 8 como especificação de campos.
- Mostra orçamento de emissão do dia e recompensa estimada por fragmento:
  transparência ao vivo desde a testnet.

### Página /testnet no site
- Arquivo `public/testnet.html` no repo do site (mesmo padrão de /links e
  /tools): o que é, como entrar, faucet, explorer, desafios de quebra por
  módulo, bug bounty e regras, critérios go/no-go e estado atual honesto.
- Link na navegação e na seção Open Audit; anúncio nas 3 redes só depois
  do go, com links marcados por origem.

## 2. Cronograma semana a semana até 20/01/2027

| Semana | Foco | Marco verificável |
|---|---|---|
| 17–23/12/2026 | Correções C1/A1/A2 + M1/M2/M5; publicar repo público da chain (decisão do Jonny) | testes de adulteração verdes; código aberto no ar |
| 24–30/12/2026 | Esqueleto Cosmos SDK: app, contas híbridas no ante-handler, genesis 70/30, paymaster | nó local persistente transferindo com 2 assinaturas |
| 31/12–06/01/2027 | x/ghost + x/emission sobre o núcleo; **06/01: go/no-go parcial** (regra dos 14 dias) | epoch diária pagando em devnet Cosmos; decisão pública |
| 07–13/01/2027 | x/vault + x/dex + x/antidump + x/factory; faucet e explorer | fluxo completo em devnet pública interna |
| 14–20/01/2027 | Rodada multi-IA nº 2 no código integrado, desafios de quebra preparados, página /testnet | **go/no-go testnet**; abertura ou anúncio de atraso |

Folga real: as Partes 1–8 fecharam em uma noite contra cinco semanas de
plano original. A folga vai para integração e auditoria, não para
antecipar promessa.

## 3. Critérios go/no-go da testnet (auditoria aberta)

**GO somente se todos:**
1. Suíte completa verde no código integrado (referência + Cosmos), CI público.
2. Zero achado crítico ou alto aberto da rodada nº 1 e da rodada nº 2.
3. Relatórios das rodadas publicados no repo e linkados na seção Open Audit.
4. Genesis reproduzível por terceiro a partir do repo.
5. Faucet, explorer e página /testnet no ar e testados ao vivo.
6. Bug bounty ativo com regras, escopo e faixas publicadas.
7. Aviso honesto em toda superfície: testnet, sem valor, mineração de
   testnet não converte para mainnet.

**NO-GO:** qualquer item acima vermelho em 20/01 → nova data anunciada
(idealmente já em 06/01 pelo go/no-go parcial), com o motivo publicado.
Atrasar anunciando protege a credibilidade; lançar explorável destrói.

## 4. Depois da testnet (ponte para a Parte 10)

- Desafios nomeados de quebra por módulo, ranking público de caçadores.
- Atestação real Play Integrity/App Attest com a primeira receita.
- Multisig de tesouraria e guardian com cooldown/multisig.
- Mainnet alvo 28/02/2027 só com ≥21 dias de testnet sem crítico aberto,
  bounty operando e Sybil com mitigação mínima demonstrada.
