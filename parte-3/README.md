# ZER0 Chain — Parte 3: contas híbridas quantum resistant

Toda transação exige **duas assinaturas válidas**:

- **ECDSA P-256** (stdlib do Go, `crypto/ecdsa`). P-256 em vez de
  secp256k1 porque está na biblioteca padrão, auditada e em tempo
  constante; secp256k1 exigiria pacote de terceiro sem ganho de
  segurança aqui, já que a metade pós-quântica é o ML-DSA-65.
- **ML-DSA-65 (FIPS 204)** via **Cloudflare CIRCL v1.5.0**
  (`sign/mldsa/mldsa65`), biblioteca mantida com vetores ACVP do
  NIST. Nenhuma criptografia própria.

Se qualquer assinatura faltar ou falhar, a transação é recusada
antes de qualquer saldo mudar. Um atacante quântico que quebre o
ECDSA ainda enfrenta o ML-DSA-65, e vice-versa.

## O que tem

- **Endereço híbrido** `z0h…` derivado das **duas** chaves públicas
  (sha256 com separador de domínio): nenhuma chave pode ser trocada
  depois.
- **Assinatura/verificação** com codificação canônica da transação
  (campos com tamanho prefixado, separadores de contexto
  `zer0-tx-v1` / `zer0-migrate-v1`).
- **Migração** de conta legada só-ECDSA (`z0e…`) para híbrida,
  reusando a mesma chave ECDSA (o usuário mantém o segredo que já
  guarda e adiciona o segredo ML-DSA). A migração é assinada pela
  chave antiga **e** pela nova; depois dela o endereço legado morre.
- **Integração com a devnet da Parte 2**: transferência híbrida
  aceita, adulterada recusada sem tocar saldos, replay recusado por
  nonce, supply conferido.

Tamanhos reais (FIPS 204): chave pública ML-DSA-65 = 1.952 bytes,
assinatura = 3.309 bytes; ECDSA ≈ 71 bytes. Transações ficam
maiores — impacto no paymaster a medir na integração Cosmos.

## Rodar

Pré-requisito: Go 1.21+ (baixa o CIRCL na primeira vez).

```sh
cd parte-3
go test -tags devnet ./...        # valida, adulterada, só-uma-assinatura, replay, migração
go run -tags devnet ./cmd/demo    # alice -> bob com as duas assinaturas
```

Conferido em 16/12/2026: `go vet` limpo, testes verdes, demo
transferindo 3 ZER0 com supply íntegro.

## Limites honestos desta parte

- Devnet de referência em memória (Parte 2): sem consenso, rede ou
  persistência; o tipo de conta Cosmos SDK entra na integração,
  reusando este comportamento.
- Chaves privadas vivem só em memória neste código de referência;
  custódia/backup na wallet (ZEROBANX) é parte própria, com
  revisão de segurança. Nunca logar nem serializar `KeyPair`.
- `FundForTest` é torneira de teste que debita da tesouraria;
  política de alocação genesis é decisão posterior.
- ML-DSA-65 protege contra quebra quântica do ECDSA, mas segurança
  total depende das outras camadas (auditoria aberta, anti-Sybil
  da Parte 4). Nada aqui é mainnet nem promessa de ganho.
