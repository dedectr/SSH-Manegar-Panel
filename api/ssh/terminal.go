package ssh

import (
	"fmt"
	"io"
	"sync"

	"golang.org/x/crypto/ssh"
)

// Terminal é uma shell interativa (com PTY) aberta em uma conexão própria.
// Diferente da shell persistente de Manager (que usa marcador e não tem TTY),
// esta aqui é um canal cru: tudo o que o servidor escreve vai para o navegador
// e tudo o que o usuário digita vai para o servidor.
type Terminal struct {
	client *ssh.Client
	sess   *ssh.Session
	stdin  io.WriteCloser
	out    *io.PipeReader
	outW   *io.PipeWriter

	writeMu   sync.Mutex
	closeOnce sync.Once
	done      chan struct{}
}

// NewTerminal conecta, pede um PTY e abre o shell de login do usuário remoto.
func NewTerminal(t Target, cols, rows int) (*Terminal, error) {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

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

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		sess.Close()
		client.Close()
		return nil, fmt.Errorf("solicitando PTY: %w", err)
	}

	stdin, err := sess.StdinPipe()
	if err != nil {
		sess.Close()
		client.Close()
		return nil, fmt.Errorf("abrindo stdin: %w", err)
	}

	// stdout e stderr vão para o mesmo pipe: o terminal do navegador é um só.
	out, outW := io.Pipe()
	sess.Stdout = outW
	sess.Stderr = outW

	if err := sess.Shell(); err != nil {
		out.CloseWithError(err)
		sess.Close()
		client.Close()
		return nil, fmt.Errorf("iniciando shell remota: %w", err)
	}

	term := &Terminal{
		client: client,
		sess:   sess,
		stdin:  stdin,
		out:    out,
		outW:   outW,
		done:   make(chan struct{}),
	}

	// Quando a sessão termina (exit, rede ou Close), o pipe fecha e a leitura
	// no navegador recebe EOF.
	go func() {
		_ = sess.Wait()
		outW.Close()
		close(term.done)
	}()

	return term, nil
}

// Read entrega a saída do terminal remoto.
func (t *Terminal) Read(p []byte) (int, error) {
	return t.out.Read(p)
}

// Write envia teclas/dados para o terminal remoto.
func (t *Terminal) Write(p []byte) (int, error) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	if t.closed() {
		return 0, io.ErrClosedPipe
	}
	return t.stdin.Write(p)
}

// Resize informa o novo tamanho da tela ao PTY remoto.
func (t *Terminal) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return t.sess.WindowChange(rows, cols)
}

// Done é fechado quando a sessão remota termina.
func (t *Terminal) Done() <-chan struct{} {
	return t.done
}

// Close encerra a sessão e libera a conexão. É seguro chamar mais de uma vez.
func (t *Terminal) Close() {
	t.closeOnce.Do(func() {
		t.writeMu.Lock()
		t.stdin.Close()
		t.writeMu.Unlock()

		// Desbloqueia leituras/escritas pendentes no pipe.
		t.out.CloseWithError(io.EOF)
		t.sess.Close()
		t.client.Close()
	})
}

func (t *Terminal) closed() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}
