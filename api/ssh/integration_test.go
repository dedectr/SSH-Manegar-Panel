package ssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	xssh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// startTestSSHServer sobe um sshd mínimo em memória que responde qualquer exec
// com "ola\n" e status 0. Devolve a porta e a chave do host.
func startTestSSHServer(t *testing.T, authorize func(xssh.PublicKey) bool) (int, xssh.PublicKey) {
	t.Helper()

	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerando host key: %v", err)
	}
	hostSigner, err := xssh.NewSignerFromKey(hostKey)
	if err != nil {
		t.Fatalf("criando signer do host: %v", err)
	}

	config := &xssh.ServerConfig{
		PublicKeyCallback: func(_ xssh.ConnMetadata, key xssh.PublicKey) (*xssh.Permissions, error) {
			if authorize == nil || authorize(key) {
				return &xssh.Permissions{}, nil
			}
			return nil, errors.New("chave não autorizada")
		},
		PasswordCallback: func(_ xssh.ConnMetadata, pass []byte) (*xssh.Permissions, error) {
			if string(pass) == "senha-certa" {
				return &xssh.Permissions{}, nil
			}
			return nil, errors.New("senha inválida")
		},
	}
	config.AddHostKey(hostSigner)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("abrindo listener: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()

				serverConn, chans, reqs, err := xssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				defer serverConn.Close()
				go xssh.DiscardRequests(reqs)

				for newChannel := range chans {
					if newChannel.ChannelType() != "session" {
						newChannel.Reject(xssh.UnknownChannelType, "só sessão")
						continue
					}

					channel, requests, err := newChannel.Accept()
					if err != nil {
						return
					}

					go func() {
						defer channel.Close()
						for req := range requests {
							switch req.Type {
							case "exec":
								req.Reply(true, nil)
								channel.Write([]byte("ola\n"))
								channel.SendRequest("exit-status", false, xssh.Marshal(struct{ Status uint32 }{0}))
								return
							case "pty-req", "window-change", "env":
								req.Reply(true, nil)
							case "shell":
								// Shell real: as sessões persistentes do painel
								// esperam um /bin/sh do outro lado.
								req.Reply(true, nil)
								rodaShellLocal(channel)
								return
							default:
								req.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	return port, hostSigner.PublicKey()
}

// rodaShellLocal liga o canal SSH a um /bin/sh de verdade, permitindo testar
// cd, variáveis de ambiente, código de saída e stderr.
func rodaShellLocal(channel xssh.Channel) {
	cmd := exec.Command("/bin/sh")
	cmd.Stdin = channel
	cmd.Stdout = channel
	cmd.Stderr = channel
	cmd.Dir = "/"

	if err := cmd.Start(); err != nil {
		return
	}

	status := 0
	if err := cmd.Wait(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			status = exitErr.ExitCode()
		} else {
			status = 1
		}
	}

	channel.SendRequest("exit-status", false, xssh.Marshal(struct{ Status uint32 }{uint32(status)}))
}

// preparaHome cria um ~/.ssh temporário com known_hosts apontando para o host.
func preparaHome(t *testing.T, hostKey xssh.PublicKey, port int) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", "")
	t.Setenv("PANELSSH_SSH_KEY", "")

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Porta não padrão exige o formato [host]:porta no known_hosts.
	linha := knownhosts.Normalize(fmt.Sprintf("localhost:%d", port)) + " " + strings.TrimSpace(string(xssh.MarshalAuthorizedKey(hostKey)))
	if err := os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte(linha+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return home
}

func TestConexaoUsaChaveSemSenha(t *testing.T) {
	origem := t.TempDir()
	chave := newTestKey(t, origem, "id_ed25519", "")

	privPEM, err := os.ReadFile(chave)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := xssh.ParsePrivateKey(privPEM)
	if err != nil {
		t.Fatal(err)
	}

	port, hostKey := startTestSSHServer(t, func(key xssh.PublicKey) bool {
		return string(key.Marshal()) == string(signer.PublicKey().Marshal())
	})

	home := preparaHome(t, hostKey, port)
	if err := os.Rename(chave, filepath.Join(home, ".ssh", "id_ed25519")); err != nil {
		t.Fatal(err)
	}

	client := NewsshConfigRequest("teste", "localhost", "", port)
	conexao, err := client.ConnSSH()
	if err != nil {
		t.Fatalf("ConnSSH() com chave falhou: %v", err)
	}
	defer client.Disconnect(conexao)

	sessao, err := client.NewSessionSSH(conexao)
	if err != nil {
		t.Fatalf("NewSessionSSH() falhou: %v", err)
	}
	defer sessao.Close()

	saida, err := client.Execute(sessao, "echo ola")
	if err != nil {
		t.Fatalf("Execute() falhou: %v", err)
	}
	if saida != "ola\n" {
		t.Fatalf("Execute() = %q, esperava %q", saida, "ola\n")
	}
}

func TestConexaoUsaSenhaQuandoNaoHaChave(t *testing.T) {
	port, hostKey := startTestSSHServer(t, func(xssh.PublicKey) bool { return false })
	preparaHome(t, hostKey, port)

	client := NewsshConfigRequest("teste", "localhost", "senha-certa", port)
	conexao, err := client.ConnSSH()
	if err != nil {
		t.Fatalf("ConnSSH() com senha falhou: %v", err)
	}
	client.Disconnect(conexao)
}

// agenteVazio implementa agent.Agent sem nenhuma identidade carregada.
type agenteVazio struct{}

func (agenteVazio) List() ([]*agent.Key, error) { return nil, nil }
func (agenteVazio) Sign(xssh.PublicKey, []byte) (*xssh.Signature, error) {
	return nil, errors.New("nenhuma chave no agente")
}
func (agenteVazio) Add(agent.AddedKey) error        { return nil }
func (agenteVazio) Remove(xssh.PublicKey) error     { return nil }
func (agenteVazio) RemoveAll() error                { return nil }
func (agenteVazio) Lock([]byte) error               { return nil }
func (agenteVazio) Unlock([]byte) error             { return nil }
func (agenteVazio) Signers() ([]xssh.Signer, error) { return nil, nil }

// servidorAgentVazio sobe um ssh-agent vazio em um socket unix temporário.
func servidorAgentVazio(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "agent.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("abrindo socket do agente: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				agent.ServeAgent(agenteVazio{}, conn)
			}()
		}
	}()

	return path
}

