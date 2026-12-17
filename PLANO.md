# ZER0 BLOCKCHAIN — Plano de construção da chain

**Decisão do Jonny (16/12/2026):** migrar tudo para o Muse, incluindo a blockchain; a meta.ai vira reserva. Este plano organiza a construção em **partes pequenas, cada uma com entregável testável e aprovação antes da próxima** — o jeito de trabalho que o Jonny definiu.

**Alvos (não garantias):** testnet pública 20/01/2027 · mainnet + mineração real 28/02/2027, condicionados aos critérios go/no-go públicos da auditoria aberta; atraso se anuncia 14 dias antes, nunca em silêncio.

**Essência que a arquitetura serve:** ecossistema financeiro integrado modelo Apple (tudo feito por nós, tudo conversando, migração com mínimo atrito), quantum resistant desde o dia 1, mineração no celular, custo zero até faturar (GitHub + Cloudflare), transparência ao vivo.

---

## 1. Recomendação de stack — resolvendo Cosmos SDK × Move

### Recomendação: **Cosmos SDK + CometBFT (Go)**, módulos próprios `x/ghost`, `x/emission`, `x/vault`, `x/antidump`, `x/dex`, `x/factory`

| Critério | Cosmos SDK + CometBFT | Move (Aptos/Sui) | L2 EVM (OP Stack) | L1 do zero |
|---|---|---|---|---|
| Consenso pronto e provado | ✅ CometBFT (BFT, finalização rápida) | ✅ (framework deles) | herda Ethereum | ❌ escrever consenso = risco máximo |
| USDT via Noble/IBC (dossiê) | ✅ nativo | ❌ ponte nova | ✅ via Ethereum | ❌ |
| Assinatura híbrida ECDSA+ML-DSA-65 | ✅ tipo de conta customizado | ⚠️ possível, menos caminho pronto | ❌ conta EVM não suporta nativamente | ✅ mas tudo manual |
| Módulos do dossiê (`x/...`) | ✅ já desenhados nesse formato | ❌ reescrever tudo em Move | ⚠️ contratos Solidity | ❌ |
| Operar com equipe mínima + IA | ✅ Go, binário único, docs vastas | ⚠️ ecossistema menor | ⚠️ sequencer, custos em ETH | ❌ |
| Custo zero p/ desenvolver/testar | ✅ | ✅ | ⚠️ taxas de L1 | ✅ |
| Modelo de recursos p/ Vault | ⚠️ via módulo | ✅ forte nativamente | ⚠️ via contrato | ⚠️ |

**Por quê, em uma frase:** é a única opção que entrega consenso provado, IBC para o par ZER0/USDT do dossiê, conta customizável para a assinatura híbrida pós-quântica e os módulos já desenhados — sem pagar pedágio de L1 alheia nem apostar a segurança num consenso escrito às pressas.

**O que fica de fora deliberadamente:** criptografia própria (ML-DSA-65 via biblioteca consagrada e auditada, ex. implementação de referência/biblioteca mantida — a escolha final passa pela rodada multi-IA e por vetores de teste oficiais do NIST); Move (o `vault.move` do dossiê vira especificação de comportamento do módulo `x/vault`, não código); exchange terceirizada (DEX nativa, como decidido).

**Camadas do ecossistema (modelo Apple):**

```
Apps integrados        ZEROBANX (wallet) · /tools · /links · Clube · PDV/Vale Vivo (depois)
        │  uma conta, uma identidade, APIs internas
Serviços               explorer · faucet · indexador · notificações
        │
Chain (Cosmos SDK)     x/ghost  x/emission  x/vault  x/antidump  x/dex  x/factory
        │              contas híbridas ECDSA+ML-DSA-65 · paymaster (gas ~zero)
Consenso               CometBFT · validadores · IBC (Noble USDT)
```

---

## 2. Partes em ordem — entregável + teste de cada uma

