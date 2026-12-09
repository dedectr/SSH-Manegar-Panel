package main

import (
	"PanelSSH/api"
	"fmt"

	"github.com/gin-gonic/gin"
)

func main() {
	router := gin.Default()

	// Frontend: entrega a página e os arquivos estáticos.
	router.StaticFile("/", "./frontend/index.html")
	router.Static("/css", "./frontend/css")
	router.Static("/js", "./frontend/js")

	// API: POST /cmd
	api.Rotas(router)

	fmt.Println("PanelSSH rodando em http://localhost:9071/")
	if err := router.Run(":9071"); err != nil {
		fmt.Println("Erro ao iniciar o servidor:", err)
	}
}
