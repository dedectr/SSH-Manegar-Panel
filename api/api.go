package api

import (
	"github.com/dedectr/SSH-Manegar-Panel/api/models"
	"github.com/dedectr/SSH-Manegar-Panel/api/ssh"
	"net/http"

	"github.com/gin-gonic/gin"
)

func Rotas(router *gin.Engine) {
	router.POST("/cmd", func(ctx *gin.Context) {
		srv := models.SSH{}

		err := ctx.ShouldBindJSON(&srv)

		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{
				"error": "JSON inválido",
				"json":  "user,ip,password,porta,COMMAND",
			})
			return
		}

		sshN := ssh.NewsshConfigRequest(srv.User, srv.IP, srv.Password, srv.Porta)
		conn, err := sshN.ConnSSH()
		if err != nil {
			ctx.JSON(http.StatusGatewayTimeout, gin.H{
				"error": "Falha ao conectar: verifique credenciais, chave SSH e known_hosts",
			})
			return
		}
		session, err := sshN.NewSessionSSH(conn)
		if err != nil {
			ctx.JSON(http.StatusBadGateway, gin.H{
				"error": "Falha em Criar uma session",
			})
			return
		}

		excute, err := sshN.Execute(session, srv.COMMAND)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{
				"error": "Falha em executar o comando",
			})
			return
		}
		ctx.JSON(http.StatusOK, gin.H{
			"message": "OK",
			"COMMAND": excute,
		})
	})
}
