# PanelSSH

Painel web para executar comandos em máquinas remotas via SSH, direto do navegador. O servidor é escrito em Go, expõe uma API HTTPS na porta `9071` e serve um frontend **embutido no próprio binário** — ou seja, um único executável é suficiente para rodar tudo.

> [!WARNING]
> O PanelSSH **não tem autenticação**. Qualquer pessoa que alcance a porta `9071` pode executar comandos na máquina de destino usando as credenciais enviadas no corpo da requisição. Use apenas em rede confiável (`localhost`, VPN ou rede interna) e leia a seção [Segurança](#segurança) antes de expor o serviço.

---

## Sumário

1. [O que é o PanelSSH](#o-que-é-o-panelssh)
2. [Como funciona por dentro](#como-funciona-por-dentro)
3. [Funcionalidades](#funcionalidades)
4. [Requisitos](#requisitos)
5. [Instalação](#instalação)
6. [Primeira execução](#primeira-execução)
7. [Autenticação SSH](#autenticação-ssh)
8. [Entendendo o certificado TLS](#entendendo-o-certificado-tls)
9. [Flags de linha de comando](#flags-de-linha-de-comando)
10. [Comandos do Makefile](#comandos-do-makefile)
11. [A interface do painel](#a-interface-do-painel)
12. [API](#api)
13. [Estrutura do projeto](#estrutura-do-projeto)
14. [Como estender o projeto](#como-estender-o-projeto)
15. [Segurança](#segurança)
16. [Solução de problemas](#solução-de-problemas)
17. [Limitações e roadmap](#limitações-e-roadmap)
18. [Contribuição](#contribuição)
19. [Licença](#licença)

---

## O que é o PanelSSH

O PanelSSH resolve um problema simples: você quer rodar um comando em outra máquina, mas não quer (ou não pode) abrir um terminal SSH naquele momento. Em vez disso, você abre uma página no navegador, informa host, porta, usuário e senha uma vez, e digita comandos como em um terminal.

```
┌──────────────┐   HTTPS :9071    ┌──────────────────┐   SSH :22    ┌──────────────────┐
│  Navegador   │ ───────────────▶ │  PanelSSH (Go)   │ ───────────▶ │  Host de destino │
│  (frontend)  │ ◀─────────────── │  API /cmd + SSH  │ ◀─────────── │  (servidor SSH)  │
└──────────────┘   JSON + HTML    └──────────────────┘   stdout/err └──────────────────┘
```

Três coisas importantes sobre o desenho:

- O navegador **nunca fala SSH**. Ele fala JSON com o servidor Go.
- O servidor Go é quem abre a conexão SSH de verdade, usando a biblioteca `golang.org/x/crypto/ssh`.
- O servidor é **stateless**: cada comando abre e fecha a própria conexão SSH. Não existe sessão persistente entre um comando e outro.

## Como funciona por dentro

O caminho completo de um comando, passo a passo:

1. **Você preenche o formulário** (host, porta, usuário, senha) e digita um comando. Esses dados ficam só na memória da página — exceto host, porta e usuário, que são salvos no `localStorage` do navegador para conveniência.
2. **O frontend valida** os campos (host vazio, porta fora de 1–65535, comando vazio) e faz `fetch("POST /cmd")` com um JSON.
3. **O Gin recebe a requisição** em `api/api.go`, valida o JSON e monta um `models.SSH`.
4. **`api/ssh/controllerssh.go`** abre a conexão:
   - garante que `~/.ssh/known_hosts` existe (cria vazio se não existir);
   - monta os métodos de autenticação: **ssh-agent**, chaves de `~/.ssh` e, por último, **senha**;
   - usa `knownhosts.New(...)` como `HostKeyCallback`, ou seja, a chave do host é conferida contra o arquivo.
5. **A sessão SSH é criada** e o comando é executado com `session.CombinedOutput(cmd)`, que junta `stdout` e `stderr` em uma única string.
6. **O servidor responde** `200` com `{"message":"OK","COMMAND":"<saída>"}` ou um erro com status apropriado.
7. **O frontend imprime** o comando e a saída no terminal da página, com o tempo de execução.

Consequências desse desenho (bom saber antes de usar):

- **Latência**: cada comando paga o custo de abrir uma conexão SSH (handshake, autenticação, conhecidos por host). Para comandos rápidos, isso pode dominar o tempo total.
- **Sem estado**: `cd /tmp` em um comando não afeta o próximo. Variáveis de ambiente também não persistem.
- **Sem TTY**: a sessão não é interativa. Programas que exigem terminal (como `vim`, `less` ou `top` sem `-b`) não funcionam. Use variantes não interativas (`top -b -n 1`, `ls`, `systemctl status`, etc.).
- **Sem timeout**: se o comando travar, a requisição fica aberta até o comando terminar ou a conexão cair.

## Funcionalidades

- Terminal web com histórico de comandos (`↑` / `↓`), `Ctrl` + `Enter` e botão de limpar.
- Frontend embutido no binário com `//go:embed` — funciona instalado em qualquer diretório.
- HTTPS com certificado autoassinado gerado automaticamente no primeiro start.
- Autenticação automática por **ssh-agent** e chaves de `~/.ssh` — a senha é opcional.
- Verificação de host key via `~/.ssh/known_hosts` (hosts desconhecidos são recusados).
- Instalação do certificado no trust store do sistema ou no Chrome/Chromium via linha de comando.
- Senha nunca é gravada: o `localStorage` guarda apenas host, porta e usuário.
- Interface responsiva, tema escuro corporativo, sem dependências externas (nem Google Fonts).
- Modo `release` do Gin, logs enxutos e sem avisos de desenvolvimento.

## Requisitos

| Item | Detalhe |
|------|---------|
| Go | 1.27.4 ou superior (conforme `go.mod`) |
| Host de destino | SSH habilitado, aceitando **chave pública e/ou senha** |
| `known_hosts` | entrada do host de destino em `~/.ssh/known_hosts` no computador onde o painel roda |
| Porta | `9071` livre no computador onde o painel roda |

Teste o acesso SSH **antes** de abrir o painel — se o `ssh` do terminal não funcionar, o painel também não vai:

```bash
ssh usuario@192.168.0.10
```

Se o host nunca foi acessado, adicione a chave dele:

```bash
ssh-keyscan -H 192.168.0.10 >> ~/.ssh/known_hosts
```

## Instalação

### Opção 1 — compilar do código-fonte (recomendado para desenvolvimento)

```bash
git clone git@github.com:dedectr/SSH-Manegar-Panel.git
cd SSH-Manegar-Panel
make build          # gera bin/panelssh
```

### Opção 2 — `go install` direto do GitHub

```bash
go install github.com/dedectr/SSH-Manegar-Panel@latest
```

O `go install` nomeia o executável a partir do último elemento do caminho do módulo, então o binário se chama **`SSH-Manegar-Panel`** e vai para `$(go env GOPATH)/bin`. Garanta que esse diretório está no `PATH`.

### Opção 3 — instalar a versão local com nome curto

```bash
make install        # compila e grava $(go env GOPATH)/bin/panelssh
```

> O frontend é embutido **em tempo de compilação**. Se você alterar arquivos em `frontend/`, rode `make build` de novo — o HTML antigo continua dentro do binário até recompilar.

## Primeira execução

```bash
make run
# ou, se já compilou:
./bin/panelssh
```

Você deve ver algo assim:

```
2026/12/09 18:36:20 Certificado TLS ausente, gerando um novo par...
2026/12/09 18:36:20 Certificado TLS gerado com sucesso
2026/12/09 18:36:20 Aviso: certificado local ainda não é confiável. Rode `sudo .../panelssh -trust` ...
2026/12/09 18:36:20 PanelSSH dev rodando em https://localhost:9071/
```

O que aconteceu nos bastidores:

1. O app procurou o certificado TLS e não encontrou.
2. Gerou `cert.pem` e `key.pem` em `~/.config/panelssh` (RSA 2048, válido por 1 ano).
3. Avisou que esse certificado ainda não é confiável para o sistema.
4. Subiu o servidor HTTPS em `:9071`.

Abra **https://localhost:9071/** no navegador. Na primeira vez, ele vai reclamar do certificado (explicação na próxima seção).

## Autenticação SSH

O painel tenta autenticar **automaticamente**, nesta ordem:

1. **ssh-agent** — se `SSH_AUTH_SOCK` estiver definido e o agente tiver chaves carregadas.
2. **Chaves em `~/.ssh`** — procura, nesta ordem: `id_ed25519`, `id_ecdsa`, `id_rsa`.
3. **Senha** — só é usada se você preencher o campo (e se os métodos anteriores falharem).

Ou seja: se você já usa SSH por chave nessa máquina, **não precisa digitar senha** — o painel aproveita a mesma chave que o `ssh` do terminal usa.

### Chave em local específico

```bash
PANELSSH_SSH_KEY=~/.ssh/minha_chave ./bin/panelssh
```

A variável aceita vários caminhos separados por `:`. Quando ela é definida, os nomes padrão de `~/.ssh` deixam de ser procurados.

### Chave protegida por passphrase

Sem prompt no terminal, a passphrase é pedida no próprio painel: preencha o campo **Senha** com a passphrase da chave. O backend tenta abrir a chave com ela — e, se o destino também aceitar senha, o mesmo valor é usado como senha SSH.

Se a chave não puder ser aberta, o log mostra o motivo (`Chave SSH ignorada (...)`), mas a conexão continua tentando os próximos métodos.

### Pré-requisitos da chave

- Identidade SSH funcionando **nesta máquina**:

  ```bash
  ssh -o BatchMode=yes usuario@192.168.0.10 true
  ```

- Chave pública instalada no destino (`~/.ssh/authorized_keys`).
- Host em `~/.ssh/known_hosts`.

### Senha continua funcionando

Nada foi removido: se você preencher a senha e o servidor aceitar autenticação por senha, funciona como antes. O campo agora é **opcional**, porque chave e agente são tentados primeiro.

## Entendendo o certificado TLS

Esta é a parte que mais confunde, então vale entender de verdade.

### Por que existe

HTTPS precisa de um certificado para duas coisas:

1. **Criptografar** a conversa (ninguém na rede lê a senha SSH que você digitou).
2. **Provar a identidade** do servidor (é realmente o `localhost`, e não alguém se passando por ele).

### Por que o navegador reclama

Para provar identidade, todo certificado é assinado por uma **Autoridade Certificadora (CA)** que o sistema já conhece. Seu navegador e sistema operacional mantêm uma lista dessas CAs confiáveis — o chamado **trust store**.

O PanelSSH não tem como pedir um certificado a uma CA de verdade (isso exige um domínio público e validação), então ele **assina o próprio certificado**. Isso se chama **autoassinado**. Como essa "CA caseira" não está no trust store, o navegador não tem como confiar e bloqueia a conexão.

A mensagem clássica no log do servidor é:

```
http: TLS handshake error ... remote error: tls: unknown certificate
```

Repare em `remote error`: o erro **veio do cliente**. O servidor está funcionando; quem recusou o certificado foi o navegador/`curl`.

### O que tem dentro do certificado gerado

| Campo | Valor | Para que serve |
|-------|-------|----------------|
| `CN` | `localhost` | nome principal do certificado |
| `SAN` | `localhost`, `127.0.0.1`, `::1` | nomes/IPs que o certificado é válido — é isso que faz `https://localhost` e `https://[::1]` funcionarem |
| `NotBefore` | agora − 1 hora | tolera relógios levemente atrasados |
| `NotAfter` | + 1 ano | validade |
| `BasicConstraints` | `CA:TRUE` | permite importar o certificado como raiz confiável |
| `KeyUsage` | assinatura, cifra, `Certificate Sign` | permissões criptográficas |
| Serial | 128 bits aleatórios | identificador único |
| Chave | RSA 2048 | par público/privado |

O `key.pem` é gravado com permissão **`0600`** (só o dono lê). O `cert.pem` fica `0644` (é público por natureza).

### Onde ficam os arquivos

O diretório é resolvido nesta ordem:

1. flag `-cert-dir <caminho>`
2. variável de ambiente `PANELSSH_HOME`
3. diretório de configuração do usuário → `~/.config/panelssh` no Linux

Se você já tinha `cert.pem`/`key.pem` na raiz do repositório (versões antigas), o app **copia** esse par para o novo diretório no primeiro start, preservando a confiança que você já tinha registrado.

### Os três jeitos de confiar no certificado

**1. Confiar só naquela chamada (nada muda no sistema)**

```bash
curl --cacert ~/.config/panelssh/cert.pem https://localhost:9071/
```

**2. Confiar no sistema (resolve `curl`, `wget`, apps nativos)**

```bash
sudo ./bin/panelssh -trust
```

O comando detecta a distribuição (Debian/Ubuntu, Arch, Fedora/RHEL), copia o certificado para o diretório de âncoras e roda a atualização do trust store (`update-ca-certificates`, `trust extract-compat` ou `update-ca-trust extract`).

**3. Confiar no Chrome/Chromium (banco NSS do usuário)**

```bash
sudo apt install libnss3-tools    # fornece o certutil
./bin/panelssh -trust-chrome
# depois reinicie o navegador
```

**Firefox** usa um banco próprio. Duas opções:

- `about:config` → `security.enterprise_roots.enabled` = `true` (passa a usar o trust store do sistema);
- ou *Configurações → Privacidade e segurança → Certificados → Ver certificados → Autoridades → Importar* e selecione o `cert.pem`.

### Regenerar

```bash
make certs        # apaga o par de ~/.config/panelssh
make run          # o próximo start gera um novo
```

## Flags de linha de comando

| Flag | Descrição |
|------|-----------|
| `-version` | Imprime a versão embutida no binário e sai. |
| `-port <porta>` | Porta de escuta (padrão `9071`); aceita `9072` ou `:9072`. |
| `-cert-dir <dir>` | Define o diretório dos certificados. |
| `-trust` | Instala o certificado no trust store do sistema e sai (precisa de root). |
| `-trust-chrome` | Instala o certificado no banco NSS do Chrome/Chromium e sai. |

```bash
./bin/panelssh -version
./bin/panelssh -port 9072
./bin/panelssh -cert-dir /tmp/lab-certs
sudo ./bin/panelssh -trust
./bin/panelssh -trust-chrome
```

## Comandos do Makefile

| Comando | O que faz |
|---------|-----------|
| `make` | Lista todos os alvos com descrição. |
| `make build` | Compila `bin/panelssh` com `-trimpath` e versão injetada. |
| `make run` | Executa com `go run`, sem gerar binário. |
| `make install` | Compila e instala `panelssh` no `GOBIN`. |
| `make fmt` | Formata o código com `gofmt`. |
| `make vet` | Roda a análise estática do `go vet`. |
| `make test` | Executa os testes (`go test ./...`). |
| `make check` | `fmt` + `vet` + `test`. |
| `make tidy` | Sincroniza `go.mod` e `go.sum`. |
| `make certs` | Remove o certificado de `~/.config/panelssh`. |
| `make trust` | Mostra o comando para confiar no certificado. |
| `make clean` | Remove `bin/`. |
| `make version` | Mostra a versão calculada (via `git describe`). |

A versão vem de:

```bash
VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS := -s -w -X main.version=$(VERSION)
```

Ou seja: o binário compilado sabe de qual commit veio (`./bin/panelssh -version`). O `-s -w` remove símbolos de debug e reduz o tamanho do executável.

## A interface do painel

| Elemento | Comportamento |
|----------|---------------|
| **Host ou IP** | endereço do destino; salvo no `localStorage` |
| **Porta** | 1–65535, padrão `22`; salva no `localStorage` |
| **Usuário** | usuário SSH; salvo no `localStorage` |
| **Senha** | opcional; vale como senha SSH ou passphrase da chave, e fica só na memória da página |
| **Terminal** | saída dos comandos, com rolagem automática |
| **Barra de comando** | `Enter` ou `Ctrl+Enter` executam o comando |
| **Limpar saída** | apaga o histórico visual |
| **Indicador de estado** | `Pronto`, `Executando…`, `Concluído`, `Falhou`, `Sem conexão`, `Faltam dados` |

Atalhos:

- `Ctrl` + `Enter` (ou `Cmd` + `Enter` no macOS) executa o comando.
- `↑` / `↓` navegam pelo histórico de comandos enviados na sessão.

Cores das linhas: azul = comando enviado, cinza = saída, verde = sucesso, vermelho = erro, cinza-claro = dica.

## API

### `POST /cmd`

Abre uma conexão SSH, executa o comando e fecha a conexão.

**Corpo** (`application/json`):

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `user` | string | sim | usuário SSH |
| `ip` | string | sim | IP ou hostname do destino |
| `password` | string | não | senha SSH **ou** passphrase de uma chave criptografada |
| `porta` | inteiro | sim | porta SSH |
| `COMMAND` | string | sim | comando a executar (**maiúsculas**, como no código) |

**Exemplo:**

```bash
curl --cacert ~/.config/panelssh/cert.pem \
  -X POST https://localhost:9071/cmd \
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
  "COMMAND": " 18:40:02 up 3 days,  2:11,  1 user,  load average: 0.08, 0.05, 0.01\n"
}
```

**Erros:**

| Status | `error` | Quando acontece |
|--------|---------|-----------------|
| `400` | `JSON inválido` | corpo ausente, malformado ou com tipo errado (a resposta inclui o campo `json` com o formato esperado) |
| `504` | `Falha ao conectar: verifique credenciais, chave SSH e known_hosts` | falha de conexão, autenticação ou host key não reconhecida |
| `502` | `Falha em Criar uma session` | conectou, mas não conseguiu abrir a sessão |
| `400` | `Falha em executar o comando` | o comando falhou na execução |

Exemplo de erro:

```json
{ "error": "JSON inválido", "json": "user,ip,password,porta,COMMAND" }
```

Testando com `jq`:

```bash
curl -s --cacert ~/.config/panelssh/cert.pem -X POST https://localhost:9071/cmd \
  -H "Content-Type: application/json" \
  -d '{"user":"u","ip":"127.0.0.1","password":"p","porta":22,"COMMAND":"id"}' | jq .
```

## Estrutura do projeto

```
SSH-Manegar-Panel/
├── main.go                     # entradas, flags, embed, TLS e loop do servidor
├── api/
│   ├── api.go                  # rota POST /cmd e tradução de erros
│   ├── models/
│   │   ├── SSH.go              # payload da requisição
│   │   └── Certfiles.go        # caminhos de cert.pem e key.pem
│   └── ssh/
│       ├── controllerssh.go    # conexão, sessão e execução SSH
│       ├── auth.go             # agente, chaves de ~/.ssh e senha
│       └── *_test.go           # testes de autenticação e handshake
├── tls/
│   ├── certifica.go            # geração do certificado autoassinado
│   └── curlacess.go            # client HTTP confiável, trust store e NSS
├── frontend/
│   ├── index.html              # interface (embutida no binário)
│   ├── css/style.css           # tema grafite, sem fontes externas
│   └── js/app.js               # validação, histórico e chamadas à API
├── Makefile
├── go.mod / go.sum
└── README.md
```

O que cada arquivo faz:

- **`main.go`** — lê as flags, decide onde ficam os certificados (com migração dos antigos), liga o modo `release` do Gin, embute e serve o frontend, registra as rotas e chama `RunTLS`.
- **`api/api.go`** — recebe o JSON, aciona a camada SSH e converte cada falha em um status HTTP com mensagem.
- **`api/ssh/controllerssh.go`** — o coração: `ConnSSH()`, `NewSessionSSH()`, `Execute()` e `Disconnect()`. Também garante `~/.ssh/known_hosts`.
- **`api/ssh/auth.go`** — seleção de métodos de autenticação (`authMethods`), leitura de chaves (`keyAuth`), busca em `~/.ssh` (`keyFiles`) e conexão com o agent (`agentAuth`).
- **`tls/certifica.go`** — gera chave RSA e certificado com SAN para `localhost`, `127.0.0.1` e `::1`.
- **`tls/curlacess.go`** — utilitários para confiar no certificado: `LocalHTTPClient`, `SystemTrusted`, `InstallSystemTrust`, `InstallChromeTrust`.
- **`frontend/`** — HTML/CSS/JS puro, sem framework e sem requisições externas.

## Como estender o projeto

**Nova rota na API** — em `api/api.go`:

```go
router.GET("/health", func(ctx *gin.Context) {
    ctx.JSON(http.StatusOK, gin.H{"status": "ok"})
})
```

**Nova flag** — em `main.go`, antes de `flag.Parse()`:

```go
porta := flag.String("port", ":9071", "endereço de escuta")
// depois use no final:
// router.RunTLS(*porta, filesCert.Cert, filesCert.Key)
```

**Novo campo no formulário** — adicione o `<input>` em `frontend/index.html`, inclua no objeto de `readConnection()` em `frontend/js/app.js` e no `models.SSH`. Depois rode `make build`, porque o frontend é embutido.

## Segurança

| Risco | Situação atual | Mitigação recomendada |
|-------|----------------|-----------------------|
| Painel sem autenticação | qualquer cliente na porta `9071` executa comandos | manter em `localhost`, usar VPN ou proxy reverso com login |
| Senha em trânsito | viaja no JSON, protegida pelo HTTPS do painel | não desative o TLS |
| Senha armazenada | nunca é gravada; só na memória da página | — |
| Host não confiável | bloqueado pelo `known_hosts` | adicione a chave com `ssh-keyscan` |
| Chave privada | `key.pem` com `0600` | não compartilhe `~/.config/panelssh` |
| Logs | não registram senha | evite logar o payload em desenvolvimento |
| Força bruta | sem limite de tentativas | não exponha na internet |

O painel executa **qualquer** comando que o usuário SSH tenha permissão de rodar. Se você usa `root`, o painel é equivalente a um shell root exposto.

## Solução de problemas

| Sintoma | Causa provável | Correção |
|---------|----------------|----------|
| `tls: unknown certificate` no log | cliente não confia no certificado autoassinado | use `curl --cacert ~/.config/panelssh/cert.pem` ou `sudo ./bin/panelssh -trust` |
| Navegador mostra "Não seguro" | mesmo motivo acima | `-trust` (sistema) ou `-trust-chrome` |
| `listen tcp :9071: bind: address already in use` | já existe um PanelSSH rodando | `./bin/panelssh -port 9072` ou `fuser -k 9071/tcp` |
| `knownhosts: key is unknown` | host fora do `known_hosts` | `ssh-keyscan -H <host> >> ~/.ssh/known_hosts` |
| `ssh: no supported methods remain` | nenhuma chave foi aceita e não há senha | informe a senha ou instale a chave pública no destino |
| `attempted methods [none publickey]` no log | o destino só aceita chave e a sua não está autorizada | `ssh-copy-id` ou instale a chave em `authorized_keys` |
| Senha não é tentada | o sshd do destino desativa `PasswordAuthentication` | veja `ssh -v` → *Authentications that can continue*; use chave |
| `Chave SSH ignorada (... passphrase ...)` no log | chave criptografada sem passphrase | preencha o campo Senha com a passphrase |
| `ssh-agent` não usado | `SSH_AUTH_SOCK` vazio | rode com o agente ativo (`eval $(ssh-agent)` + `ssh-add`) |
| `Falha em Criar um server verifique as credencias` | senha/usuário/porta errados ou host key ausente | teste `ssh usuario@host` no terminal |
| `Falha em Criar uma session` | limite de sessões do sshd ou conexão caiu | verifique `/var/log/auth.log` no destino |
| `Falha em executar o comando` | comando inexistente ou retornou erro | rode o mesmo comando manualmente |
| Página abre mas assets quebram | binário compilado antes de alterar o frontend | `make build` novamente |
| `open .../key.pem: permission denied` | `~/.config/panelssh` com dono errado (ex.: gerado com `sudo`) | `sudo chown -R $USER ~/.config/panelssh` |
| Chrome continua reclamando após `-trust-chrome` | navegador não foi reiniciado | feche todas as janelas e abra de novo |
| Comando interativo trava | sessão sem TTY | use versão não interativa (`top -b -n 1`) |

Dica de diagnóstico do certificado:

```bash
openssl s_client -connect localhost:9071 -CAfile ~/.config/panelssh/cert.pem < /dev/null
```

## Limitações e roadmap

Limitações conhecidas:

- Sem autenticação no painel.
- Sem encaminhamento de agente (o agent só é usado para autenticar o painel).
- Uma conexão SSH por comando (sem sessão persistente).
- Sem TTY, logo sem comandos interativos.
- Sem timeout configurável para comandos.
- O `.env.example` existe, mas o `.env` ainda **não** é lido.

Roadmap:

- [ ] Autenticação do painel (token ou login).
- [x] Suporte a chave SSH e `ssh-agent`.
- [ ] Sessão SSH persistente por aba.
- [ ] Múltiplos hosts salvos com apelidos.
- [ ] Timeout e limite de saída configuráveis.
- [x] Testes de autenticação e handshake SSH.
- [ ] Testes de HTTP para a camada de API.
- [ ] Configuração via `.env`.

## Contribuição

Contribuições são bem-vindas. Leia o [CONTRIBUTING.md](CONTRIBUTING.md) antes de abrir um pull request. Em resumo:

1. Faça um fork e crie uma branch descritiva.
2. Rode `make check` antes de commitar.
3. Descreva o problema e a solução no PR.

## Licença

Distribuído sob a licença MIT. Consulte [LICENSE](LICENSE) para o texto completo.
