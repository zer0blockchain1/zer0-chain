# ZER0 — Parte 1: núcleo determinístico (contas, fragmentos, emissão)

**Especificação executável pronta para virar código. Hipótese de parâmetros para aprovação do Jonny — nada aqui é promessa de ganho, preço ou retorno.**

Objetivo da Parte 1: definir, sem depender de consenso nem de rede, **quem pode minerar, o que conta como fragmento válido e quanto cada um recebe por epoch** — de forma determinística (mesmas entradas → mesmas saídas, em qualquer máquina), só com aritmética inteira, e com invariantes que os testes tentam quebrar.

---

## 1. Unidades e constantes

```
1 ZER0            = 1.000.000 uzer0            (menor unidade; tudo é inteiro em uzer0)
SUPPLY_TOTAL      = 1.000.000.000 ZER0  = 1.000.000.000.000.000 uzer0   (cabe em int64)
POOL_MINERACAO R0 =   700.000.000 ZER0  (70% — Faucet/Validação)
TESOURARIA        =   300.000.000 ZER0  (30% — inclui paymaster e reserva de bounty ≤ 5.000.000)
EPOCH             = 1 dia (fechamento e pagamento diários; parâmetros recalculados semanalmente)
```

Nenhum float em caminho de dinheiro. Raiz quadrada e EMA usam ponto fixo inteiro (escala 10^6) com arredondamento **para baixo** (a favor do pool).

## 2. Parâmetros de emissão (iniciais, ajustáveis por governança dentro das faixas)

| Parâmetro | Valor inicial | Faixa permitida |
|---|---|---|
| `beta` (expoente de N) | 0,5 | 0,3 – 0,6 |
| `E_ref` | 150.000 ZER0/dia | decisão de governança |
| `N_ref` | 10.000 mineradores equivalentes | fixo |
| `B_max` (teto diário) | 600.000 ZER0/dia | decisão de governança |
| `r_max` (teto/fragmento) | 0,0015 ZER0 = 1.500 uzer0 | decisão de governança |
| `teto_device_dia` | 100.000 fragmentos efetivos | fixo |
| `frag_referencia` | 57.600 (= 2 frag/s × 8h) | fixo |
| EMA de `N_eff` | 14 dias | fixo |
| clamp semanal de `B` | ±7,5% | fixo |
| peso máx. Vault+referral | 1,25× (12.500 bps) somados | teto rígido |

## 3. Contas

```
Conta {
  endereco:        bytes        // derivado das chaves públicas (Parte 3 define o formato)
  chave_ecdsa:     bytes
  chave_mldsa65:   bytes        // pode ser vazia só em conta legada pré-migração
  saldo_liquido:   uzer0 >= 0
  saldo_travado:   uzer0 >= 0   // Vault (Parte 6); na Parte 1 só o campo e a invariante
  nonce:           uint64       // anti-replay de transações
  miner_ativo:     DeviceId?    // no máximo UM device minerando por wallet
  peso_bps:        10.000..12.500  // 1,0× base + referral/Vault, teto 1,25×
}
Device {
  id:              bytes        // identidade atestada do aparelho
  wallet:          endereco     // um device pertence a uma wallet por vez
  tipo:            MOBILE | DESKTOP
  atestacao:       VALIDA | EXPIRADA | AUSENTE   // Play Integrity / App Attest (Parte 4)
}
```

Regras: 1 device = 1 miner; 1 wallet = 1 miner ativo; trocar de device exige desativar o anterior (cooldown de 24h para trocar de wallet, anti-rotação Sybil).

## 4. Fragmentos

O minerador não envia fragmento a fragmento; envia **lotes** por janela de tempo:

```
LoteFragmentos {
  device:      DeviceId
  wallet:      endereco
  epoch:       dia
  janela:      (inicio, fim)          // timestamps da janela minerada
  quantidade:  uint64                 // fragmentos reivindicados
  prova:       bytes                  // prova de trabalho/validação (formato: Parte 4)
  nonce_lote:  uint64                 // único por device+epoch (anti-replay)
}
```

Validação de um lote (todas precisam passar, senão o lote inteiro é recusado):
1. device existe, pertence à wallet, é o `miner_ativo` dela e tem atestação `VALIDA`;
2. `nonce_lote` nunca usado por esse device neste epoch;
3. janela dentro do epoch, sem sobrepor janela já aceita do mesmo device;
4. **sanidade de taxa:** `quantidade ≤ taxa_max(tipo) × duração(janela) × 1,10` — mobile 2 frag/s (só carregando, atestado), desktop 5 frag/s; tolerância de 10% para jitter de relógio;
5. prova válida segundo o verificador da Parte 4 (na Parte 1, interface `verificar_prova(lote) -> bool`, com implementação de teste determinística).

Fragmentos efetivos do minerador no epoch:
```
efetivos_i = min( Σ lotes aceitos_i , teto_device_dia )   // excedente é descartado, não acumula
```

## 5. Fechamento do epoch (emissão proporcional suave)

Entradas: `R` (pool restante), EMA de `N_eff`, `B_semana_anterior`, lista de `(wallet, efetivos_i, peso_bps_i)`.

```
1. N_eff_dia   = Σ efetivos_i / frag_referencia          (ponto fixo)
2. N_ema       = EMA14(N_eff_dia)                        // α = 2/(14+1)
3. B_bruto     = E_ref × (N_ema / N_ref)^beta × (R / R0)
4. B           = min(B_max, B_bruto)
5. B           = clamp(B, B_semana_anterior × 0,925, B_semana_anterior × 1,075)   // recálculo semanal
6. F           = Σ efetivos_i
7. Se F = 0: nada é emitido; epoch fecha vazio.
8. r           = min(r_max, B / F)                       // recompensa por fragmento efetivo
9. B_pago      = r × F                                   // ≤ B; o não pago NÃO é emitido, fica no pool
10. pagamento_i = B_pago × (efetivos_i × peso_bps_i) / Σ(efetivos × peso)   // pro-rata, piso inteiro
11. R          -= Σ pagamento_i                          // poeira de arredondamento fica no pool
12. saldo_liquido_i += pagamento_i
```