// Regressão: um ssh-agent sem identidades não pode impedir o uso da chave em
// ~/.ssh (o método publickey vazio abortava a rodada de autenticação).
func TestChaveFuncionaComAgentVazio(t *testing.T) {
	origem := t.TempDir()
	chave := newTestKey(t, origem, "id_ed25519", "")

	privPEM, err := os.ReadFile(chave)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := xssh.ParsePrivateKey(privPEM)
	if err != nil {
		t.Fatal(err)
	}

	port, hostKey := startTestSSHServer(t, func(key xssh.PublicKey) bool {
		return string(key.Marshal()) == string(signer.PublicKey().Marshal())
	})

	home := preparaHome(t, hostKey, port)
	t.Setenv("SSH_AUTH_SOCK", servidorAgentVazio(t))

	if err := os.Rename(chave, filepath.Join(home, ".ssh", "id_ed25519")); err != nil {
		t.Fatal(err)
	}

	client := NewsshConfigRequest("teste", "localhost", "", port)
	conexao, err := client.ConnSSH()
	if err != nil {
		t.Fatalf("ConnSSH() com agent vazio falhou: %v", err)
	}
	client.Disconnect(conexao)

	if _, _, err := client.authMethods(); err != nil {
		t.Fatalf("authMethods() falhou: %v", err)
	}
}
