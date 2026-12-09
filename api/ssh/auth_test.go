package ssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	xssh "golang.org/x/crypto/ssh"
)

// newTestKey grava uma chave ed25519 em disco e devolve o caminho.
func newTestKey(t *testing.T, dir, name, passphrase string) string {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerando chave: %v", err)
	}

	var block *pem.Block
	if passphrase == "" {
		block, err = xssh.MarshalPrivateKey(privateKey, "")
	} else {
		block, err = xssh.MarshalPrivateKeyWithPassphrase(privateKey, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatalf("serializando chave: %v", err)
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatalf("gravando chave: %v", err)
	}

	return path
}

// semAgent isola o teste de um ssh-agent real.
func semAgent(t *testing.T) {
	t.Helper()
	t.Setenv("SSH_AUTH_SOCK", "")
}

func TestKeyFilesEncontraChavePadrao(t *testing.T) {
	semAgent(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PANELSSH_SSH_KEY", "")
	t.Setenv("USERPROFILE", home) // Windows

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	want := newTestKey(t, sshDir, "id_ed25519", "")

	got := keyFiles()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("keyFiles() = %v, esperava [%s]", got, want)
	}
}

func TestKeyFilesRespeitaVariavelDeAmbiente(t *testing.T) {
	semAgent(t)
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())

	existente := newTestKey(t, dir, "minha_chave", "")
	inexistente := filepath.Join(dir, "nao_existe")

	t.Setenv("PANELSSH_SSH_KEY", existente+string(os.PathListSeparator)+inexistente)

	got := keyFiles()
	if len(got) != 1 || got[0] != existente {
		t.Fatalf("keyFiles() = %v, esperava apenas [%s]", got, existente)
	}
}

func TestKeyAuthSemPassphrase(t *testing.T) {
	dir := t.TempDir()
	path := newTestKey(t, dir, "id_ed25519", "")

	method, err := keyAuth(path, "")
	if err != nil {
		t.Fatalf("keyAuth() inesperado: %v", err)
	}
	if method == nil {
		t.Fatal("keyAuth() devolveu método nulo")
	}
}

func TestKeyAuthComPassphrase(t *testing.T) {
	dir := t.TempDir()
	path := newTestKey(t, dir, "id_ed25519", "segredo")

	if _, err := keyAuth(path, ""); err == nil {
		t.Fatal("keyAuth() deveria falhar sem passphrase")
	}

	if _, err := keyAuth(path, "errada"); err == nil {
		t.Fatal("keyAuth() deveria falhar com passphrase errada")
	}

	if _, err := keyAuth(path, "segredo"); err != nil {
		t.Fatalf("keyAuth() com passphrase correta falhou: %v", err)
	}
}

func TestAuthMethodsSemNadaDisponivel(t *testing.T) {
	semAgent(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PANELSSH_SSH_KEY", "")

	client := NewsshConfigRequest("user", "127.0.0.1", "", 22)
	if _, cleanup, err := client.authMethods(); err == nil {
		if cleanup != nil {
			cleanup()
		}
		t.Fatal("authMethods() deveria falhar sem chave, sem agent e sem senha")
	}
}

func TestAuthMethodsComSenha(t *testing.T) {
	semAgent(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PANELSSH_SSH_KEY", "")

	client := NewsshConfigRequest("user", "127.0.0.1", "senha", 22)
	methods, cleanup, err := client.authMethods()
	if err != nil {
		t.Fatalf("authMethods() inesperado: %v", err)
	}
	if cleanup != nil {
		cleanup()
	}
	if len(methods) != 1 {
		t.Fatalf("authMethods() = %d métodos, esperava 1", len(methods))
	}
}

func TestAuthMethodsUsaChaveSemSenha(t *testing.T) {
	semAgent(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PANELSSH_SSH_KEY", "")

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	newTestKey(t, sshDir, "id_ed25519", "")

	client := NewsshConfigRequest("user", "127.0.0.1", "", 22)
	methods, cleanup, err := client.authMethods()
	if err != nil {
		t.Fatalf("authMethods() inesperado: %v", err)
	}
	if cleanup != nil {
		cleanup()
	}
	if len(methods) != 1 {
		t.Fatalf("authMethods() = %d métodos, esperava 1 (chave)", len(methods))
	}
}
