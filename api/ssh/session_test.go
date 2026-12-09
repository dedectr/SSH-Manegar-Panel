package ssh

import (
	"errors"
	"strings"
	"testing"
	"time"

	xssh "golang.org/x/crypto/ssh"
)

// servidorDeSessao sobe o sshd de teste (com shell real) e devolve o alvo.
func servidorDeSessao(t *testing.T) Target {
	t.Helper()

	port, hostKey := startTestSSHServer(t, func(xssh.PublicKey) bool { return false })
	preparaHome(t, hostKey, port)

	return Target{
		User:     "teste",
		Host:     "localhost",
		Port:     port,
		Password: "senha-certa",
	}
}

func executar(t *testing.T, m *Manager, alvo Target, comando, esperado string) {
	t.Helper()

	resultado, err := m.Execute(alvo, comando)
	if err != nil {
		t.Fatalf("Execute(%q) falhou: %v", comando, err)
	}
	if resultado.Output != esperado {
		t.Fatalf("Execute(%q) = %q, esperava %q", comando, resultado.Output, esperado)
	}
}

// O ponto central da mudança: o diretório atual sobrevive entre comandos.
func TestSessaoMantemDiretorio(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(5*time.Second, time.Minute)
	t.Cleanup(m.CloseAll)

	executar(t, m, alvo, "cd /tmp", "")
	executar(t, m, alvo, "pwd", "/tmp\n")

	// A sessão é a mesma: só existe uma aberta.
	if n := m.Sessions(); n != 1 {
		t.Fatalf("Sessions() = %d, esperava 1", n)
	}
}

func TestSessaoMantemVariaveis(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(5*time.Second, time.Minute)
	t.Cleanup(m.CloseAll)

	executar(t, m, alvo, "MARCA=panelssh42", "")
	executar(t, m, alvo, "echo \"$MARCA\"", "panelssh42\n")
}

func TestSessaoDevolveCodigoDeSaida(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(5*time.Second, time.Minute)
	t.Cleanup(m.CloseAll)

	resultado, err := m.Execute(alvo, "sh -c 'exit 7'")
	if err != nil {
		t.Fatalf("Execute() falhou: %v", err)
	}
	if resultado.ExitCode != 7 {
		t.Fatalf("ExitCode = %d, esperava 7", resultado.ExitCode)
	}

	// A shell continua viva depois de um comando que falha.
	executar(t, m, alvo, "echo vivo", "vivo\n")
}

func TestSessaoJuntaStderr(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(5*time.Second, time.Minute)
	t.Cleanup(m.CloseAll)

	resultado, err := m.Execute(alvo, "echo problema >&2")
	if err != nil {
		t.Fatalf("Execute() falhou: %v", err)
	}
	if resultado.Output != "problema\n" {
		t.Fatalf("Output = %q, esperava %q", resultado.Output, "problema\n")
	}
}

// Saída sem newline final não pode confundir a detecção do marcador.
func TestSessaoSemNewlineFinal(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(5*time.Second, time.Minute)
	t.Cleanup(m.CloseAll)

	resultado, err := m.Execute(alvo, "printf 'sem quinta'")
	if err != nil {
		t.Fatalf("Execute() falhou: %v", err)
	}
	if resultado.Output != "sem quinta" {
		t.Fatalf("Output = %q, esperava %q", resultado.Output, "sem quinta")
	}
}

func TestTimeoutEncerraSessao(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(200*time.Millisecond, time.Minute)
	t.Cleanup(m.CloseAll)

	_, err := m.Execute(alvo, "sleep 5")
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Execute() erro = %v, esperava ErrTimeout", err)
	}

	// Depois do timeout, o próximo comando abre uma sessão nova e funciona.
	resultado, err := m.Execute(alvo, "echo renascido")
	if err != nil {
		t.Fatalf("Execute() após timeout falhou: %v", err)
	}
	if resultado.Output != "renascido\n" {
		t.Fatalf("Output = %q, esperava %q", resultado.Output, "renascido\n")
	}
}

func TestCloseEncerraSessaoDoAlvo(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(5*time.Second, time.Minute)
	t.Cleanup(m.CloseAll)

	executar(t, m, alvo, "cd /tmp", "")
	m.Close(alvo)

	if n := m.Sessions(); n != 0 {
		t.Fatalf("Sessions() = %d após Close, esperava 0", n)
	}

	// Encerrar é seguro mesmo sem sessão aberta.
	m.Close(alvo)

	// E o próximo comando recria a sessão, já no diretório inicial.
	executar(t, m, alvo, "pwd", "/\n")
}

func TestSessaoComComandoMultilinha(t *testing.T) {
	alvo := servidorDeSessao(t)
	m := NewManager(5*time.Second, time.Minute)
	t.Cleanup(m.CloseAll)

	resultado, err := m.Execute(alvo, "for i in 1 2 3; do\n  echo \"linha $i\"\ndone")
	if err != nil {
		t.Fatalf("Execute() falhou: %v", err)
	}
	if strings.Count(resultado.Output, "linha") != 3 {
		t.Fatalf("Output = %q, esperava 3 linhas", resultado.Output)
	}
}
