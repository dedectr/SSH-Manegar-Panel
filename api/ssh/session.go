package ssh

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

var (
	// ErrConnect indica falha ao abrir a conexão SSH (rede, auth ou host key).
	ErrConnect = errors.New("falha ao conectar")
	// ErrTimeout indica que o comando excedeu o tempo limite.
	ErrTimeout = errors.New("tempo esgotado")
	// ErrSessionDead indica que a shell remota caiu antes de receber o comando;
	// nesse caso é seguro abrir outra sessão e repetir.
	ErrSessionDead = errors.New("sessão SSH caiu")
)

// Target identifica uma sessão remota.
type Target struct {
	User     string
	Host     string
	Port     int
	Password string
}

func (t Target) key() string {
	return fmt.Sprintf("%s@%s:%d", t.User, t.Host, t.Port)
}

// String permite registrar o alvo em logs.
func (t Target) String() string { return t.key() }

// Result é a saída de um comando executado dentro da sessão.
type Result struct {
	Output   string
	ExitCode int
}

// shellSession mantém uma shell viva no servidor remoto. As requisições são
// serializadas por sessão, então duas abas no mesmo host entram em fila.
type shellSession struct {
	client *ssh.Client
	sess   *ssh.Session
	stdin  io.WriteCloser
	reader *bufio.Reader

	mu      sync.Mutex
	lastUse time.Time
	closed  bool
}

// newShellSession conecta e abre uma shell /bin/sh não interativa.
func newShellSession(t Target) (*shellSession, error) {
	req := NewsshConfigRequest(t.User, t.Host, t.Password, t.Port)
	client, err := req.ConnSSH()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnect, err)
	}

	sess, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("abrindo sessão SSH: %w", err)
	}

	stdin, err := sess.StdinPipe()
	if err != nil {
		sess.Close()
		client.Close()
		return nil, fmt.Errorf("abrindo stdin: %w", err)
	}

	stdout, err := sess.StdoutPipe()
	if err != nil {
		sess.Close()
		client.Close()
		return nil, fmt.Errorf("abrindo stdout: %w", err)
	}

	// O stderr dos comandos é redirecionado para o stdout dentro da shell.
	sess.Stderr = io.Discard

	// Shell() usa o shell de login do usuário remoto (sem PTY).
	if err := sess.Shell(); err != nil {
		sess.Close()
		client.Close()
		return nil, fmt.Errorf("iniciando shell remota: %w", err)
	}

	sessao := &shellSession{
		client:  client,
		sess:    sess,
		stdin:   stdin,
		reader:  bufio.NewReader(stdout),
		lastUse: time.Now(),
	}

	// Primeira troca: une stderr ao stdout e descarta banner/motd que o sshd
	// tenha impresso antes do primeiro comando.
	if _, err := sessao.exchange("exec 2>&1", 10*time.Second); err != nil {
		sessao.close()
		return nil, fmt.Errorf("preparando shell remota: %w", err)
	}

	return sessao, nil
}

// run executa o comando na shell viva e devolve saída e código de saída.
func (s *shellSession) run(command string, timeout time.Duration) (Result, error) {
	if s.closed {
		return Result{}, fmt.Errorf("%w: sessão encerrada", ErrSessionDead)
	}
	return s.exchange(command, timeout)
}

