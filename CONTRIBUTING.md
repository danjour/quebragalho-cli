# Contribuindo com o QG

Obrigado por querer ajudar o Quebra-Galho (QG), um agente de programação para o terminal. Há várias formas de contribuir: relatar bugs, pedir features, responder dúvidas, melhorar a documentação e enviar pull requests.

Ao participar, siga o [Código de Conduta](CODE_OF_CONDUCT.md).

## Onde falar

- **Dúvida ou ajuda de configuração:** abra uma issue no [formulário de pergunta](https://github.com/quebragalho-dev/quebragalho-cli/issues/new?template=question.yml). Se você não souber se é bug ou configuração, abra a pergunta mesmo.
- **Bug:** use o [formulário de bug](https://github.com/quebragalho-dev/quebragalho-cli/issues/new?template=bug_report.yml), com passos para reproduzir e o erro exato.
- **Ideia ou feature:** use o [formulário de feature request](https://github.com/quebragalho-dev/quebragalho-cli/issues/new?template=feature_request.yml), explicando o problema antes da solução.
- **Falha de segurança:** siga [SECURITY.md](SECURITY.md). Nunca abra issue pública.

Antes de abrir uma issue nova, procure uma issue existente. Logs, versões, capturas e casos mínimos ajudam muito.

## Pull requests

Pull requests são bem-vindos.

Abra uma issue antes quando a mudança for grande: feature nova, mudança de comportamento, dependência nova ou refactor amplo. Para correções pequenas e bem delimitadas, pode abrir o PR direto.

Um bom PR:

- trata de um assunto só;
- explica o que mudou e por quê;
- tem escopo fechado, sem correções ou refactors paralelos;
- inclui testes junto com a mudança, ou notas de verificação quando teste não fizer sentido;
- traz print ou vídeo quando mudar algo visual na TUI;
- usa `Fixes #N` quando resolver uma issue.

Contribuições feitas com ajuda de IA são bem-vindas e passam pela mesma régua. Verifique cada mudança antes de enviar. Não abra um despejo de achados automáticos nem uma sequência de PRs gerados sem revisão humana.

Para manter a fila saudável, evite abrir muitos itens de uma vez. Se você já tem algumas issues ou PRs esperando revisão, deixe esses itens andarem antes de abrir mais.

## Como validar localmente

Use a versão do Go declarada em `go.mod`; não fixe outra versão em scripts nem na documentação. Rode os comandos da raiz do repositório.

Antes de abrir um PR, rode:

```bash
make lint
make test
make lint-static
make vulncheck
make diff-check
go run ./cmd/qg-release build
go run ./cmd/qg-release smoke
```

`make lint` confere formatação e roda `go vet`. `make test` roda a suíte completa com `-race`. `make lint-static` roda o golangci-lint com os linters fixados em `.golangci.yml`.

Para conferir a higiene do diff de um PR contra a base, use:

```bash
make diff-check BASE=origin/main
```

A CI também roda testes no Linux, macOS e Windows, compila os seis destinos de release e executa `make vulncheck-windows`.

Se um comando não puder rodar na sua máquina, relate a falha exata no PR em vez de marcar a validação como feita.

## Checklist de revisão

Para quem revisa um PR, humano ou agente. Os comandos aparecem no template de PR.

### Convenções de implementação

- Use a versão do Go em `go.mod`; compile e empacote com `make` e `go run ./cmd/qg-release ...`.
- Mantenha testes ao lado do código (`foo_test.go` ao lado de `foo.go`). Toda mudança de comportamento precisa de um teste de regressão; rode código concorrente com `-race`.
- Prefira uma função multiplataforma com pequenas checagens de `GOOS` a funções auxiliares duplicadas que divergem.
- Preserve a working tree do usuário. Não sobrescreva, apague, adicione ao stage nem faça commit de arquivos fora do escopo.

### Bloqueadores comuns

Corrija antes de pedir revisão:

- **Base atualizada:** faça rebase sobre a base atual do PR. Um head desatualizado que desfaz commits da main é bloqueador.
- **Passar nas plataformas:** o código e os testes precisam passar no Linux, macOS e Windows. Compare caminhos depois de canonicalizar; nunca compare a forma bruta do caminho retornado por `t.TempDir()`.
- **Alvos com suporte:** só contam os alvos das [plataformas suportadas](#plataformas-suportadas). `plan9` pode aparecer em teste como exemplo de sistema sem suporte, mas não é critério de revisão.
- **Segurança:** mantenha segredos fora de argv, dumps de ambiente e logs. Mascare segredos nas saídas de sucesso e erro. Falhe fechado em checagens de dono, lease e permissão. Aplique contenção de caminhos no momento de abrir ou usar, com APIs rooted ou relativas a handle; resolver symlinks antes de abrir cria uma race entre a checagem e o uso. Em setup com vários passos, desfaça só o que a própria execução criou e nunca relate sucesso se cleanup ou unlock falhou.
- **Normalize antes de comparar:** primeiro remova bytes, decodifique ou coloque o valor em forma canônica; só depois compare ou aplique padrões. Se a transformação remove bytes, teste também um segredo ou caminho dividido por esses bytes.
- **Estado compartilhado atômico:** escreva um arquivo temporário completo e substitua o destino atomicamente. Criação exclusiva ou write lock não bastam para leitores concorrentes. Serialize a sequência completa de read-modify-write.
- **Teste corresponde à afirmação:** mudança de comportamento ou de fronteira de segurança precisa de teste de regressão, inclusive do caminho de falha. Lógica sensível a caminho precisa de um caso fora do Linux ou de um fake hermético que exercite a mesma normalização.
- **Escopo honesto:** descrição do PR, ajuda e comentários precisam corresponder ao que foi entregue. Não misture correções independentes nem amplie allowlists de segurança só pelo nome.
- **Prova de que o teste falha:** um teste de regressão precisa falhar no código sem a correção, pelo motivo que afirma cobrir. Rode com e sem a correção e chame diretamente a camada alvo quando uma entrada pública puder rejeitar antes.
- **Testes herméticos:** não leiam nem escrevam na configuração, cache ou estado reais da máquina. Redirecione todas as raízes usadas pelo código testado: XDG, `HOME` e, no Windows, `%AppData%` e `%LocalAppData%`; ou receba o diretório por parâmetro.
- **Códigos de erro variam:** o mesmo erro pode chegar com códigos diferentes conforme plataforma e combinação de flags. Confirme o código em cada alvo em vez de deduzir da man page.

## Consistência do projeto

Pull requests devem seguir a direção técnica atual do projeto. Mudanças que introduzem outra linguagem de implementação, afastam o código da linguagem central ou adicionam um runtime novo precisam ser alinhadas com os mantenedores antes da implementação.

O mesmo vale para dependências. Trocar, remover ou reestruturar dependências sem discussão prévia tende a ser rejeitado. "Eu prefiro assim" não basta: a mudança precisa trazer um benefício claro, como corrigir um bug, resolver uma questão de segurança, melhorar compatibilidade ou viabilizar uma feature alinhada.

## Plataformas suportadas

O QG publica seis artefatos nativos pré-compilados em `.github/workflows/release-artifacts.yml`:

- `linux-x64` (`linux/amd64`)
- `linux-arm64` (`linux/arm64`)
- `macos-arm64` (`darwin/arm64`)
- `macos-x64` (`darwin/amd64`)
- `windows-x64` (`windows/amd64`)
- `windows-arm64` (`windows/arm64`)

O instalador shell e o wrapper npm escolhem artefatos dessa lista. O instalador PowerShell aceita os artefatos `windows-x64` e `windows-arm64` e detecta ARM64 mesmo quando o PowerShell roda emulado, por meio de `PROCESSOR_ARCHITEW6432`.

Android/Termux também é atendido pelo wrapper npm, embora não exista artefato próprio: Android usa o artefato Linux correspondente.

Outros valores de `GOOS`/`GOARCH`, inclusive Plan 9, não têm suporte. Eles não são critério de revisão. Não bloqueie um PR por falhar ao compilar para um alvo sem suporte. Testes podem usar `plan9` como exemplo de sistema sem suporte.
