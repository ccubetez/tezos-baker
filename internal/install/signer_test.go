package install

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSignerPins(t *testing.T) {
	for _, platform := range []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"} {
		p := signerPin(platform)
		if p.size == 0 || len(p.sha) != 64 {
			t.Errorf("%s: нет данных для проверки", platform)
		}
	}
	if signerPin("other") != (pin{}) {
		t.Fatal("неизвестная платформа")
	}
}

func TestVerifySigner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "octez-signer")
	p := pin{size: 3, sha: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}
	if verifySigner(path, p) {
		t.Fatal("файл ещё не создан")
	}
	for _, test := range []struct {
		data string
		mode os.FileMode
		want bool
	}{
		{"abc", 0700, true},
		{"abc", 0755, true},
		{"xyz", 0700, false},
		{"abcd", 0700, false},
		{"abc", 0600, false},
		{"abc", 0720, false},
		{"abc", 0702, false},
		{"abc", 0700 | os.ModeSetuid, false},
	} {
		if err := os.WriteFile(path, []byte(test.data), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, test.mode); err != nil {
			t.Fatal(err)
		}
		if got := verifySigner(path, p); got != test.want {
			t.Errorf("%q, %v: получили %v", test.data, test.mode, got)
		}
		if VerifiedSigner(path) {
			t.Fatal("тестовый файл принят за подписант Octez")
		}
	}
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0777); err != nil {
		t.Fatal(err)
	}
	if verifySigner(path, p) {
		t.Fatal("папка с правом записи для других пользователей")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other")
	if err := os.Rename(path, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if verifySigner(path, p) || verifySigner(other, p) {
		t.Fatal("ссылка или неверное имя подписанта")
	}
}

func TestLiveVerifiedSigner(t *testing.T) {
	path := os.Getenv("OCTEZ_SIGNER_BIN")
	if path == "" {
		t.Skip("укажите полный путь к установленному octez-signer в OCTEZ_SIGNER_BIN")
	}
	if !VerifiedSigner(path) {
		t.Fatal("файл не прошёл проверку Octez Signer")
	}
}