Regra da casa (auditoria aberta): **sem teste, sem merge**; cada parte só avança com o teste verde e o OK do Jonny.

### Parte 1 — Núcleo determinístico: contas, fragmentos, emissão *(esta entrega)*
- **Entregável:** especificação executável em `parte-1/` (tipos, transições de estado, fórmula EPS em aritmética inteira, invariantes, vetores de teste).
- **Teste:** vetores conferidos por cálculo; na etapa seguinte, implementação de referência + testes de propriedade reproduzem todos os vetores.
- **Por que primeiro:** é o coração econômico; se a emissão estiver errada, todo o resto nasce errado. Não depende de consenso nem de rede.

### Parte 2 — Esqueleto da chain (devnet local)
- **Entregável:** app Cosmos SDK rodando local: genesis com supply 1.000.000.000 (70% pool Faucet/Validação, 30% Tesouraria/Paymaster, reserva de bounty de até 5.000.000 dentro dos 30%), transferências, paymaster de gas.
- **Teste:** subir nó local, transferir entre contas, conferir supply e saldos por consulta; reiniciar e o estado persiste.

### Parte 3 — Contas híbridas quantum resistant
- **Entregável:** tipo de conta ECDSA+ML-DSA-65 (biblioteca consagrada), criação de conta, assinatura e verificação das duas assinaturas, migração de conta só-ECDSA.
- **Teste:** vetores oficiais ML-DSA-65; transação só é aceita com as duas assinaturas válidas; assinatura adulterada é recusada.

### Parte 4 — Ghost Mining: fragmentos validados + anti-Sybil
- **Entregável:** módulo `x/ghost` recebendo lotes de fragmentos (mobile ~2 frag/s só carregando, desktop ~5 frag/s com teto de 100.000 efetivos/dia), 1 device = 1 miner, 1 wallet = 1 miner ativo, atestação de device (Play Integrity/App Attest ou equivalente) e cliente minerador PWA/WASM.
- **Teste:** fragmento replay é recusado; teto por device respeitado; emulador sem atestação não conta; simulação de ataque Sybil publicada.
- **⚠️ Item crítico nº 1 do projeto:** se atestação falhar, a emissão proporcional é explorável (ver documento de emissão, seção 4). Esta parte decide a viabilidade da mainnet.

### Parte 5 — Emissão ao vivo na chain
- **Entregável:** módulo `x/emission` executando a Parte 1 a cada epoch diária (EMA 14 dias, clamp ±7,5%/semana, tetos, pro-rata, peso Vault+referral ≤1,25× só redistribuindo), com faixa estimada pública do dia.
- **Teste:** 30 dias simulados acelerados reproduzem a tabela de cenários; nenhum dia emite acima do orçamento; pool nunca fica negativo.

### Parte 6 — Vault + Vault Power
- **Entregável:** travar/destravar com unlock instantâneo, limites de gasto, cooldown de 24h para saques grandes, guardian release; Vault Power `1+sqrt(locked/1000)` cap 10× valendo para taxas/prioridade/limites (peso na emissão limitado a 1,25× somado, conforme proposta).
- **Teste:** Vault nunca libera mais do que travado; cooldown e limites recusam o que devem recusar (testes de propriedade).

### Parte 7 — DEX nativa + AntiDump Shield
- **Entregável:** pool `x*y=k`, par ZER0/USDT via IBC Noble, liquidez travada, Shield contínuo (queda ≥1%/24h → taxa = queda×10, teto 100%, referência ATH Ratchet, taxa visível antes de vender, divisão burn/LP/fundo de cauda).
- **Teste:** simulação de dump coordenado; taxa nunca passa de 100%; pool nunca negativa; recibo pré-venda mostra a taxa exata cobrada.

### Parte 8 — Token/NFT Factory + ecossistema
- **Entregável:** criação de tokens (par padrão TOKEN/ZER0, Shield herdado) e NFTs internos; explorer público, faucet de testnet, integração ZEROBANX e /tools com a chain.
- **Teste:** criar token e NFT em devnet, negociar na DEX com Shield aplicado, ver tudo no explorer.