Leitura das garantias: multiplicadores **só redistribuem** dentro de `B_pago` (passo 10); pouca gente → `r` bate em `r_max` e o excedente volta ao pool (passos 8–9); gente demais → `B_max` protege o pool (passo 4); pool esvaziando → `B` cai na mesma proporção, cauda assintótica que nunca zera nem fura o supply (passo 3).

**Faixa estimada pública** (transparência ao vivo): durante o epoch, publica-se `r_estimado` calculado com o EMA vigente e o `F` acumulado até o momento, rotulado como estimativa — o valor final é o do fechamento.

## 6. Invariantes (os testes tentam quebrar cada uma)

- **I1 Supply:** `Σ saldos + R + tesouraria = SUPPLY_TOTAL`, sempre. Nenhuma operação cria uzer0 fora do fechamento do epoch.
- **I2 Orçamento:** `Σ pagamento_i ≤ B ≤ B_max` em todo epoch.
- **I3 Teto por fragmento:** `r ≤ r_max`; com pouca gente, `B_pago < B` e a diferença permanece em `R`.
- **I4 Pool monotônico:** `R` nunca aumenta e nunca fica negativo; emissão tende a zero sem chegar a zero enquanto `R > 0` e `F > 0`.
- **I5 Teto por device:** `efetivos_i ≤ 100.000` por epoch, qualquer que seja o reivindicado.
- **I6 Um miner por wallet/device:** lote de device que não é o `miner_ativo` da wallet é recusado; device em duas wallets é impossível por construção.
- **I7 Anti-replay:** mesmo `nonce_lote` ou janela sobreposta nunca conta duas vezes.
- **I8 Peso limitado:** `peso_bps_i ≤ 12.500`; mudar pesos não muda `Σ pagamento_i` (só redistribui).
- **I9 Determinismo:** mesma sequência de lotes e parâmetros → mesmos pagamentos, bit a bit (sem float, sem relógio local, sem ordem de mapa).
- **I10 Suavização:** variação semanal de `B` ≤ 7,5% mesmo se `N_eff` multiplicar por 100 num dia.

## 7. Vetores de teste (conferidos por cálculo)

Pool cheio (`R = R0`), parâmetros da seção 2, celulares de 8h (57.600 frag/dia):

| Mineradores | `B` do dia (ZER0) | Pago/dia | Por celular/dia | Observação |
|---:|---:|---:|---:|---|
| 100 | 15.000 | 8.640 | 86,40 | `r` bate em `r_max`; 6.360 não emitidos |
| 1.000 | 47.434 | 47.434 | 47,43 | |
| 10.000 | 150.000 | 150.000 | 15,00 | ponto de referência `E_ref` |
| 100.000 | 474.342 | 474.342 | 4,74 | |
| 1.000.000 | 600.000 | 600.000 | 0,60 | `B_max` ativo |

Vetores unitários (parâmetros reduzidos para isolar a regra):
- **Pro-rata com peso:** `B_pago = 15.000`; A com 57.600 efetivos peso 1,0×, B com 100.000 efetivos peso 1,25× → A recebe **4.731,65**, B recebe **10.268,35** (soma = 15.000; poeira de piso fica no pool).
- **EMA:** EMA anterior 10.000, `N_eff` do dia 20.000 → novo EMA = **11.333,33** (α = 2/15).
- **Teto de device:** desktop reivindicando 432.000 fragmentos (5/s × 24h) → efetivos = **100.000**.
- **Taxa impossível:** mobile reivindicando 10.000 fragmentos em 60s (166/s > 2×1,10) → lote recusado inteiro.
- **Epoch vazio:** `F = 0` → `B_pago = 0`, `R` inalterado.

## 8. Testes da implementação de referência (próxima etapa)

1. **Unitários:** cada vetor da seção 7 reproduzido exatamente em uzer0.
2. **Propriedade (property-based):** sequências aleatórias de lotes/pesos/parâmetros tentando violar I1–I10.
3. **Fuzzing:** lotes malformados (quantidade absurda, janela invertida, nonce repetido, device trocado) nunca pagam nem travam o fechamento.
4. **Simulação longa:** 10 anos de epochs acelerados nos cenários 100 / 10 mil / 1 milhão de mineradores conferem com a tabela do documento de emissão (50% do pool em ~8,9 anos a 10 mil constantes).
5. **Ataque Sybil simulado:** rede honesta de 10 mil + atacante com 1.000 devices equivalentes — publicar quanto captura (~17 mil ZER0/dia no desenho atual) como linha de base para a Parte 4 melhorar.

## 9. Fora do escopo da Parte 1 (de propósito)

Consenso/validadores (Parte 2), formato de assinatura (Parte 3), formato da prova de fragmento e atestação (Parte 4), Vault (Parte 6), DEX/Shield (Parte 7), fundo de cauda por taxas (entra com a DEX; a cauda assintótica já nasce aqui pelo fator `R/R0`).

## 10. Critério de pronto da Parte 1

Especificação aprovada pelo Jonny → implementação de referência em Go (mesma linguagem da chain) com os testes da seção 8 verdes e relatório público no repositório. Só então a Parte 2 começa.
