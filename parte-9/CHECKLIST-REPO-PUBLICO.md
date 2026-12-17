# Checklist — publicar o código da chain em repo público

**Recomendação registrada no STATUS.md:** repo separado
`zer0blockchain1/zer0-chain` (o repo atual é o do site). Publicar é a
camada 1 da Open Audit: a seção do site já promete código 100% aberto.
**Nada aqui foi executado** — aguarda decisão do Jonny.

## Antes de publicar (bloqueantes)

- [ ] Corrigir C1 (recibo de compra forjável) + testes de adulteração
- [ ] Neutralizar A1 (torneiras de teste fora do caminho público) e
      A2 (verificador de prova padrão recusando tudo)
- [ ] Varredura de segredos no pacote final (chaves, senhas, códigos,
      endereço de tesouraria) — repetir na versão que for subir
- [ ] Decidir licença (recomendação: Apache-2.0, padrão do ecossistema
      Cosmos, com proteção de patente; alternativa MIT, mais simples)
- [ ] Confirmar que nenhum arquivo pessoal/de operação entra (mapa de
      acessos, notas internas, pacotes zip antigos)

## Estrutura do repo

- [ ] `README.md` a partir do STATUS.md (o que existe, limites honestos,
      como rodar os testes, estado pré-lançamento)
- [ ] `PLANO.md`, `parte-1/` … `parte-8/`, `parte-9/` com plano de testnet
      e relatório da rodada de auditoria nº 1
- [ ] `SECURITY.md`: como reportar bug, embargo de até 90 dias, faixas do
      bug bounty, o que está fora de escopo
- [ ] `CONTRIBUTING.md`: sem teste não entra, estilo Go, como propor mudança
- [ ] `LICENSE` conforme decisão acima
- [ ] `.gitignore` (binários, caches Go, arquivos locais)
- [ ] `go.work` ou instruções claras para rodar os 8 módulos

## Automação e prova pública

- [ ] CI no GitHub Actions (custo zero): `go vet` + `go test ./...` nos
      8 módulos a cada push/PR, selo de status no README
- [ ] Checagem no CI: float fora de simulação, nenhum `panic` novo em
      caminho de entrada externa
- [ ] Issues abertas para cada achado médio/baixo da rodada nº 1, linkando
      o relatório — auditoria vira fila pública, não gaveta
- [ ] Templates de issue/PR e de relato de segurança (sem pedir seed nunca)

## Depois de publicar

- [ ] Link do repo na seção Open Audit do site e na página /links
- [ ] Anúncio nas 3 redes como peça do dia (aprovação do Jonny), links
      marcados por origem, sem promessa de retorno
- [ ] Rodada multi-IA nº 2 já sobre o código público, relatório no repo
- [ ] Desafios nomeados de quebra por módulo preparados para a testnet
