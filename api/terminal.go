package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dedectr/SSH-Manegar-Panel/api/ssh"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	wsWriteTimeout = 10 * time.Second
	wsReadTimeout  = 90 * time.Second
	wsPingInterval = 25 * time.Second
	wsMaxMessage   = 1 << 20 // 1 MiB por frame de entrada
)

// terminalInit é a primeira mensagem do navegador ao abrir /ws.
type terminalInit struct {
	User     string `json:"user"`
	IP       string `json:"ip"`
	Porta    int    `json:"porta"`
	Password string `json:"password"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
}

// terminalControl são os frames de texto trocados durante a sessão.
type terminalControl struct {
	Type string `json:"type"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	// Aceita apenas a mesma origem da página; clientes sem Origin (curl, CLI)
	// continuam permitidos.
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return u.Host == r.Host
	},
}

// wsWriter serializa as escritas no socket (gorilla permite um escritor por vez,
// exceto WriteControl).
type wsWriter struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (w *wsWriter) json(v any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	return w.conn.WriteJSON(v)
}

func (w *wsWriter) binary(p []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	return w.conn.WriteMessage(websocket.BinaryMessage, p)
}

// TerminalWS abre um terminal interativo: o navegador envia os dados de conexão
// na primeira mensagem e depois tráfego binário (teclas e saída). Mensagens de
// texto carregam controle, como redimensionamento.
func TerminalWS(ctx *gin.Context) {
	conn, err := wsUpgrader.Upgrade(ctx.Writer, ctx.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	conn.SetReadLimit(wsMaxMessage)
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))

	var init terminalInit
	if err := conn.ReadJSON(&init); err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "error": "envie primeiro os dados de conexão"})
		return
	}

	if strings.TrimSpace(init.User) == "" || strings.TrimSpace(init.IP) == "" {
		_ = conn.WriteJSON(gin.H{"type": "error", "error": "informe usuário e host"})
		return
	}
	if init.Porta <= 0 || init.Porta > 65535 {
		init.Porta = 22
	}

	alvo := ssh.Target{
		User:     strings.TrimSpace(init.User),
		Host:     strings.TrimSpace(init.IP),
		Port:     init.Porta,
		Password: init.Password,
	}

	term, err := ssh.NewTerminal(alvo, init.Cols, init.Rows)
	if err != nil {
		log.Printf("Terminal %s: %v", alvo, err)

		msg := "Falha na sessão SSH"
		if errors.Is(err, ssh.ErrConnect) {
			msg = "Falha ao conectar: verifique credenciais, chave SSH e known_hosts"
		} else {
			msg = err.Error()
		}

		_ = conn.WriteJSON(gin.H{"type": "error", "error": msg})
		return
	}
	defer term.Close()

	_ = conn.SetReadDeadline(time.Time{})
	w := &wsWriter{conn: conn}

	if err := w.json(gin.H{
		"type": "ready",
		"user": alvo.User,
		"host": alvo.Host,
		"port": alvo.Port,
	}); err != nil {
		return
	}

	// Terminal remoto -> navegador.
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, readErr := term.Read(buf)
			if n > 0 {
				if err := w.binary(buf[:n]); err != nil {
					return
				}
			}
			if readErr != nil {
				_ = w.json(gin.H{"type": "exit"})
				_ = conn.WriteControl(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
					time.Now().Add(time.Second),
				)
				return
			}
		}
	}()

	// Keepalive: o navegador responde pong automaticamente.
	stopPing := make(chan struct{})
	go func() {
		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					return
				}
			case <-stopPing:
				return
			}
		}
	}()
	defer close(stopPing)

	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
	})
	_ = conn.SetReadDeadline(time.Now().Add(wsReadTimeout))

	for {
		messageType, data, readErr := conn.ReadMessage()
		if readErr != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(wsReadTimeout))

		switch messageType {
		case websocket.BinaryMessage:
			if _, err := term.Write(data); err != nil {
				return
			}
		case websocket.TextMessage:
			var ctrl terminalControl
			if json.Unmarshal(data, &ctrl) == nil && ctrl.Type == "resize" {
				_ = term.Resize(ctrl.Cols, ctrl.Rows)
			}
		}
	}
}
