package ssh

import (
	"strings"
	"testing"
	"time"
)

// lerAte acumula a saída do terminal até conter o texto esperado.
func lerAte(t *testing.T, term *Terminal, esperado string, timeout time.Duration) string {
	t.Helper()

	type leitura struct {
		texto string
		err   error
	}
	ch := make(chan leitura, 16)

	go func() {
		buf := make([]byte, 2048)
		for {
			n, err := term.Read(buf)
			if n > 0 {
				ch <- leitura{texto: string(buf[:n])}
			}
			if err != nil {
				ch <- leitura{err: err}
				return
			}
		}
	}()

	var acumulado strings.Builder
	limite := time.After(timeout)

	for {
		select {
		case l := <-ch:
			if l.err != nil {
				t.Fatalf("leitura terminou antes do esperado: %v (recebido %q)", l.err, acumulado.String())
			}
			acumulado.WriteString(l.texto)
			if strings.Contains(acumulado.String(), esperado) {
				return acumulado.String()
			}
		case <-limite:
			t.Fatalf("timeout esperando %q; recebido %q", esperado, acumulado.String())
		}
	}
}

func TestTerminalInterativo(t *testing.T) {
	alvo := servidorDeSessao(t)

	term, err := NewTerminal(alvo, 80, 24)
	if err != nil {
		t.Fatalf("NewTerminal() falhou: %v", err)
	}
	defer term.Close()

	if _, err := term.Write([]byte("echo ola\n")); err != nil {
		t.Fatalf("Write() falhou: %v", err)
	}

	saida := lerAte(t, term, "ola", 5*time.Second)
	if !strings.Contains(saida, "ola") {
		t.Fatalf("saída = %q, esperava conter %q", saida, "ola")
	}

	if err := term.Resize(100, 30); err != nil {
		t.Fatalf("Resize() falhou: %v", err)
	}
}

func TestTerminalCloseDesbloqueiaLeitura(t *testing.T) {
	alvo := servidorDeSessao(t)

	term, err := NewTerminal(alvo, 80, 24)
	if err != nil {
		t.Fatalf("NewTerminal() falhou: %v", err)
	}

	term.Close()

	select {
	case <-term.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("Done() não fechou após Close()")
	}

	if _, err := term.Write([]byte("x")); err == nil {
		t.Fatal("Write() deveria falhar com o terminal fechado")
	}
}
