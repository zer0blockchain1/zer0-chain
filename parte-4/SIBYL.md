# ZER0 — Simulação de ataque Sybil (Parte 4)

**Relatório honesto, números reproduzíveis com `go run ./cmd/sybil` e
conferidos em teste (`TestSybilNumbers`). Nada aqui é promessa de
ganho, preço ou retorno — é o custo de atacar a emissão.**

## Modelo

Emissão proporcional da Parte 1, pool cheio, β=0,5: orçamento diário
`B = min(600.000, 150.000 × √(N/10.000))` ZER0, recompensa por
fragmento `r = min(0,0015, B/F)`, pagamento pro-rata. Minerador
honesto e device atacante produzem o celular de referência:
57.600 fragmentos/dia (2 frag/s × 8h), peso 1,0×.

## Quantos devices falsos capturam quanto

| Honestos | Captura | Devices atacantes | Orçamento/dia | Capturado/dia | Por device/dia |
|---:|---:|---:|---:|---:|---:|
| 100 | 10% | 11 | 15.811 | 960 | 86,40 |
| 100 | 25% | 33 | 17.321 | 2.880 | 86,40 |
| 100 | 50% | 100 | 21.213 | 8.640 | 86,40 |
| 1.000 | 10% | 111 | 50.000 | 5.000 | 45,00 |
| 1.000 | 25% | 333 | 54.772 | 13.693 | 41,08 |
| 1.000 | 50% | 1.000 | 67.082 | 33.541 | 33,54 |
| 10.000 | 10% | 1.111 | 158.114 | 15.811 | 14,23 |
| 10.000 | 25% | 3.333 | 173.205 | 43.301 | 12,99 |
| 10.000 | 50% | 10.000 | 212.132 | 106.066 | 10,61 |

Referência: 1.000 devices falsos contra 10.000 honestos capturam
~9,1% da emissão do dia (~14.302 ZER0/dia), e cada honesto cai de
15,00 para ~14,30 ZER0/dia. Atacante desktop no teto de
100.000 frag/dia precisa de menos máquinas: 50% contra 10.000
honestos = 5.760 PCs no teto.

## Com vs sem atestação — a diferença é o custo por identidade

- **Sem atestação**, "devices" na tabela são emuladores: custo
  marginal ~zero, escala ilimitada. A emissão proporcional seria
  capturável por quem rodar mais instâncias. É o risco nº 1 do
  plano, e é real.
- **Com atestação** (Play Integrity/App Attest + chave de device em
  hardware, 1 device = 1 miner, 1 wallet = 1 miner ativo, lote
  assinado respondendo a desafio único), cada linha da tabela vira
  **aparelhos reais**: 10% contra 10.000 honestos = 1.111 celulares
  reais atestados e carregando; 50% = 10.000 aparelhos. A título
  ilustrativo (hipótese, não cotação): a US$ 30–60 por aparelho
  barato, 50% contra 10.000 honestos é US$ 300–600 mil de hardware,
  mais energia, espaço e operação — para capturar uma fatia que
  rende ~10,61 ZER0/dia por aparelho e encolhe conforme a rede
  honesta cresce. Atestação não torna o ataque impossível; torna o
  ataque **caro na mesma ordem de grandeza de participar honestamente**.

## Limites honestos — o que atestação NÃO resolve

1. **Device farms reais**: aparelhos físicos baratos, reais e
   atestáveis, operados em massa. Atestação prova "é um aparelho
   real", não "é uma pessoa". A defesa aqui é econômica (custo por
   identidade + tetos), não absoluta.
2. **Rede pequena é frágil**: com 100 honestos, 100 devices = 50%.
   Pior: na região do `r_max`, cada device falso rende os mesmos
   86,40/dia sem diluir o honesto — o ataque infla o total pago.
   Mitigação: mainnet só com base honesta mínima e tetos iniciais
   de valor (plano, Parte 10), testnet sem recompensa real antes.
3. **Desktop não tem loja atestando**: sem Play Integrity/App
   Attest equivalentes; TPM/atestação de plataforma são parciais.
   Desktop fica limitado pelo teto de 100.000/dia e pela taxa de
   5 frag/s, mas é o flanco mais fraco — decisão pendente de peso
   ou teto menor para desktop sem atestação forte.
4. **"Carregando" não é atestado por hardware**: Play Integrity e
   App Attest não atestam estado de carga. O flag é declarado pelo
   app e assinado pela chave do device; a integridade do app eleva
   o custo de mentir, mas não é prova de hardware. A regra protege
   bateria/UX; quem limita Sybil é atestação + tetos, não o cabo.
5. **Atestação depende de Google/Apple**: mudança de política,
   quota ou verdict pode apertar o cerco (ou afrouxar). É
   dependência real de plataforma, assumida de olhos abertos.

## Mitigações já no desenho (e a válvula)

- **Teto por device**: 100.000 fragmentos efetivos/dia — nenhuma
  identidade, por mais forte a máquina, passa disso.
- **Peso ≤ 1,25×** (Vault+referral somados) e só redistribuindo:
  multiplicador não cria emissão nem captura além da fatia.
- **EMA de 14 dias + clamp semanal de ±7,5%**: uma enxurrada Sybil
  não infla o orçamento no dia; o atacante primeiro dilui dentro de
  um orçamento quase fixo, e o crescimento vem devagar e visível.
- **β como válvula**: dobrar N cresce o orçamento 1,414× com
  β=0,5, mas só 1,275× com β=0,35 — baixar β reduz o prêmio de
  inflar N, ao custo de emissão menor para rede honesta grande.
- **Cooldowns de rotação** (24h troca de device/wallet) e desafio
  único por lote: identidade não gira de graça nem lote se repete.

**Conclusão da Parte 4**: sem atestação, a mineração por celular é
inviável economicamente; com atestação estrita (sem verdict válido,
emulador, nonce errado/expirado/reutilizado ou chave não atestada =
fragmento não conta), o ataque Sybil vira compra de hardware em
escala — possível, visível e caro. O go/no-go da mainnet continua
exigindo essa mitigação demonstrada em testnet (plano, Parte 10).
