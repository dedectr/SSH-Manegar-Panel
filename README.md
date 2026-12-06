# PanelSSH

PanelSSH é um serviço HTTP desenvolvido em Go que permite a execução remota de comandos em um dispositivo por meio do protocolo SSH. O serviço expõe um endpoint REST que recebe as credenciais de acesso e o comando a ser executado, estabelece a conexão SSH, executa o comando e retorna sua saída.

> **Aviso de segurança:** a versão atual não implementa nenhum mecanismo de autenticação ou autorização no endpoint de execução. Qualquer cliente capaz de alcançar o serviço pode executar comandos no dispositivo de destino. Consulte a seção [Segurança](#segurança) antes de utilizar o projeto em qualquer ambiente.

## Sumário

1. [Requisitos](#requisitos)
2. [Instalação](#instalação)
3. [Execução](#execução)
4. [Documentação da API](#documentação-da-api)
5. [Estrutura do projeto](#estrutura-do-projeto)
6. [Segurança](#segurança)
7. [Contribuição](#contribuição)
8. [Licença](#licença)

## Requisitos

- Go 1.27.4 ou superior, conforme declarado no arquivo `go.mod`.
- Um dispositivo de destino acessível por SSH, com autenticação por usuário e senha habilitada.
- Arquivo `~/.ssh/known_hosts` contendo a chave pública do dispositivo de destino.

## Instalação

Clone o repositório e obtenha as dependências:

```bash
git clone https://github.com/dedectr/SSH-Manegar-Panel PanelSSH
cd PanelSSH
go mod download
```

## Execução

Inicie o serviço com o comando:

```bash
go run .
```

Por padrão, o serviço escuta na porta `9071` e responde por HTTP simples, sem TLS:

```
http://localhost:9071/
```

## Documentação da API

### `POST /cmd`

Estabelece uma conexão SSH com o dispositivo informado, executa o comando solicitado e encerra a conexão.

**Corpo da requisição** (`application/json`):

| Campo      | Tipo    | Obrigatório | Descrição                                      |
|------------|---------|-------------|------------------------------------------------|
| `user`     | string  | Sim         | Nome de usuário para autenticação SSH.         |
| `ip`       | string  | Sim         | Endereço IP ou nome de host do dispositivo.    |
| `password` | string  | Sim         | Senha para autenticação SSH.                   |
| `porta`    | inteiro | Sim         | Porta do serviço SSH no dispositivo.           |
| `COMMAND`  | string  | Sim         | Comando a ser executado no dispositivo.        |

Exemplo:

```bash
curl -X POST http://localhost:9071/cmd \
  -H "Content-Type: application/json" \
  -d '{
        "user": "usuario",
        "ip": "192.168.0.10",
        "password": "senha",
        "porta": 22,
        "COMMAND": "uptime"
      }'
```

**Resposta de sucesso** (`200 OK`):

```json
{
  "message": "OK",
  "COMMAND": "saída combinada de stdout e stderr do comando"
}
```

**Respostas de erro** (`400 Bad Request`):

| Mensagem (`error`)                                          | Causa provável                                                        |
|-------------------------------------------------------------|-----------------------------------------------------------------------|
| `JSON inválido`                                             | O corpo não é JSON válido ou não corresponde ao formato esperado.     |
| `Falha em Criar um server verifique as credencias`          | Falha ao conectar, autenticar ou validar a chave de host.             |
| `Falha em Criar uma session`                                | Falha ao abrir a sessão SSH sobre a conexão estabelecida.            |
| `Falha em executar o comando`                               | O comando retornou erro ou não pôde ser executado.                    |

## Estrutura do projeto

```
PanelSSH/
├── main.go                  # Ponto de entrada; inicializa o servidor HTTP na porta 9071.
├── Api/
│   ├── Api.go               # Definição das rotas HTTP.
│   └── Models/
│       └── SSH.go           # Modelo de dados da requisição.
├── sshManeger/
│   └── SshConn.go           # Conexão SSH, abertura de sessão e execução de comandos.
├── frontend/                # Reservado para a interface do painel (ainda não implementada).
├── Objetivo.txt             # Descrição do objetivo do projeto.
├── go.mod
└── go.sum
```

## Segurança

- **Ausência de autenticação:** o endpoint `POST /cmd` não exige credenciais do cliente. Recomenda-se que o serviço seja executado apenas em interfaces de rede confiáveis, como `localhost`, ou protegido por um proxy reverso com autenticação.
- **Transmissão sem criptografia no serviço:** o servidor HTTP não utiliza TLS. As senhas SSH trafegam em texto claro entre o cliente e o serviço. Utilize um proxy com TLS ou restrinja o acesso à rede local.
- **Verificação de chave de host:** a conexão SSH valida a chave do dispositivo contra o arquivo `~/.ssh/known_hosts`. Conexões a hosts não registrados são recusadas.
- **Caminho do arquivo `known_hosts`:** atualmente o caminho está fixado no código como `.ssh/known_hosts`. Em outros ambientes, esse valor deve ser ajustado antes da execução.
- **Credenciais:** não registre senhas em logs nem as inclua em repositórios.

## Contribuição

Contribuições são bem-vindas. Antes de enviar alterações, leia o guia [CONTRIBUTING.md](CONTRIBUTING.md).

## Licença

Este projeto é distribuído sob a licença MIT. Consulte o arquivo [LICENSE](LICENSE) para o texto completo.