### Parte 9 — Testnet pública (alvo 20/01/2027)
- **Entregável:** rede pública com validadores, faucet, desafios nomeados de quebra por módulo, página de segurança e bug bounty ativo (reserva de até 5M ZER0), relatórios multi-IA publicados.
- **Go/no-go:** testes verdes, zero crítico aberto, relatórios publicados. No-go = atrasa anunciando 14 dias antes.

### Parte 10 — Mainnet (alvo 28/02/2027)
- **Entregável:** código congelado, 2ª rodada multi-IA, tetos iniciais de valor + circuit breaker públicos, conjunto inicial de validadores, genesis pública e reproduzível.
- **Go/no-go:** ≥21 dias de testnet sem crítico aberto, bounty operando, Sybil com mitigação mínima demonstrada. No-go = atrasa anunciando.

---

## 3. Cronograma realista até a testnet (alvo, não garantia)

| Semana | Foco | Marco verificável |
|---|---|---|
| 17–23/12/2026 | Parte 1 aprovada → implementação de referência + testes | vetores verdes |
| 24–30/12/2026 | Parte 2 (devnet) + início Parte 3 | nó local transferindo |
| 31/12–06/01/2027 | Parte 3 (contas híbridas) + Parte 4 desenho anti-Sybil | tx com 2 assinaturas |
| 07–13/01/2027 | Parte 4 (ghost) + Parte 5 (emissão ao vivo) | epoch diária pagando em devnet |
| 14–20/01/2027 | Partes 6–7 em escopo mínimo de testnet + auditoria aberta rodada 1 | **go/no-go testnet** |
| 21/01–28/02/2027 | Testnet pública, desafios de quebra, Partes 7–8 completas, correções | **go/no-go mainnet** |

**Escopo honesto:** a testnet de 20/01 pode nascer com Partes 1–6 e DEX em forma mínima; Factory completa pode entrar durante a testnet. Se o anti-Sybil (Parte 4) não ficar pronto, a testnet abre **sem recompensa real de mineração** (só testnet) e a mainnet espera — melhor atrasar anunciando do que lançar explorável.

## 4. Riscos principais

1. **Sybil** — risco nº 1; mitigação é atestação de device + tetos + EMA/clamp; válvula: baixar β para 0,35 se necessário.
2. **Validadores** — mainnet precisa de operadores reais e independentes; começar pequeno e público, crescer com a comunidade (custo de infra sai do faturamento, não do bolso).
3. **ML-DSA-65** — biblioteca madura e vetores oficiais; proibido cripto própria; chaves maiores = transações maiores (medir impacto no paymaster).
4. **Dependência IBC/Noble** — USDT entra por IBC; plano B é par só em ZER0 até o canal estar provado em testnet.
5. **Tesouraria** — os 30% exigem custódia multisig e política pública antes da mainnet; nenhuma chave única.
6. **Prazo** — 5 semanas até a testnet é ambicioso para uma equipe de um humano + IA; o cronograma acima assume foco e escopo mínimo, e a regra dos 14 dias protege a credibilidade.
7. **Jurídico** — Muse prepara (pesquisa, riscos, minutas); validação de ofertas/captação é com advogado de verdade, como já combinado.

## 5. Decisões que esta entrega pede ao Jonny

1. Aprovar a stack Cosmos SDK + CometBFT (encerrando Cosmos × Move).
2. Aprovar os parâmetros iniciais da emissão proporcional (documento de emissão, seção 7) como base da Parte 1 — ajustáveis depois dentro das faixas.
3. Confirmar o teto de peso Vault+referral na emissão em 1,25× (Vault Power grande vale para taxas/prioridade, não para capturar emissão).
4. Autorizar a próxima etapa: implementação de referência da Parte 1 com testes.
