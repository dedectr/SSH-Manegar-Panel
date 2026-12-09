package main

import (
	"PanelSSH/api"
	"PanelSSH/api/models"
	tlls "PanelSSH/tls"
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

	_, err := os.Stat(filesCert.Cert)
	_, err2 := os.Stat(filesCert.Key)
	if os.IsNotExist(err) && os.IsNotExist(err2) {
		tlls.GenerateCertificate()
		log.Println("GenerateCertificate: 200")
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
