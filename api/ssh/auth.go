package ssh

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// defaultKeyFiles são os nomes procurados em ~/.ssh, em ordem de preferência.
var defaultKeyFiles = []string{"id_ed25519", "id_ecdsa", "id_rsa"}

// authMethods monta os métodos de autenticação disponíveis, nesta ordem:
// ssh-agent, chaves de ~/.ssh e, por último, a senha informada no painel.
//
// A senha também é usada como passphrase quando a chave estiver criptografada.
// O cleanup devolvido fecha o socket do agente e deve ser chamado após o Dial.
func (sshClient *sshConfigRequest) authMethods() ([]ssh.AuthMethod, func(), error) {
	var (
		methods []ssh.AuthMethod
		closers []func()
	)

	cleanup := func() {
		for _, closer := range closers {
			closer()
		}
	}

	if method, closer, err := agentAuth(); err == nil {
		methods = append(methods, method)
		closers = append(closers, closer)
	}

	for _, path := range keyFiles() {
		method, err := keyAuth(path, sshClient.Password)
		if err != nil {
			log.Printf("Chave SSH ignorada (%s): %v", path, err)
			continue
		}
		methods = append(methods, method)
	}

	if sshClient.Password != "" {
		methods = append(methods, ssh.Password(sshClient.Password))
	}

	if len(methods) == 0 {
		cleanup()
		return nil, nil, errors.New(
			"nenhum método de autenticação disponível: sem chave em ~/.ssh, sem ssh-agent e senha vazia",
		)
	}

	return methods, cleanup, nil
}

// agentAuth conecta ao ssh-agent apontado por SSH_AUTH_SOCK.
func agentAuth() (ssh.AuthMethod, func(), error) {
	socket := os.Getenv("SSH_AUTH_SOCK")
	if socket == "" {
		return nil, nil, errors.New("SSH_AUTH_SOCK não definido")
	}

	conn, err := net.Dial("unix", socket)
	if err != nil {
		return nil, nil, fmt.Errorf("conectando ao ssh-agent: %w", err)
	}

	client := agent.NewClient(conn)

	signers, err := client.Signers()
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("lendo chaves do ssh-agent: %w", err)
	}
	if len(signers) == 0 {
		conn.Close()
		return nil, nil, errors.New("ssh-agent sem identidades")
	}

	return ssh.PublicKeys(signers...), func() { conn.Close() }, nil
}

// keyFiles devolve as chaves que realmente existem em disco. A variável
// PANELSSH_SSH_KEY permite indicar caminhos específicos (separados por ":").
func keyFiles() []string {
	var candidates []string

	if custom := os.Getenv("PANELSSH_SSH_KEY"); custom != "" {
		for _, path := range strings.Split(custom, string(os.PathListSeparator)) {
			if path = strings.TrimSpace(path); path != "" {
				candidates = append(candidates, path)
			}
		}
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		for _, name := range defaultKeyFiles {
			candidates = append(candidates, filepath.Join(home, ".ssh", name))
		}
	}

	var found []string
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			found = append(found, path)
		}
	}

	return found
}

// keyAuth carrega uma chave privada. Se estiver criptografada, tenta abri-la
// com a senha informada no painel (usada como passphrase).
func keyAuth(path, passphrase string) (ssh.AuthMethod, error) {
	keyPEM, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	signer, err := ssh.ParsePrivateKey(keyPEM)
	if err != nil {
		var missingPassphrase *ssh.PassphraseMissingError
		if !errors.As(err, &missingPassphrase) {
			return nil, err
		}
		if passphrase == "" {
			return nil, errors.New("chave protegida por passphrase e nenhuma senha informada")
		}

		signer, err = ssh.ParsePrivateKeyWithPassphrase(keyPEM, []byte(passphrase))
		if err != nil {
			return nil, fmt.Errorf("passphrase inválida: %w", err)
		}
	}

	return ssh.PublicKeys(signer), nil
}
