package ssh

import (
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type sshConfigRequest struct {
	User     string
	Dominion string
	Password string
	Porta    int
}

// Criar um Contrutor // class = struct
func NewsshConfigRequest(user string, dominion string, password string, porta int) *sshConfigRequest {
	return &sshConfigRequest{
		User:     user,
		Dominion: dominion,
		Password: password,
		Porta:    porta,
	}
}

// herança da class /// implementando o metodo ConnSSH() na struct//class
func (sshClient *sshConfigRequest) ConnSSH() (*ssh.Client, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Println("Erro: Buscar a home")
		return nil, err
	}

	path := filepath.Join(home, ".ssh", "known_hosts")

	err = os.MkdirAll(filepath.Dir(path), 0700)
	if err != nil {
		log.Println("Erro: Criar DIR .ssh")
		return nil, err
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			log.Println("Erro: Criar o arquivo known_hosts")
			return nil, err
		}
		f.Close()
	}

	hostnameknow, err := knownhosts.New(path)

	if err != nil {
		log.Printf("Erro: known_hosts: %v", err)
		return nil, err
	}

	methods, cleanup, err := sshClient.authMethods()
	if err != nil {
		log.Println("Erro: nenhum método de autenticação:", err)
		return nil, err
	}
	// A autenticação termina durante o Dial, então o socket do agente pode ser
	// fechado assim que a conexão é estabelecida.
	defer cleanup()

	config := &ssh.ClientConfig{
		User: sshClient.User,
		// ssh-agent, chaves de ~/.ssh e senha (nesta ordem).
		Auth:            methods,
		HostKeyCallback: hostnameknow,
		Timeout:         15 * time.Second,
	}

	adress := net.JoinHostPort(sshClient.Dominion, strconv.Itoa(sshClient.Porta))

	client, err := ssh.Dial("tcp", adress, config)
	if err != nil {
		log.Printf("Erro: Criar Conexão TCP: %v", err)
		return nil, err
	}
	return client, nil
}

func (sshClient *sshConfigRequest) NewSessionSSH(client *ssh.Client) (*ssh.Session, error) {
	session, err := client.NewSession()
	if err != nil {
		log.Printf("Erro: Criar Session: %v", err)
		return nil, err
	}
	return session, nil
}

func (sshClient *sshConfigRequest) Execute(session *ssh.Session, command string) (string, error) {
	saida, err := session.CombinedOutput(command)
	if err != nil {
		log.Printf("Erro: Criar Session: %v", err)
		return "", err
	}
	return string(saida), nil
}

func (sshClient *sshConfigRequest) Disconnect(client *ssh.Client) error {
	return client.Close()
}
