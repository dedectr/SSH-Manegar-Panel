package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dedectr/SSH-Manegar-Panel/api"
	"github.com/dedectr/SSH-Manegar-Panel/api/models"
	tlls "github.com/dedectr/SSH-Manegar-Panel/tls"

	"github.com/gin-gonic/gin"
)

// version é injetada no build: -ldflags "-X main.version=v1.2.3".
var version = "dev"

// O frontend viaja dentro do binário, então `go install` funciona em qualquer
// diretório — não depende do CWD nem de arquivos soltos ao lado do executável.
//
//go:embed all:frontend
var frontendFS embed.FS

func main() {
	trustSystem := flag.Bool("trust", false, "instala o certificado local no trust store do sistema (precisa de root) e sai")
	trustChrome := flag.Bool("trust-chrome", false, "instala o certificado local no Chrome/Chromium do usuário e sai")
	showVersion := flag.Bool("version", false, "mostra a versão e sai")
	certDirFlag := flag.String("cert-dir", "", "diretório dos certificados TLS (padrão: PANELSSH_HOME ou ~/.config/panelssh)")
	portFlag := flag.String("port", "9071", "porta de escuta do painel (ex.: 9071 ou :9071)")
	cmdTimeout := flag.Duration("cmd-timeout", 60*time.Second, "tempo máximo por comando")
	sessionIdle := flag.Duration("session-idle", 10*time.Minute, "inatividade até encerrar a sessão SSH")
	flag.Parse()

	if *showVersion {
		fmt.Println("PanelSSH", version)
		return
	}

	// Release: desliga o modo debug e os avisos de desenvolvimento do Gin.
	gin.SetMode(gin.ReleaseMode)

	filesCert, err := certFiles(*certDirFlag)
	if err != nil {
		log.Fatalf("Erro ao resolver o diretório de certificados: %v", err)
	}

	if err := ensureCertificates(filesCert); err != nil {
		log.Fatalf("Erro ao preparar os certificados TLS: %v", err)
	}

	if *trustSystem {
		if err := tlls.InstallSystemTrust(filesCert.Cert, tlls.LocalCertName); err != nil {
			log.Fatalf("Erro ao instalar no trust store do sistema: %v", err)
		}
		log.Println("Certificado instalado no trust store do sistema. curl e browsers que usam a base do sistema já aceitam localhost.")
		return
	}

	if *trustChrome {
		if err := tlls.InstallChromeTrust(filesCert.Cert, tlls.LocalCertName); err != nil {
			log.Fatalf("Erro ao instalar no Chrome/Chromium: %v", err)
		}
		log.Println("Certificado instalado no Chrome/Chromium. Reinicie o navegador para valer.")
		return
	}

	router := gin.Default()
	// Não confia em X-Forwarded-For de qualquer origem.
	if err := router.SetTrustedProxies(nil); err != nil {
		log.Fatalf("Erro ao configurar proxies confiáveis: %v", err)
	}

	web, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		log.Fatalf("Erro ao carregar o frontend embutido: %v", err)
	}

	// O frontend é servido como fallback: as rotas registradas (/cmd, /session,
	// /ws) têm prioridade. Isso evita o conflito do catch-all do StaticFS com
	// rotas como /ws.
	arquivos := http.FileServer(http.FS(web))
	router.NoRoute(func(ctx *gin.Context) {
		if ctx.Request.Method != http.MethodGet && ctx.Request.Method != http.MethodHead {
			ctx.AbortWithStatus(http.StatusNotFound)
			return
		}
		arquivos.ServeHTTP(ctx.Writer, ctx.Request)
	})

	// API: POST /cmd e DELETE /session
	api.Rotas(router, *cmdTimeout, *sessionIdle)

	if !tlls.SystemTrusted(filesCert.Cert) {
		log.Println("Aviso:", tlls.TrustHint(filesCert.Cert))
	}

	address := *portFlag
	if !strings.HasPrefix(address, ":") {
		address = ":" + address
	}

	log.Printf("PanelSSH %s rodando em https://localhost%s/", version, address)
	if err := router.RunTLS(address, filesCert.Cert, filesCert.Key); err != nil {
		log.Fatalf("Erro ao iniciar o servidor: %v", err)
	}
}

const (
	certFileName = "cert.pem"
	keyFileName  = "key.pem"
)

// certFiles resolve o diretório de certificados e devolve os caminhos absolutos.
func certFiles(override string) (*models.Certfiles, error) {
	dir, err := resolveCertDir(override)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("criando %s: %w", dir, err)
	}

	return &models.Certfiles{
		Cert: filepath.Join(dir, certFileName),
		Key:  filepath.Join(dir, keyFileName),
	}, nil
}

// resolveCertDir usa, nesta ordem: -cert-dir, PANELSSH_HOME e o diretório de
// configuração do usuário (no Linux, ~/.config/panelssh).
func resolveCertDir(override string) (string, error) {
	if override != "" {
		return filepath.Abs(override)
	}

	if env := os.Getenv("PANELSSH_HOME"); env != "" {
		return filepath.Abs(env)
	}

	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("descobrindo o diretório de configuração: %w", err)
	}

	return filepath.Join(base, "panelssh"), nil
}

// ensureCertificates gera o par cert/key apenas quando algum dos dois falta.
func ensureCertificates(files *models.Certfiles) error {
	if err := migrateLegacyCertificates(files); err != nil {
		return err
	}

	certMissing, err := fileMissing(files.Cert)
	if err != nil {
		return err
	}

	keyMissing, err := fileMissing(files.Key)
	if err != nil {
		return err
	}

	// Cert e chave são um par: se qualquer um faltar, regenera os dois.
	if !certMissing && !keyMissing {
		return nil
	}

	log.Println("Certificado TLS ausente, gerando um novo par...")
	if err := tlls.GenerateCertificate(files.Cert, files.Key); err != nil {
		return err
	}

	log.Println("Certificado TLS gerado com sucesso")
	return nil
}

func fileMissing(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	return false, fmt.Errorf("verificando %s: %w", path, err)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// migrateLegacyCertificates copia o par criado por versões antigas na raiz do
// repositório para o diretório de configuração. Copiar (em vez de mover)
// preserva a confiança já registrada no certificado e evita perda de arquivo.
func migrateLegacyCertificates(files *models.Certfiles) error {
	if files.Cert == certFileName && files.Key == keyFileName {
		return nil
	}
	if fileExists(files.Cert) || fileExists(files.Key) {
		return nil
	}
	if !fileExists(certFileName) || !fileExists(keyFileName) {
		return nil
	}

	if err := copyFile(certFileName, files.Cert, 0o644); err != nil {
		return err
	}
	if err := copyFile(keyFileName, files.Key, 0o600); err != nil {
		return err
	}

	log.Printf("Certificados antigos copiados de ./ para %s", filepath.Dir(files.Cert))
	return nil
}

func copyFile(src, dst string, perm os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("lendo %s: %w", src, err)
	}
	if err := os.WriteFile(dst, data, perm); err != nil {
		return fmt.Errorf("gravando %s: %w", dst, err)
	}
	return nil
}
