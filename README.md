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
8. [Sessão SSH persistente (API `/cmd`)](#sessão-ssh-persistente-api-cmd)
9. [Entendendo o certificado TLS](#entendendo-o-certificado-tls)
10. [Flags de linha de comando](#flags-de-linha-de-comando)
11. [Comandos do Makefile](#comandos-do-makefile)
12. [A interface do painel](#a-interface-do-painel)
13. [API](#api)
14. [Estrutura do projeto](#estrutura-do-projeto)
15. [Como estender o projeto](#como-estender-o-projeto)
16. [Segurança](#segurança)
17. [Solução de problemas](#solução-de-problemas)
18. [Limitações e roadmap](#limitações-e-roadmap)
19. [Contribuição](#contribuição)
20. [Licença](#licença)

---

## O que é o PanelSSH

O PanelSSH é um terminal SSH no navegador. Você abre a página, informa host, porta e usuário, clica em **Conectar** e cai direto no prompt da máquina remota — com PTY de verdade, cores, `vim`, `htop`, `tmux`, completar com `Tab`, tudo o que um terminal normal faz.

```
┌──────────────┐  HTTPS :9071     ┌──────────────────┐   SSH :22    ┌──────────────────┐
│  Navegador   │ ───────────────▶ │  PanelSSH (Go)   │ ───────────▶ │  Host de destino │
│  xterm.js    │ ◀─────────────── │  /ws + PTY       │ ◀─────────── │  (servidor SSH)  │
└──────────────┘  WebSocket       └──────────────────┘   bytes      └──────────────────┘
```

Três coisas importantes sobre o desenho:

- O navegador **nunca fala SSH**. Ele fala WebSocket (bytes do terminal + JSON de controle) com o servidor Go.
- O servidor Go é quem abre a conexão SSH de verdade, usando `golang.org/x/crypto/ssh`, e pede um **PTY** (`xterm-256color`) com as dimensões da tela do navegador.
- Existem dois caminhos: o **terminal interativo** em `/ws` (uso normal da página) e a **API `POST /cmd`** (automação, scripts, `curl`), que usa uma shell persistente sem TTY.

## Como funciona por dentro

### Terminal interativo (o caminho da página)

1. **Você preenche o formulário** e clica em Conectar. Usuário, host e porta são salvos no `localStorage`; a senha fica só na memória da página.
2. **O xterm.js abre o WebSocket** em `wss://<painel>/ws` e manda a primeira mensagem, em JSON, com `user`, `ip`, `porta`, `password`, `cols` e `rows`.
3. **O servidor autentica e abre o SSH** (`api/ssh/controllerssh.go` + `auth.go`): ssh-agent, chaves de `~/.ssh` e, por último, senha. A host key é conferida contra `~/.ssh/known_hosts`.
4. **`api/ssh/terminal.go` pede o PTY** com `RequestPty("xterm-256color", rows, cols, ...)` e chama `Session.Shell()`. A partir daí, `stdout` e `stderr` vão para o mesmo pipe, porque na tela é um terminal só.
5. **Ponte bidirecional** (`api/terminal.go`): saída do servidor vira frames **binários** para o navegador; teclas do navegador viram bytes para o `stdin` remoto. Frames de **texto** carregam controle — hoje, `{"type":"resize","cols":…,"rows":…}`, traduzido em `WindowChange` no PTY.
6. **Redimensionamento**: o `FitAddon` recalcula colunas/linhas quando a janela muda (ou entra em tela cheia) e o navegador avisa o servidor; o `stty size` remoto acompanha na hora.
7. **Fim da sessão**: quando o shell remoto sai (ou a conexão cai), o servidor manda `{"type":"exit"}` e fecha o WebSocket. O terminal mostra o aviso e o formulário volta.

### API `POST /cmd` (automação)

1. **O cliente envia** `POST /cmd` com `user`, `ip`, `porta`, `password` e `COMMAND`.
2. **`api/ssh/session.go`** procura uma shell viva para aquele `usuário@host:porta`; se não existir, abre uma (`Session.Shell()`).
3. **O comando é enviado** seguido de um marcador aleatório: `printf '<marcador>%s\n' "$?"`. Tudo o que chegar antes do marcador é a saída; o número depois dele é o código de saída.
4. **`exec 2>&1`** na abertura da shell une `stderr` ao `stdout`, preservando a ordem real.
5. **A resposta** é `{"message":"OK","COMMAND":"<saída>","exit_code":0}`.

Consequências do modo `/cmd` (diferente do terminal):

- **Latência**: só o primeiro comando paga handshake; os seguintes vão direto na shell já aberta.
- **Estado preservado**: `cd /tmp`, `export FOO=bar` e funções sobrevivem entre comandos do mesmo host.
- **Uma sessão por destino**: a chave é `usuário@host:porta`; requisições do mesmo destino são serializadas.
- **Expiração por inatividade**: `-session-idle` (padrão `10m`).
- **Timeout por comando**: `-cmd-timeout` (padrão `60s`); se estourar, a sessão é encerrada.
- **Sem TTY**: para comandos interativos, use o terminal da página. Na API, prefira `top -b -n 1`, `systemctl status`, etc.
- **Cuidado com comandos que leem stdin**: um programa que leia stdin sem argumento (`cat` sozinho) pode engolir o marcador e travar até o timeout.

## Funcionalidades

- **Terminal interativo de verdade**: PTY remoto (`xterm-256color`) com cores, `vim`, `htop`, `tmux`, `Tab` e atalhos — tudo renderizado pelo xterm.js.
- **Redimensionamento automático**: a tela do navegador manda `cols`/`rows` para o PTY; `stty size` acompanha.
- **Três temas** (Grafite, Clássico e Claro) que trocam também a paleta do terminal, com preferência salva e atalho por URL (`?theme=claro`).
- **Histórico de conexões** em `localStorage` (usuário, host e porta — nunca a senha).
- **Sessão SSH persistente** na API: `cd`, variáveis e funções sobrevivem entre comandos do mesmo host.
- **Código de saída** por comando na API (`exit_code`).
- Frontend embutido no binário com `//go:embed`, incluindo o xterm.js vendorizado — funciona instalado em qualquer diretório, **sem CDN**.
- HTTPS com certificado autoassinado gerado automaticamente no primeiro start.
- Autenticação automática por **ssh-agent** e chaves de `~/.ssh` — a senha é opcional.
- Verificação de host key via `~/.ssh/known_hosts` (hosts desconhecidos são recusados).
- Instalação do certificado no trust store do sistema ou no Chrome/Chromium via linha de comando.
- Senha nunca é gravada.
- Interface responsiva, sem fontes externas.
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

## Sessão SSH persistente (API `/cmd`)

Esta seção é sobre a **API `POST /cmd`**, usada por scripts e automação. O terminal da página não usa esse mecanismo: ele tem uma sessão própria por WebSocket, com PTY. Se o que você quer é um shell interativo, abra a página e clique em **Conectar**.

Na API, os comandos não abrem uma conexão nova a cada execução: o painel mantém **uma shell viva por destino** e manda os comandos para ela. Na prática:

```text
$ cd /var/log
$ pwd
/var/log            ← sobreviveu ao comando anterior
$ export AMBIENTE=producao
$ echo $AMBIENTE
producao            ← variável continua definida
```

Também funciona com múltiplas linhas:

```bash
for i in 1 2 3; do
  echo "linha $i"
done
```

### Como o painel sabe onde a saída termina

Cada comando é seguido de uma linha com um marcador aleatório e o código de saída:

```sh
uptime
printf '__PANELSSH_9f3c...__%s
' "$?"
```

O leitor acumula tudo até encontrar o marcador. Isso evita depender de prompt, de `PS1` ou de tempo de silêncio — funciona igual em `sh`, `bash`, `zsh`, `ksh` e `dash`.

### O que encerra a sessão

| Situação | O que acontece |
|----------|----------------|
| `DELETE /session` | a shell é fechada na hora; o próximo comando abre outra |
| `-session-idle` sem uso | a shell é fechada na próxima chamada |
| `-cmd-timeout` estourado | o comando é abandonado e a shell é encerrada |
| o servidor remoto derrubou a conexão | a próxima escrita falha; o painel abre outra sessão e repete **uma vez** |
| o binário do painel reiniciou | todas as sessões se perdem (elas vivem só na memória) |

### Detalhes que valem saber

- **Nada é executado duas vezes por acidente**: a repetição automática só acontece quando a escrita falha antes de o comando ser entregue. Timeout nunca repete.
- **Sem TTY na API**: na rota `/cmd`, programas de tela cheia não funcionam (`top -b -n 1`, `watch -n 1 comando` e afins funcionam). Para interativo, use o terminal da página.
- **Shell do usuário**: o painel usa o shell de login do destino (normalmente `bash`). Ele precisa entender `$?` e `printf`, o que cobre as shells POSIX.
- **Isolamento**: não há separação por navegador. Todos que abrirem o painel apontando para o mesmo `usuário@host:porta` compartilham a mesma shell. Sem autenticação no painel, isso é o esperado — mas vale ter em mente.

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
| `-cmd-timeout <duração>` | Tempo máximo por comando (padrão `60s`). Estourou, a sessão é encerrada. |
| `-session-idle <duração>` | Inatividade até fechar a shell (padrão `10m`). |
| `-cert-dir <dir>` | Define o diretório dos certificados. |
| `-trust` | Instala o certificado no trust store do sistema e sai (precisa de root). |
| `-trust-chrome` | Instala o certificado no banco NSS do Chrome/Chromium e sai. |

```bash
./bin/panelssh -version
./bin/panelssh -port 9072
./bin/panelssh -cmd-timeout 30s -session-idle 5m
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
| `make start` | Compila e sobe o painel em background, com log em `~/.config/panelssh/panel.log`. |
| `make stop` | Para o painel (vale para qualquer processo `panelssh`). |
| `make restart` | `stop` + `start`. |
| `make status` | Mostra PID, versão, porta em escuta e a resposta HTTP. |
| `make logs` | Acompanha o log em tempo real (`tail -f`). |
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

Exemplo de ciclo completo:

```bash
make start            # sobe na 9071 em background
make status           # pid, versão, porta e HTTP 200
make logs             # acompanha o log (Ctrl+C sai sem parar o painel)
make restart          # depois de um rebuild
make stop             # encerra

make start PORT=9072  # sobe em outra porta
```

Detalhes:

- `make start` roda com `setsid`, então o painel continua vivo depois que o terminal fecha.
- O log é cumulativo — `make logs` mostra as últimas 30 linhas e segue.
- `make stop` usa `pkill -x panelssh`, ou seja, encerra **qualquer** instância com esse nome, inclusive uma aberta em primeiro plano em outro terminal.

A versão vem de:

```bash
VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS := -s -w -X main.version=$(VERSION)
```

Ou seja: o binário compilado sabe de qual commit veio (`./bin/panelssh -version`). O `-s -w` remove símbolos de debug e reduz o tamanho do executável.

## A interface do painel

A página é um terminal em tela cheia com uma barra de conexão fina no topo.

| Elemento | Comportamento |
|----------|---------------|
| **Usuário** | usuário SSH; salvo no `localStorage` |
| **Host ou IP** | endereço do destino; salvo no `localStorage` |
| **Porta** | 1–65535, padrão `22`; salva no `localStorage` |
| **Senha** | opcional; vale como senha SSH ou passphrase da chave, e fica só na memória da página |
| **Histórico** | conexões recentes (`usuário@host:porta`) para preencher o formulário com um clique |
| **Conectar** | abre o WebSocket e o PTY remoto |
| **Desconectar** | encerra a sessão e volta ao formulário |
| **Indicador de estado** | `Desconectado`, `Conectando…`, `Conectado`, `Falhou` |
| **Tema** | Grafite, Clássico e Claro — troca a interface e a paleta do terminal |
| **Limpar** | apaga o conteúdo visível do terminal |
| **Baixar log** | baixa o buffer atual do terminal como `.log` |
| **Tela cheia** | expande o terminal para a janela inteira (`Esc` sai) |

Dentro do terminal valem os atalhos do próprio shell (`Ctrl+C`, `Ctrl+D`, `Tab`, `↑`/`↓`, etc.) e a seleção/cópia normal do navegador.

### Temas

| Tema | Quando usar |
|------|-------------|
| **Grafite** | padrão; cinza escuro corporativo, bom para uso o dia todo |
| **Clássico** | preto e verde, para quem gosta do terminal tradicional |
| **Claro** | fundo branco e alto contraste, melhor no sol ou em projetor |

A troca é imediata e fica salva em `localStorage`. Também dá para abrir já em um tema: `https://localhost:9071/?theme=claro` (`grafite`, `classico` ou `claro`).

## API

### `WebSocket /ws` (terminal interativo)

É o canal usado pela página. O handshake é:

1. Abra o WebSocket em `wss://localhost:9071/ws`.
2. Envie **uma mensagem de texto** com os dados de conexão:

```json
{
  "user": "usuario",
  "ip": "192.168.0.10",
  "porta": 22,
  "password": "senha",
  "cols": 120,
  "rows": 30
}
```

3. O servidor responde `{"type":"ready","user":"…","host":"…","port":22}` e a partir daí:
   - frames **binários** = bytes crus do terminal (saída do servidor / teclas do cliente);
   - frames de **texto** = controle. Hoje: `{"type":"resize","cols":120,"rows":40}`.
4. No fim, o servidor envia `{"type":"exit"}` e fecha o socket. Em falha de conexão, envia `{"type":"error","error":"…"}` e fecha.

Detalhes:

- `cols`/`rows` são opcionais; sem eles o PTY nasce com `80x24`.
- `Origin` diferente do host do painel é recusado (proteção simples contra *cross-site WebSocket hijacking*).
- A sessão fecha quando o WebSocket fecha: não há reconexão automática.

### `POST /cmd`

Executa o comando na shell persistente do destino (abrindo-a se necessário).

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
  "COMMAND": " 18:40:02 up 3 days,  2:11,  1 user,  load average: 0.08, 0.05, 0.01\n",
  "exit_code": 0
}
```

`COMMAND` traz `stdout` **e** `stderr` juntos, na ordem em que foram escritos. `exit_code` é o `$?` do comando — `0` é sucesso.

**Erros:**

| Status | `error` | Quando acontece |
|--------|---------|-----------------|
| `400` | `JSON inválido` | corpo ausente, malformado ou com tipo errado (a resposta inclui o campo `json` com o formato esperado) |
| `400` | `comando vazio` | `COMMAND` ausente ou só com espaços |
| `504` | `Falha ao conectar: verifique credenciais, chave SSH e known_hosts` | falha de conexão, autenticação ou host key não reconhecida |
| `504` | `Comando excedeu o tempo limite; a sessão foi encerrada` | passou de `-cmd-timeout` |
| `502` | `Falha na sessão SSH` | conectou, mas a shell remota caiu ou não pôde ser aberta |

Observação: um comando que termina com código diferente de zero **não** é erro HTTP — a resposta é `200` com `exit_code` preenchido. Isso permite tratar `grep` sem resultado ou `systemctl is-active` sem confundir com falha de infraestrutura.

Exemplo de erro:

```json
{ "error": "JSON inválido", "json": "user,ip,password,porta,COMMAND" }
```

### `DELETE /session`

Encerra a shell persistente do destino. O próximo `POST /cmd` abre outra.

```bash
curl --cacert ~/.config/panelssh/cert.pem \
  -X DELETE https://localhost:9071/session \
  -H "Content-Type: application/json" \
  -d '{"user":"usuario","ip":"192.168.0.10","porta":22}'
```

**Resposta** — `200 OK`:

```json
{ "message": "sessão encerrada" }
```

Encerrar um destino sem sessão aberta também responde `200` — a operação é idempotente.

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
│   ├── api.go                  # rotas POST /cmd, DELETE /session e GET /ws
│   ├── terminal.go             # WebSocket <-> PTY (binário + controle/JSON)
│   ├── models/
│   │   ├── SSH.go              # payload da requisição
│   │   └── Certfiles.go        # caminhos de cert.pem e key.pem
│   └── ssh/
│       ├── controllerssh.go    # conexão SSH e credenciais de host
│       ├── session.go          # shell persistente, marcador, timeout e manager
│       ├── terminal.go         # conexão com PTY, leitura/escrita e resize
│       ├── auth.go             # agente, chaves de ~/.ssh e senha
│       └── *_test.go           # testes de auth, handshake, sessão e terminal
├── tls/
│   ├── certifica.go            # geração do certificado autoassinado
│   └── curlacess.go            # client HTTP confiável, trust store e NSS
├── frontend/
│   ├── index.html              # interface (embutida no binário)
│   ├── css/style.css           # layouts e os três temas
│   ├── js/app.js               # xterm.js, WebSocket, resize, temas e histórico
│   └── vendor/                 # xterm.js + addon-fit + CSS (sem CDN)
├── Makefile
├── go.mod / go.sum
└── README.md
```

O que cada arquivo faz:

- **`main.go`** — lê as flags, decide onde ficam os certificados (com migração dos antigos), liga o modo `release` do Gin, embute e serve o frontend, registra as rotas e chama `RunTLS`.
- **`api/api.go`** — recebe o JSON, aciona o gerenciador de sessões e converte cada falha em um status HTTP com mensagem; registra `/ws`.
- **`api/terminal.go`** — o WebSocket: lê o handshake, abre o `Terminal`, faz a ponte binária nos dois sentidos, trata `resize`, ping/pong e `exit`.
- **`api/ssh/controllerssh.go`** — `ConnSSH()`, `NewSessionSSH()`, `Execute()` e `Disconnect()` — a conexão crua. Também garante `~/.ssh/known_hosts`.
- **`api/ssh/session.go`** — o modo persistente da API: `Manager` (uma shell por destino), marcador aleatório, timeout, expiração por inatividade e reabertura automática.
- **`api/ssh/terminal.go`** — o modo interativo: `RequestPty`, `Shell`, `io.Pipe` unindo `stdout`/`stderr`, `WindowChange` e fechamento limpo.
- **`api/ssh/auth.go`** — seleção de métodos de autenticação (`authMethods`), leitura de chaves (`keyAuth`), busca em `~/.ssh` (`keyFiles`) e conexão com o agent (`agentAuth`).
- **`tls/certifica.go`** — gera chave RSA e certificado com SAN para `localhost`, `127.0.0.1` e `::1`.
- **`tls/curlacess.go`** — utilitários para confiar no certificado: `LocalHTTPClient`, `SystemTrusted`, `InstallSystemTrust`, `InstallChromeTrust`.
- **`frontend/`** — HTML/CSS/JS puro, sem framework e sem requisições externas. O xterm.js e o addon-fit ficam em `frontend/vendor/` (licença MIT, arquivo `LICENSE.xterm`).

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
| Página abre mas assets quebram (404 em `vendor/xterm.js`) | binário compilado antes de alterar o frontend | `make build` novamente |
| `conexão encerrada` logo após conectar | sshd fechou o channel ou o PTY não foi aceito | veja o log do painel e teste `ssh -tt usuario@host` |
| `open .../key.pem: permission denied` | `~/.config/panelssh` com dono errado (ex.: gerado com `sudo`) | `sudo chown -R $USER ~/.config/panelssh` |
| Chrome continua reclamando após `-trust-chrome` | navegador não foi reiniciado | feche todas as janelas e abra de novo |
| Comando interativo trava na API | `/cmd` usa shell sem TTY | use o terminal da página ou a versão não interativa (`top -b -n 1`) |
| Terminal em branco, sem prompt | falha silenciosa no WebSocket ou asset não carregado | abra o console do navegador; confira `GET /ws` no log do painel |
| `Falha ao conectar` no terminal | credenciais, chave ou `known_hosts` | teste `ssh usuario@host` no terminal |
| `Comando excedeu o tempo limite` | passou de `-cmd-timeout` (ou o comando ficou lendo stdin) | aumente `-cmd-timeout` ou use `comando < /dev/null` |
| `cat` sozinho trava | leu stdin da shell e engoliu o marcador | use `cat arquivo` ou dê `< /dev/null` |
| `cd` não parece valer | host, porta ou usuário diferentes entre os comandos | a sessão é por `usuário@host:porta`; confira o formulário |
| Saída antiga aparece no primeiro comando | banner/motd do servidor | já é descartado na abertura; se persistir, `DELETE /session` |
| `Falha na sessão SSH` | shell remota caiu ou foi encerrada | repita o comando; se persistir, `DELETE /session` |

Dica de diagnóstico do certificado:

```bash
openssl s_client -connect localhost:9071 -CAfile ~/.config/panelssh/cert.pem < /dev/null
```

## Limitações e roadmap

Limitações conhecidas:

- Sem autenticação no painel — quem abre a página e conhece as credenciais ganha um shell na máquina.
- Sem encaminhamento de agente (o agent só é usado para autenticar o painel).
- Uma aba = uma sessão: fechar ou recarregar a página encerra o shell remoto (não há reconexão automática).
- O terminal interativo usa uma conexão SSH própria; ele não compartilha a shell persistente da API `/cmd`.
- Na API `/cmd` (sem TTY), comandos que leem stdin podem consumir o marcador e travar até o timeout, e a shell precisa entender `$?` e `printf` (shells POSIX em geral).
- As sessões vivem só na memória: reiniciar o painel fecha todas.
- O `.env.example` existe, mas o `.env` ainda **não** é lido.

Roadmap:

- [ ] Autenticação do painel (token ou login).
- [x] Suporte a chave SSH e `ssh-agent`.
- [x] Sessão SSH persistente por `usuário@host:porta`.
- [x] Timeout por comando e expiração por inatividade.
- [ ] Múltiplos hosts salvos com apelidos.
- [ ] Limite de saída por comando.
- [x] Terminal interativo com PTY e WebSocket.
- [x] Terminal no navegador com xterm.js e redimensionamento.
- [x] Três temas de interface.
- [x] Testes de autenticação, handshake, sessão e terminal.
- [ ] Testes de HTTP para a camada de API.
- [ ] Configuração via `.env`.

## Contribuição

Contribuições são bem-vindas. Leia o [CONTRIBUTING.md](CONTRIBUTING.md) antes de abrir um pull request. Em resumo:

1. Faça um fork e crie uma branch descritiva.
2. Rode `make check` antes de commitar.
3. Descreva o problema e a solução no PR.

## Licença

Distribuído sob a licença MIT. Consulte [LICENSE](LICENSE) para o texto completo.