// exchange envia o script e lê tudo até o marcador, que traz o código de saída.
// O comando é enviado como está (sem agrupamento), então comandos multilinha,
// pipes e redirecionamentos funcionam; o stderr já foi unido ao stdout com
// "exec 2>&1" na abertura da sessão.
func (s *shellSession) exchange(script string, timeout time.Duration) (Result, error) {
	marker, err := newMarker()
	if err != nil {
		return Result{}, err
	}

	payload := script + "\nprintf '" + marker + "%s\\n' \"$?\"\n"
	if _, err := io.WriteString(s.stdin, payload); err != nil {
		s.close()
		return Result{}, fmt.Errorf("%w: enviando comando: %v", ErrSessionDead, err)
	}

	type leitura struct {
		out  string
		code int
		err  error
	}
	done := make(chan leitura, 1)

	go func() {
		var buf strings.Builder
		for {
			line, readErr := s.reader.ReadString('\n')
			if readErr != nil {
				done <- leitura{err: readErr}
				return
			}

			if idx := strings.Index(line, marker); idx >= 0 {
				buf.WriteString(line[:idx])
				code, convErr := strconv.Atoi(strings.TrimSpace(line[idx+len(marker):]))
				if convErr != nil {
					done <- leitura{err: fmt.Errorf("lendo código de saída: %w", convErr)}
					return
				}
				done <- leitura{out: buf.String(), code: code}
				return
			}

			buf.WriteString(line)
		}
	}()

	select {
	case r := <-done:
		if r.err != nil {
			s.close()
			return Result{}, fmt.Errorf("lendo saída: %w", r.err)
		}
		s.lastUse = time.Now()
		return Result{Output: r.out, ExitCode: r.code}, nil
	case <-time.After(timeout):
		// Comando travado (provavelmente esperando stdin): encerra a sessão.
		s.close()
		return Result{}, fmt.Errorf("%w: o comando passou de %s", ErrTimeout, timeout)
	}
}

func (s *shellSession) close() {
	if s.closed {
		return
	}
	s.closed = true
	s.stdin.Close()
	s.sess.Close()
	s.client.Close()
}

func newMarker() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("gerando marcador: %w", err)
	}
	return "__PANELSSH_" + hex.EncodeToString(buf) + "__", nil
}

// holder serializa o acesso a uma sessão de um alvo.
type holder struct {
	mu   sync.Mutex
	sess *shellSession
}

// Manager guarda uma sessão por usuário/host/porta e reaproveita entre comandos.
type Manager struct {
	mu      sync.Mutex
	items   map[string]*holder
	timeout time.Duration
	idle    time.Duration
}

// NewManager cria o gerenciador com timeout por comando e expiração por
// inatividade.
func NewManager(cmdTimeout, idleTimeout time.Duration) *Manager {
	if cmdTimeout <= 0 {
		cmdTimeout = 60 * time.Second
	}
	if idleTimeout <= 0 {
		idleTimeout = 10 * time.Minute
	}

	return &Manager{
		items:   make(map[string]*holder),
		timeout: cmdTimeout,
		idle:    idleTimeout,
	}
}

// Execute roda o comando na sessão persistente do alvo, criando-a se preciso.
func (m *Manager) Execute(t Target, command string) (Result, error) {
	h := m.holder(t.key())

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.sess != nil && (h.sess.closed || time.Since(h.sess.lastUse) > m.idle) {
		h.sess.close()
		h.sess = nil
	}

	// Até duas tentativas: se a shell tiver caído por inatividade do servidor,
	// a primeira escrita falha e a segunda abre uma sessão nova. Uma sessão que
	// já recebeu o comando nunca é repetida, para não duplicar efeitos.
	for attempt := 0; attempt < 2; attempt++ {
		if h.sess == nil {
			sess, err := newShellSession(t)
			if err != nil {
				return Result{}, err
			}
			h.sess = sess
		}

		resultado, err := h.sess.run(command, m.timeout)
		if err == nil {
			return resultado, nil
		}

		if attempt == 0 && errors.Is(err, ErrSessionDead) {
			h.sess.close()
			h.sess = nil
			continue
		}

		return Result{}, err
	}

	return Result{}, ErrSessionDead
}

// Close encerra a sessão do alvo, se existir.
func (m *Manager) Close(t Target) {
	key := t.key()

	m.mu.Lock()
	h := m.items[key]
	delete(m.items, key)
	m.mu.Unlock()

	if h == nil {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sess != nil {
		h.sess.close()
		h.sess = nil
	}
}

// CloseAll encerra todas as sessões.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	items := m.items
	m.items = make(map[string]*holder)
	m.mu.Unlock()

	for _, h := range items {
		h.mu.Lock()
		if h.sess != nil {
			h.sess.close()
			h.sess = nil
		}
		h.mu.Unlock()
	}
}

// Sessions informa quantas sessões estão abertas (útil para logs e testes).
func (m *Manager) Sessions() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.items)
}

func (m *Manager) holder(key string) *holder {
	m.mu.Lock()
	defer m.mu.Unlock()

	h := m.items[key]
	if h == nil {
		h = &holder{}
		m.items[key] = h
	}
	return h
}
