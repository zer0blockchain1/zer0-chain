# ZER0 — esqueleto Cosmos (Parte 9, passos 1–3)

**Decisão de Jonny (24/12/2026):** Cosmos SDK **v0.55.2** + CometBFT
**v0.40.1**, conta híbrida dupla ECDSA+ML-DSA-65, testnet **sem IBC**
(consenso ML-DSA-65 desde o genesis). Ver `../MEMORANDO-COSMOS-DECISAO.md`
(no repo: `parte-9/` ao lado) e `PLANO-TESTNET.md`.

## O que está provado (24/12/2026)

- App `zer0d` (adaptado do simapp v0.55.2, Apache-2.0) compila e roda:
  bech32 `zer0`, denom `uzer0` (1 ZER0 = 1.000.000 uzer0), chain-id
  `zer0-testnet-1`, sem IBC/EVM/wasm.
- Genesis 70/30: supply fixo **1.000.000.000 ZER0**
  (1.000.000.000.000.000 uzer0) = pool Faucet/Validação 700M +
  Tesouraria/Paymaster 299M + validador 1M (carvado dos 30%, bond 500k).
  `x/mint` presente por compatibilidade, **inflação zero** — emissão
  virá do pool via `x/emission`, nunca de mint.
- Validador com chave de consenso **ML-DSA-65**
  (`cometbft/PubKeyMlDsa65`), `pub_key_types=["ml_dsa_65"]` no genesis.
- Smoke test verde: nó sobe, produz blocos (altura 3), supply/saldos
  conferem por query, **reinicia e persiste** (altura 3 → 5, supply igual).
- `go vet ./...` + `go test ./...` verdes (split 70/30, genesis padrão).

## Conta híbrida dupla + paymaster (passos 2–3, 24/12/2026)

- **Conta híbrida** (`app/hybrid/`): multisig **2-de-2** de secp256k1
  (ECDSA) + **ML-DSA-65 nativo** do SDK v0.55.2. Tx só passa com as
  **duas assinaturas** sobre os mesmos sign bytes.
- **Decorator próprio** roda antes da cadeia ante do SDK (antes de
  qualquer taxa): multisig que não seja exatamente a composição
  híbrida é recusada (sem downgrade 1-de-2, sem troca de tipo de
  chave) e assinatura híbrida sem as duas sub-assinaturas é recusada.
  A verificação criptográfica das duas é do `SigVerificationDecorator`
  do SDK (threshold 2-de-2).
- **Gas precificado:** verificação dupla custa
  `SigVerifyCostSecp256k1 + SigVerifyCostMlDsa65` dos params de
  `x/auth` (default **1000 + 750 = 1750**).
- **Transferência + paymaster provados** em teste de integração
  (`app/hybrid_integration_test.go`): conta híbrida envia tudo que tem
  e a **tesouraria paga a taxa** via feegrant (allowance com teto).
  Recusas provadas: só ECDSA, ML-DSA adulterada, ECDSA adulterada,
  multisig 1-de-2. Tx passa por encode/decode (formato de rede) antes
  do ante-handler.

## Como rodar

Requer Go ≥ 1.26.11.

```bash
go build -o build/zer0d ./cmd/zer0d
./scripts/smoke.sh        # devnet local descartável em build/devnet-home
```

> ⚠️ Os `replace` no `go.mod` (keyring fork + goleveldb) são obrigatórios:
> são os replaces do próprio Cosmos SDK e **não são herdados** por apps.
> Sem o do goleveldb, o nó produz blocos mas o estado não persiste
> (query/restart: "version does not exist") — achado do smoke de 24/12.

## Limites honestos (ainda NÃO é)

- Conta híbrida **ainda não é obrigatória** para todas as contas:
  contas de chave única (operador do validador, pool/tesouraria do
  genesis) seguem aceitas na devnet. Tornar híbrida obrigatória exige
  suporte de keyring/CLI para assinar com as duas chaves (não existe
  ainda) e migração coordenada. Pool/tesouraria são contas comuns,
  ainda não module accounts dos módulos `x/*`; o paymaster provado é
  feegrant da tesouraria, não um módulo `x/paymaster` próprio.
- Módulos `x/ghost`, `x/emission`, `x/vault`, `x/antidump`, `x/dex`,
  `x/factory`: próximos passos do plano 24–30/12 em diante
  (`x/ghost` + `x/emission` até o go/no-go parcial de 06/01/2027).
- Devnet de 1 validador, sem valor, sem faucet/explorer públicos.
  Testnet alvo 20/01/2027 com go/no-go público — alvo, não garantia.
