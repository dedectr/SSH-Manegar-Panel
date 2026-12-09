package main

import (
	"PanelSSH/api"
	"PanelSSH/api/models"
	tlls "PanelSSH/tls"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	router := gin.Default()
	filesCert := &models.Certfiles{
		Key:  "key.pem",
		Cert: "cert.pem",
	}

	if err := ensureCertificates(filesCert); err != nil {
		log.Fatalf("Erro ao preparar os certificados TLS: %v", err)
	}

	// Frontend: entrega a página e os arquivos estáticos.
	router.StaticFile("/", "./frontend/index.html")
	router.Static("/css", "./frontend/css")
	router.Static("/js", "./frontend/js")

	// API: POST /cmd
	api.Rotas(router)

	fmt.Println("PanelSSH rodando em https://localhost:9071/")
	if err := router.RunTLS(":9071", filesCert.Cert, filesCert.Key); err != nil {
		fmt.Println("Erro ao iniciar o servidor:", err)
	}
}

// ensureCertificates gera o par cert/key apenas quando algum dos dois falta.
func ensureCertificates(files *models.Certfiles) error {
	certMissing, err := fileMissing(files.Cert)
	if err != nil {
		return err
	}

	keyMissing, err := fileMissing(files.Key)
	if err != nil {
		return err
	}

	// Cert e chave sao um par: se qualquer um faltar, regenera os dois.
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
