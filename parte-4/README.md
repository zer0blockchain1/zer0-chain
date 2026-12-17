# ZER0 Chain — Parte 4: Ghost Mining + anti-Sybil

Fragmentos só contam se vierem de **device real atestado**, assinados
pela chave do device, respondendo a um **desafio único** do servidor.
Emulador, atestação expirada, nonce errado/reutilizado, chave não
atestada ou celular fora da tomada: **fragmento não conta, lote
recusado inteiro**. O fechamento diário (devnet da Parte 2 + emissão
da Parte 1) paga só o que passou por todas as porteiras.

## O que tem

- **Registro de minerador** (`ghost.Engine`): 1 device = 1 miner,
  1 wallet = 1 miner ativo; segundo device ativo recusado; troca de
  device só com revogação + cooldown de 24h; device mudando de
  wallet idem (anti-rotação Sybil).
- **Chave de device** ECDSA P-256 (stdlib): assina cada lote sobre
  payload canônico (wallet, device, epoch, janela, quantidade,
  carregando, nonce do lote, nonce do desafio) com separador de
  domínio `zer0-ghost-batch-v1`. Assinatura adulterada ou de outro
  device é recusada.
- **Desafio-resposta**: servidor emite nonce único com expiração
  (10 min); atestação e assinatura se ligam a ele; nonce é queimado
  ao ser apresentado — replay de lote e de nonce recusados, janela
  sobreposta recusada pelo núcleo.
- **Atestação como interface** (`AttestationVerifier` + `Verdict`
  estruturado: plataforma, integridade de app/device, emulador,
  chave atestada, nonce, emissão/expiração, estado de carga) com
  política estrita em `ValidateVerdict` (validade máxima de 1h).
- **Regras Ghost**: mobile ~2 frag/s **só carregando** (declarado e
  atestado; sem carregar recusa), desktop ~5 frag/s, teto de
  100.000 fragmentos efetivos/dia/device, taxa impossível recusada
  (núcleo da Parte 1, tolerância de 10%).
- **Simulação Sybil executável** (`cmd/sybil`) + relatório honesto
  em [SIBYL.md](SIBYL.md): devices necessários para capturar
  10/25/50% da emissão com redes honestas de 100/1.000/10.000,
  com/sem atestação, limites e mitigações.

## Rodar

Pré-requisito: Go 1.21+. Sem dependências externas (só Partes 1–2
via `replace`, como a Parte 2 fez com a Parte 1).

```sh
cd parte-4
go vet ./...
go test ./...        # 12 testes: válido paga, sem carga/emulador/replay/
                     # assinatura/teto/cooldown/expiração recusam, Sybil conferido
go run ./cmd/demo    # minerador legítimo vs emulador Sybil recusado
go run ./cmd/sybil   # tabela Sybil publicada
```

Saída da demo (conferida em 16/12/2026):

```
== ZER0 Ghost Mining (Parte 4, devnet) ==
alice: device atestado registrado (1 wallet = 1 miner ativo)
alice: lote de 57.600 fragmentos (8h a 2 frag/s, carregando) aceito
alice: replay recusado -> nonce_lote ja usado neste epoch
mallory: emulador recusado no registro -> emulador nao conta: device real atestado exigido
bob: sem carregar, lote recusado -> mobile so minera carregando

fechamento epoch 0: orcamento 1500.000000 ZER0 | pago 86.400000 | pool restante 699999913.600000 | supply ok=true
  alice: 57600 fragmentos efetivos -> 86.400000 ZER0
```

## O que é real vs interface para produção

**Real e testado aqui**: registro/cooldowns, desafio único,
assinatura de lote, política estrita de verdict, regras de taxa/
carga/teto, integração com o fechamento diário pagando só
fragmentos atestados, simulação Sybil.

**Interface, NÃO integração real**: Play Integrity (Android) e App
Attest (iOS) de verdade exigem app publicado nas lojas, contas de
desenvolvedor e verificação server-side contra Google/Apple. Isso
não existe ainda, então o pacote traz `DevnetVerifier`, um
verificador de referência para devnet/testes **claramente marcado
como não-produção**: ele devolve o verdict de um perfil configurado
no teste, sem verificar device nenhum. Produção implementa a mesma
interface com os verificadores reais; a política não muda. Fingir
integração real aqui seria exatamente o tipo de promessa que a
auditoria aberta proíbe.

**Fora desta parte** (próximas): cliente minerador PWA/WASM (plano,
Parte 4) e o módulo Cosmos `x/ghost` reusando este comportamento;
o que o fragmento "prova" além de presença atestada na janela
(trabalho/validação) é definição do cliente + Parte 5.

## Limites honestos

Resumo; detalhe em [SIBYL.md](SIBYL.md):

- Atestação prova aparelho real, não pessoa: **device farms reais**
  continuam possíveis — a defesa é custo por identidade + tetos
  (100.000/dia/device, peso ≤1,25×, EMA/clamp, β como válvula).
- **Desktop** não tem atestação de loja equivalente; é o flanco
  mais fraco (decisão pendente: teto/peso menor sem atestação forte).
- **"Carregando"** não é atestado por hardware nas plataformas: é
  declarado pelo app íntegro e assinado pela chave do device.
- Rede honesta pequena é frágil (100 devices = 50% contra 100
  honestos): testnet sem recompensa real e tetos iniciais de valor
  antes de qualquer mainnet, como manda o plano.

## Próximos passos para atestação real (custo zero até faturar)

1. **Agora, custo zero**: testnet com `DevnetVerifier` + regras
   completas; desenhar o app minerador já pedindo verdict por lote
   (nonce = hash(desafio ∥ KeyID)) para a troca ser só o verificador.
2. **Android**: conta Google Play Console (taxa única de
   desenvolvedor — conferir valor na época; não é zero, entra só
   com o primeiro faturamento, pela regra de custo zero), app em
   trilha de teste interno já permite Play Integrity; verificação
   do JWT no servidor com as chaves do Google; exigir
   `MEETS_DEVICE_INTEGRITY` (idealmente `MEETS_STRONG_INTEGRITY`)
   e `PLAY_RECOGNIZED`. Observar quota diária gratuita da API.
3. **iOS**: Apple Developer Program (assinatura anual — idem, só
   com faturamento), App Attest com chave no Secure Enclave,
   verificação do objeto de atestação contra a raiz da Apple e
   assertions por lote com contador monotônico.
4. **Desktop**: avaliar TPM 2.0/atestação de plataforma onde
   existir; sem equivalente forte, teto/peso reduzido por governança.
5. Publicar os verdicts exigidos e os critérios de recusa na página
   de segurança antes da testnet pública (auditoria aberta).

Nada aqui é mainnet nem promessa de ganho, preço ou retorno.
