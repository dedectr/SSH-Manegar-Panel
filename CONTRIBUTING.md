# Guia de Contribuição

Agradecemos o interesse em contribuir com o PanelSSH. Este documento descreve o processo para relatar problemas, propor melhorias e submeter alterações ao projeto.

## Índice

1. [Código de conduta](#código-de-conduta)
2. [Relato de problemas](#relato-de-problemas)
3. [Relato de vulnerabilidades de segurança](#relato-de-vulnerabilidades-de-segurança)
4. [Ambiente de desenvolvimento](#ambiente-de-desenvolvimento)
5. [Fluxo de contribuição](#fluxo-de-contribuição)
6. [Padrões de código](#padrões-de-código)
7. [Mensagens de commit](#mensagens-de-commit)
8. [Solicitação de integração (pull request)](#solicitação-de-integração-pull-request)
9. [Licença das contribuições](#licença-das-contribuições)

## Código de conduta

Espera-se que todos os participantes mantenham um ambiente respeitoso, cordial e profissional. Comentários ofensivos, discriminatórios ou assédio de qualquer natureza não serão tolerados.

## Relato de problemas

Antes de abrir uma nova issue, verifique se já não existe uma issue equivalente. Ao relatar um problema, inclua:

- Descrição clara do comportamento observado e do comportamento esperado.
- Passos para reproduzir o problema.
- Versão do Go utilizada (`go version`) e sistema operacional.
- Trechos relevantes de log ou de resposta da API, sem incluir senhas ou dados sensíveis.

## Relato de vulnerabilidades de segurança

Não abra issues públicas para vulnerabilidades de segurança. Comunique o problema de forma privada ao responsável pelo projeto, descrevendo a falha, o impacto potencial e os passos para reproduzi-la. As informações serão tratadas com confidencialidade até que uma correção esteja disponível.

## Ambiente de desenvolvimento

1. Instale o Go na versão indicada no arquivo `go.mod`.
2. Clone o repositório e instale as dependências:

   ```bash
   git clone <url-do-repositório> PanelSSH
   cd PanelSSH
   go mod download
   ```

3. Verifique que o projeto compila e que os testes passam:

   ```bash
   go build ./...
   go vet ./...
   go test ./...
   ```

Ao testar localmente, use um dispositivo de teste ou um ambiente isolado. Nunca utilize credenciais de produção em testes.

## Fluxo de contribuição

1. Crie uma bifurcação (*fork*) do repositório.
2. Crie uma branch a partir da branch principal, com um nome descritivo:

   ```bash
   git checkout -b feature/descricao-curta
   ```

   Prefixos sugeridos: `feature/`, `fix/`, `docs/`, `refactor/`, `test/`.

3. Faça as alterações, mantendo cada commit focado em uma única mudança lógica.
4. Execute as verificações descritas na seção [Ambiente de desenvolvimento](#ambiente-de-desenvolvimento).
5. Envie a branch para o seu *fork* e abra uma solicitação de integração.

## Padrões de código

- Formate todo o código Go com `gofmt` antes de submeter.
- Siga as convenções idiomáticas da linguagem Go (*Effective Go*).
- Nomes de pacotes, funções e variáveis devem ser claros e concisos. Comentários e mensagens voltadas ao usuário seguem o idioma já adotado no projeto (português).
- Não inclua segredos, senhas, chaves privadas ou arquivos `.env` reais em commits. O arquivo `.gitignore` já exclui esses arquivos; mantenha essa proteção.
- Trate todos os erros retornados por chamadas de função. Não ignore erros silenciosamente.
- Evite registrar credenciais em logs.

## Mensagens de commit

Recomenda-se o uso de mensagens curtas, no modo imperativo, descrevendo o que a alteração faz. Exemplo:

```
Adiciona validação de porta SSH na requisição

Rejeita valores fora do intervalo 1-65535 antes de tentar a conexão.
```

## Solicitação de integração (pull request)

Ao abrir uma solicitação de integração:

- Use um título claro e objetivo.
- Descreva a motivação, a abordagem adotada e os impactos da mudança.
- Relacione a issue correspondente, quando houver.
- Indique como a mudança foi testada.
- Mantenha a solicitação restrita a um único assunto.

Uma solicitação somente será aceita após revisão e aprovação pelo responsável pelo projeto. Ajustes solicitados durante a revisão devem ser realizados na mesma branch.

## Licença das contribuições

Ao submeter uma contribuição, você concorda que ela será distribuída sob a mesma licença MIT do projeto, conforme o arquivo [LICENSE](LICENSE).
