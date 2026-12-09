# PanelSSH

Painel web para execução de comandos remotos via SSH. O servidor em Go expõe uma API HTTPS e serve um frontend embutido no próprio binário, permitindo abrir um terminal remoto pelo navegador sem instalar nada no host de destino.

> [!WARNING]
> O projeto **não possui autenticação**. Qualquer cliente que alcance a porta `9071` pode executar comandos na máquina de destino usando as credenciais enviadas no corpo da requisição. Use apenas em rede confiável (`localhost` ou VPN) e leia a seção [Segurança](#segurança) antes de expor o serviço.

## Sumário

- [Visão geral](#visão-geral)
- [Funcionalidades](#funcionalidades)
- [Requisitos](#requisitos)
- [Instalação](#instalação)
- [Execução](#execução)
- [Certificado TLS local](#certificado-tls-local)
- [Comandos do Makefile](#comandos-do-makefile)
- [API](#api)
- [Estrutura do projeto](#estrutura-do-projeto)
- [Segurança](#segurança)
- [Limitações e roadmap](#limitações-e-roadmap)
- [Contribuição](#contribuição)
- [Licença](#licença)

## Visão geral

```
Navegador  ──HTTPS──▶  PanelSSH (Go/Gin)  ──SSH──▶  Host de destino
                        :9071                          :22 (ou outra porta)
```

O fluxo é simples:

1. O navegador envia usuário, senha, host, porta e comando para `POST /cmd`.
2. O servidor abre uma conexão SSH, valida a chave do host contra `~/.ssh/known_hosts`, executa o comando e devolve a saída combinada de `stdout` e `stderr`.
3. O frontend exibe o resultado no terminal da página.

Cada requisição abre e fecha a própria conexão SSH, ou seja, o servidor é stateless.

## Funcionalidades

- Terminal web com histórico de comandos (`↑` / `↓`) e atalho `Ctrl` + `Enter`.
- Frontend embutido no binário (`embed`): o executável funciona em qualquer diretório.
- HTTPS com certificado autoassinado gerado automaticamente no primeiro start.
- Nome e chave persistidos localmente no navegador (a senha **nunca** é armazenada).
- Instalação do certificado no trust store do sistema ou do Chrome/Chromium por linha de comando.
- Verificação de host key via `known_hosts` — hosts desconhecidos são recusados.
- Interface responsiva com suporte a `prefers-reduced-motion`.

## Requisitos

- Go 1.27.4 ou superior (conforme `go.mod`).
- Host de destino com SSH habilitado e autenticação por senha.
- Entrada do host em `~/.ssh/known_hosts` no servidor onde o PanelSSH roda.

## Instalação

### A partir do código-fonte

```bash
git clone git@github.com:dedectr/SSH-Manegar-Panel.git
cd SSH-Manegar-Panel
make build        # gera bin/panelssh
```

### Via `go install`

Com o repositório público, o binário pode ser instalado direto do GitHub:

```bash
go install github.com/dedectr/SSH-Manegar-Panel@latest
```

O `go install` nomeia o executável a partir do último elemento do caminho do módulo, então o binário se chama `SSH-Manegar-Panel` e fica em `$(go env GOPATH)/bin`. Confirme que esse diretório está no seu `PATH`.

Para instalar a versão local com o nome curto `panelssh`:

```bash
make install      # compila e grava em $(go env GOPATH)/bin/panelssh
```

> O frontend é embutido em tempo de compilação. Alterações em `frontend/` exigem um novo build.

## Execução

```bash
make run
# ou
go run .
```

O serviço sobe em `https://localhost:9071/`.

No primeiro start, o par `cert.pem`/`key.pem` é criado em `~/.config/panelssh` (ou no diretório indicado por `PANELSSH_HOME` / `-cert-dir`). Execuções seguintes reaproveitam esses arquivos; se apenas um dos dois existir, o par é regenerado. Certificados deixados na raiz do repositório por versões antigas são copiados automaticamente para o novo diretório e não são mais usados.

Flags disponíveis:

| Flag            | Descrição                                                                   |
|-----------------|-----------------------------------------------------------------------------|
| `-version`      | Mostra a versão embutida no binário e sai.                                  |
| `-cert-dir`     | Diretório dos certificados (padrão: `PANELSSH_HOME` ou `~/.config/panelssh`).|
| `-trust`        | Instala o certificado no trust store do sistema e sai (requer root).         |
| `-trust-chrome` | Instala o certificado no Chrome/Chromium do usuário e sai.                   |

```bash
./bin/panelssh -version
sudo ./bin/panelssh -trust
./bin/panelssh -trust-chrome
```

## Certificado TLS local

O servidor usa um certificado autoassinado para `localhost`, `127.0.0.1` e `::1`, guardado em `~/.config/panelssh/cert.pem`. Isso significa que o navegador e o `curl` vão recusá-lo até que ele seja marcado como confiável. Três caminhos:

**1. Confiar só naquela chamada**

```bash
curl --cacert ~/.config/panelssh/cert.pem https://localhost:9071/
```

**2. Confiar no sistema (recomendado para `curl` e apps nativos)**

```bash
sudo ./bin/panelssh -trust
```

O comando detecta a distribuição (Debian/Ubuntu, Arch, Fedora/RHEL), copia o certificado para o diretório de âncoras e roda a atualização do trust store.

**3. Confiar no Chrome/Chromium**

```bash
sudo apt install libnss3-tools   # fornece o certutil
./bin/panelssh -trust-chrome
```

No Firefox, ative `security.enterprise_roots.enabled` em `about:config` ou importe o `cert.pem` manualmente em *Configurações → Privacidade e segurança → Certificados*.

O certificado tem validade de 1 ano. Para forçar a regeneração, use `make certs` e reinicie o serviço.

## Comandos do Makefile

| Comando       | O que faz                                                        |
|---------------|------------------------------------------------------------------|
| `make`        | Lista todos os alvos disponíveis.                                |
| `make build`  | Compila `bin/panelssh` com versão injetada via `-ldflags`.       |
| `make run`    | Executa com `go run`, sem gerar binário.                         |
| `make install`| Compila e instala `panelssh` no `GOBIN`.                         |
| `make check`  | Roda `fmt`, `vet` e `test`.                                      |
| `make fmt`    | Formata o código com `gofmt`.                                    |
| `make vet`    | Análise estática com `go vet`.                                   |
| `make test`   | Executa a suíte de testes.                                       |
| `make tidy`   | Sincroniza `go.mod` e `go.sum`.                                  |
| `make certs`  | Remove o certificado de `~/.config/panelssh` (regenerado no próximo start).|
| `make trust`  | Lembra o comando para confiar no certificado local.              |
| `make clean`  | Remove `bin/`.                                                   |
| `make version`| Mostra a versão calculada a partir do Git.                       |

## API

### `POST /cmd`

Abre uma conexão SSH, executa o comando e encerra a conexão.

**Corpo da requisição** (`application/json`):

| Campo      | Tipo    | Obrigatório | Descrição                                    |
|------------|---------|-------------|----------------------------------------------|
| `user`     | string  | Sim         | Usuário da autenticação SSH.                 |
| `ip`       | string  | Sim         | IP ou hostname do destino.                   |
| `password` | string  | Sim         | Senha SSH.                                   |
| `porta`    | inteiro | Sim         | Porta SSH do destino.                        |
| `COMMAND`  | string  | Sim         | Comando executado no destino.                |

**Exemplo:**

```bash
curl --cacert ~/.config/panelssh/cert.pem -X POST https://localhost:9071/cmd \
  -H "Content-Type: application/json" \
  -d '{
        "user": "usuario",
        "ip": "192.168.0.10",
        "password": "senha",
        "porta": 22,
        "COMMAND": "uptime"
      }'
```

**Sucesso** — `200 OK`:

```json
{
  "message": "OK",
  "COMMAND": "saída combinada de stdout e stderr"
}
```

**Erros:**

| Status | `error`                                              | Causa                                              |
|--------|------------------------------------------------------|----------------------------------------------------|
| `400`  | `JSON inválido`                                      | Corpo ausente ou fora do formato esperado.         |
| `504`  | `Falha em Criar um server verifique as credencias`   | Falha de conexão, autenticação ou host key.        |
| `502`  | `Falha em Criar uma session`                         | Conexão aberta, mas sessão SSH não criada.         |
| `400`  | `Falha em executar o comando`                        | O comando falhou ou não pôde ser executado.        |

## Estrutura do projeto

```
SSH-Manegar-Panel/
├── main.go                     # Entrada: flags, embed do frontend, TLS e servidor
├── api/
│   ├── api.go                  # Rotas HTTP e validação do JSON
│   ├── models/
│   │   ├── SSH.go              # Payload do POST /cmd
│   │   └── Certfiles.go        # Caminhos do certificado e da chave
│   └── ssh/
│       └── controllerssh.go    # Conexão, sessão e execução via golang.org/x/crypto/ssh
├── tls/
│   ├── certifica.go            # Geração do certificado autoassinado
│   └── curlacess.go            # Client HTTP confiável, trust store do sistema e NSS
├── frontend/
│   ├── index.html              # Interface (embutida via //go:embed)
│   ├── css/style.css           # Tema grafite, sem dependências externas
│   └── js/app.js               # Validação, histórico e chamadas à API
├── Makefile
├── go.mod
└── go.sum
```

## Segurança

- **Sem autenticação no painel:** `POST /cmd` aceita qualquer cliente que alcance a porta. Restrinja a `localhost`, use VPN ou coloque um proxy reverso com autenticação na frente.
- **Senha em trânsito:** a senha SSH trafega no corpo da requisição. O HTTPS nativo do serviço protege o trecho navegador → servidor; para o trecho servidor → destino, a própria sessão SSH é criptografada.
- **Senha em repouso:** o frontend guarda apenas host, porta e usuário no `localStorage`. A senha fica só na memória da página.
- **Host key:** a validação usa `~/.ssh/known_hosts`. Hosts ausentes desse arquivo são recusados — adicione a chave antes (`ssh-keyscan`).
- **Chave privada:** `key.pem` é criado com permissão `0600`.
- **Logs:** o servidor não registra senhas, mas registra erros de handshake e de conexão.

## Limitações e roadmap

- [ ] Autenticação do painel (token ou login).
- [ ] Suporte a chave SSH (sem senha) e `ssh-agent`.
- [ ] Conexão persistente por sessão, em vez de abrir/fechar a cada comando.
- [ ] Múltiplos hosts salvos.
- [ ] Leitura de configuração por `.env` (o `.env.example` existe, mas ainda não é consumido).
- [ ] Testes automatizados para a camada de API.

## Contribuição

Contribuições são bem-vindas. Leia o [CONTRIBUTING.md](CONTRIBUTING.md) antes de abrir um pull request.

## Licença

Distribuído sob a licença MIT. Consulte [LICENSE](LICENSE).
