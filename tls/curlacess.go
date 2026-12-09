package tls

import (
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// LocalCertName é o nome usado ao registrar o certificado no trust store.
	LocalCertName = "panelssh-local"

	clientTimeout = 10 * time.Second
)

// LoadCertPool carrega um certificado PEM em um pool próprio.
func LoadCertPool(certPath string) (*x509.CertPool, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("lendo %s: %w", certPath, err)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(certPEM) {
		return nil, fmt.Errorf("%s não contém nenhum certificado PEM válido", certPath)
	}

	return pool, nil
}

// LocalHTTPClient devolve um cliente HTTP que confia apenas no certificado local.
// Útil para chamar https://localhost:9071 sem desativar a verificação.
func LocalHTTPClient(certPath string) (*http.Client, error) {
	pool, err := LoadCertPool(certPath)
	if err != nil {
		return nil, err
	}

	return &http.Client{
		Timeout: clientTimeout,
		Transport: &http.Transport{
			TLSClientConfig: &stdtls.Config{
				RootCAs:    pool,
				MinVersion: stdtls.VersionTLS12,
			},
		},
	}, nil
}

// SystemTrusted informa se o certificado já está no trust store do sistema.
func SystemTrusted(certPath string) bool {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return false
	}

	block, _ := pem.Decode(certPEM)
	if block == nil {
		return false
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false
	}

	pool, err := x509.SystemCertPool()
	if err != nil {
		return false
	}

	for _, subject := range pool.Subjects() {
		if string(subject) == string(cert.RawSubject) {
			return true
		}
	}

	return false
}

// InstallSystemTrust copia o certificado para o trust store do sistema e
// atualiza a base de CAs. Precisa ser executado como root.
func InstallSystemTrust(certPath, name string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("instalação automática só é suportada no Linux (atual: %s)", runtime.GOOS)
	}
	if os.Geteuid() != 0 {
		return errors.New("precisa de root para escrever no trust store do sistema (use sudo)")
	}
	if name == "" {
		name = LocalCertName
	}

	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("lendo %s: %w", certPath, err)
	}

	dir, file, updateCmd, err := trustStoreTarget(name)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("criando %s: %w", dir, err)
	}

	dest := filepath.Join(dir, file)
	if err := os.WriteFile(dest, certPEM, 0o644); err != nil {
		return fmt.Errorf("gravando %s: %w", dest, err)
	}

	args := strings.Fields(updateCmd)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("executando %q: %w", updateCmd, err)
	}

	return nil
}

// InstallChromeTrust adiciona o certificado ao banco NSS do usuário, usado
// pelo Chrome/Chromium no Linux. Não precisa de root, mas exige certutil.
func InstallChromeTrust(certPath, name string) error {
	if _, err := exec.LookPath("certutil"); err != nil {
		return errors.New("certutil não encontrado: instale o pacote libnss3-tools")
	}
	if name == "" {
		name = LocalCertName
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("descobrindo o home do usuário: %w", err)
	}

	dbDir := filepath.Join(home, ".pki", "nssdb")
	if err := os.MkdirAll(dbDir, 0o700); err != nil {
		return fmt.Errorf("criando %s: %w", dbDir, err)
	}

	db := "sql:" + dbDir
	if _, err := os.Stat(filepath.Join(dbDir, "cert9.db")); errors.Is(err, os.ErrNotExist) {
		init := exec.Command("certutil", "-d", db, "-N", "--empty-password")
		if out, err := init.CombinedOutput(); err != nil {
			return fmt.Errorf("iniciando o banco NSS: %w (%s)", err, strings.TrimSpace(string(out)))
		}
	}

	cmd := exec.Command("certutil", "-d", db, "-A", "-t", "C,,", "-n", name, "-i", certPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("adicionando ao NSS: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	return nil
}

// TrustHint devolve a instrução de como confiar no certificado local.
func TrustHint(certPath string) string {
	return fmt.Sprintf(
		"certificado local ainda não é confiável. Rode `sudo %s --trust` para instalar no sistema, "+
			"ou use `curl --cacert %s https://localhost:9071/`",
		os.Args[0], certPath,
	)
}

// trustStoreTarget devolve o diretório, o nome do arquivo e o comando de
// atualização do trust store conforme a distribuição.
func trustStoreTarget(name string) (dir, file, updateCmd string, err error) {
	switch {
	case fileExists("/etc/debian_version"):
		return "/usr/local/share/ca-certificates", name + ".crt", "update-ca-certificates", nil
	case fileExists("/etc/arch-release"):
		return "/etc/ca-certificates/trust-source/anchors", name + ".crt", "trust extract-compat", nil
	case fileExists("/etc/redhat-release"):
		return "/etc/pki/ca-trust/source/anchors", name + ".pem", "update-ca-trust extract", nil
	default:
		return "", "", "", errors.New("distribuição não reconhecida; instale o certificado manualmente no trust store")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
