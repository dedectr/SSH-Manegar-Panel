package api

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/dedectr/SSH-Manegar-Panel/api/models"
	"github.com/dedectr/SSH-Manegar-Panel/api/ssh"

	"github.com/gin-gonic/gin"
)

// Rotas registra os endpoints HTTP. As sessões SSH são mantidas entre
// comandos pelo mesmo usuário/host/porta.
func Rotas(router *gin.Engine, cmdTimeout, sessionIdle time.Duration) {
	sessoes := ssh.NewManager(cmdTimeout, sessionIdle)

	// Terminal interativo (PTY) via WebSocket.
	router.GET("/ws", TerminalWS)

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

		if strings.TrimSpace(srv.COMMAND) == "" {
			ctx.JSON(http.StatusBadRequest, gin.H{
				"error": "comando vazio",
			})
			return
		}

		alvo := ssh.Target{
			User:     srv.User,
			Host:     srv.IP,
			Port:     srv.Porta,
			Password: srv.Password,
		}

		resultado, err := sessoes.Execute(alvo, srv.COMMAND)
		if err != nil {
			log.Printf("Falha em %s: %v", alvo, err)

			switch {
			case errors.Is(err, ssh.ErrTimeout):
				ctx.JSON(http.StatusGatewayTimeout, gin.H{
					"error": "Comando excedeu o tempo limite; a sessão foi encerrada",
				})
			case errors.Is(err, ssh.ErrConnect):
				ctx.JSON(http.StatusGatewayTimeout, gin.H{
					"error": "Falha ao conectar: verifique credenciais, chave SSH e known_hosts",
				})
			default:
				ctx.JSON(http.StatusBadGateway, gin.H{
					"error": "Falha na sessão SSH",
				})
			}
			return
		}

		ctx.JSON(http.StatusOK, gin.H{
			"message":   "OK",
			"COMMAND":   resultado.Output,
			"exit_code": resultado.ExitCode,
		})
	})

	// Encerra a shell persistente do alvo (o próximo comando cria outra).
	router.DELETE("/session", func(ctx *gin.Context) {
		srv := models.SSH{}

		if err := ctx.ShouldBindJSON(&srv); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{
				"error": "JSON inválido",
				"json":  "user,ip,porta",
			})
			return
		}

		sessoes.Close(ssh.Target{
			User: srv.User,
			Host: srv.IP,
			Port: srv.Porta,
		})

		ctx.JSON(http.StatusOK, gin.H{
			"message": "sessão encerrada",
		})
	})
}
