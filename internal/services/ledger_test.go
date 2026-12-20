package services

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/octez"
)

// Фиктивная публичная пара и пример имени устройства из документации Tezos.
// Для проверки профиля не требуется USB, реальные ключи и подписи не нужны.
const testLedger = "ledger://masculine-pig-stupendous-dugong/ed25519/1h/0h"

var hardwareKey = account.LocalKey{State: "ready", Address: socketKey.Address, PublicKey: socketKey.Public}

func ledgerHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "Tezos Baker")
	if chain.Current().Name == "mainnet" {
		home = filepath.Join(home, "profiles", "mainnet")
	}
	return home
}

func TestLedgerStrictInputs(t *testing.T) {
	home := ledgerHome(t)
	for _, uri := range []string{
		"", "ledger://invalid/ed25519/1h/0h", "http://127.0.0.1:6732", "encrypted:key",
		testLedger + "/", testLedger + "?k=1", testLedger + "\n",
		strings.Replace(testLedger, "ed25519", "bip25519", 1),
		strings.Replace(testLedger, "1h", "0h", 1),
		strings.Replace(testLedger, "1h", "01h", 1),
		strings.Replace(testLedger, "1h", "101h", 1),
		strings.Replace(testLedger, "0h", "1h", 1),
		strings.Replace(testLedger, "1h", "1", 1),
	} {
		if PrepareLedger(home, hardwareKey, uri) == nil || LedgerMatches(home, hardwareKey, uri) {
			t.Fatalf("недопустимый URI %q", uri)
		}
	}
	for _, change := range []func(*account.LocalKey){
		func(k *account.LocalKey) { k.State = "none" },
		func(k *account.LocalKey) { k.Address = "../../escape" },
		func(k *account.LocalKey) { k.Address = "tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M" },
		func(k *account.LocalKey) { k.PublicKey = consensus.Public },
	} {
		k := hardwareKey
		change(&k)
		if PrepareLedger(home, k, testLedger) == nil {
			t.Fatal("принята неверная пара")
		}
	}
	if _, err := os.Lstat(home); !os.IsNotExist(err) {
		t.Fatal("недопустимый ввод изменил файлы")
	}
	if PrepareLedger(filepath.Join(home, "profiles", "mainnet"), hardwareKey, testLedger) == nil || PrepareLedger("relative", hardwareKey, testLedger) == nil {
		t.Fatal("неверная сеть или относительный путь")
	}
	if err := PrepareLedger(home, hardwareKey, strings.Replace(testLedger, "1h", "100h", 1)); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerPreservesProfilesAndJournal(t *testing.T) {
	home := ledgerHome(t)
	local := filepath.Join(home, "shadownet-signer")
	if os.MkdirAll(local, 0700) != nil || os.WriteFile(filepath.Join(local, "secret_keys"), []byte("existing"), 0600) != nil {
		t.Fatal("не удалось создать тестовый профиль")
	}
	if err := PrepareLedger(home, hardwareKey, testLedger); err != nil || !LedgerMatches(home, hardwareKey, testLedger) {
		t.Fatal(err)
	}
	wallet := filepath.Join(home, "shadownet-ledger", hardwareKey.Address)
	guard := filepath.Join(home, "guards")
	if os.Mkdir(guard, 0700) != nil || beginManagedJournal(guard, wallet, hardwareKey.Address) != nil {
		t.Fatal("журнал")
	}
	high := filepath.Join(wallet, "blocks_high_watermark")
	if os.WriteFile(high, []byte("[17]"), 0600) != nil || finishManagedJournal(guard, wallet, hardwareKey.Address) != nil {
		t.Fatal("запись журнала")
	}
	if PrepareLedger(home, hardwareKey, testLedger) != nil || PrepareLedger(home, hardwareKey, strings.Replace(testLedger, "1h", "2h", 1)) == nil {
		t.Fatal("неверная повторная настройка")
	}
	for path, want := range map[string]string{
		filepath.Join(local, "secret_keys"):  "existing",
		high:                                 "[17]",
		filepath.Join(wallet, "secret_keys"): `[{"name":"consensus","value":"` + testLedger + `"}]`,
	} {
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != want {
			t.Fatalf("%s изменён", path)
		}
	}
	if os.Remove(high) != nil || !errors.Is(beginManagedJournal(guard, wallet, hardwareKey.Address), errManagedJournal) {
		t.Fatal("потеря уровня подписи не замечена")
	}
	if os.Rename(wallet, wallet+".saved") != nil || !errors.Is(PrepareLedger(home, hardwareKey, testLedger), errManagedJournal) {
		t.Fatal("утраченный кошелёк создан заново")
	}
}

func TestLedgerRejectsChangedProfile(t *testing.T) {
	for name, change := range map[string]func(string) error{
		"mode":     func(p string) error { return os.Chmod(p, 0644) },
		"hardlink": func(p string) error { return os.Link(p, p+".link") },
		"symlink": func(p string) error {
			if err := os.Rename(p, p+".save"); err != nil {
				return err
			}
			return os.Symlink(p+".save", p)
		},
		"other-key": func(p string) error { return os.WriteFile(p, []byte("[]"), 0600) },
		"config": func(p string) error {
			return os.WriteFile(filepath.Join(filepath.Dir(p), "config"), []byte("{}"), 0600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := ledgerHome(t)
			if err := PrepareLedger(home, hardwareKey, testLedger); err != nil {
				t.Fatal(err)
			}
			dir, _ := ledgerDir(home, hardwareKey, testLedger)
			if err := change(filepath.Join(dir, "public_keys")); err != nil {
				t.Fatal(err)
			}
			if LedgerMatches(home, hardwareKey, testLedger) || PrepareLedger(home, hardwareKey, testLedger) == nil {
				t.Fatal("изменённый профиль принят или перезаписан")
			}
		})
	}
	home := ledgerHome(t)
	dir, _ := ledgerDir(home, hardwareKey, testLedger)
	if os.MkdirAll(dir, 0700) != nil || PrepareLedger(home, hardwareKey, testLedger) == nil {
		t.Fatal("существующая папка заменена")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("существующая папка изменена")
	}
}

func TestLedgerSocketOnly(t *testing.T) {
	if os.Getenv("TEST_MAINNET_LEDGER_CHILD") != "1" {
		c := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLedgerSocketOnly$")
		c.Env = append(os.Environ(), "TEST_MAINNET_LEDGER_CHILD=1")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	} else if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	home := ledgerHome(t)
	if err := PrepareLedger(home, hardwareKey, testLedger); err != nil {
		t.Fatal(err)
	}
	if err := RunLedger(t.Context(), home, hardwareKey, testLedger, func(bool) bool {
		t.Fatal("запущен неподтверждённый бинарный файл")
		return false
	}); err == nil {
		t.Fatal("не проверен Octez Signer")
	}
	ctx := WithLedger(t.Context())
	keys := []key{socketKey}
	path := socketPath(socketKey.Address)
	base := signerBase(ctx, socketKey.Address)
	args := strings.Join(managedArgs(socketKey.Address, needSocket(ctx)), " ")
	if base != "unix://"+path || strings.Contains(args, "http") || !strings.Contains(args, "launch local signer --socket "+path+" --check-high-watermark --magic-bytes 0x11,0x12,0x13") {
		t.Fatal("неверное подключение Ledger", args)
	}
	dir := t.TempDir()
	if confirmKeys(ctx, signer, keys) == nil {
		t.Fatal("принят HTTP-подписант")
	}
	if _, err := profile(ctx, dir, keys); err == nil {
		t.Fatal("нет запущенного подписанта")
	}
	defer activeSocket.Store(nil)
	activeSocket.Store(&managedSocket{k: socketKey, pid: os.Getpid()})
	if _, err := socketSigner(ctx, keys); err == nil {
		t.Fatal("принят программный ключ")
	}
	activeSocket.Store(&managedSocket{k: socketKey, pid: os.Getpid(), ledger: true})
	if confirmKeys(ctx, signer, keys) == nil || confirmKeys(t.Context(), signer, keys) == nil {
		t.Fatal("подмена транспорта")
	}
	wallet, err := profile(ctx, dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(wallet, "secret_keys"))
	if err != nil || !bytes.Contains(raw, []byte(base+"?pkh="+socketKey.Address)) || bytes.Contains(raw, []byte("http")) || bytes.Contains(raw, []byte("ledger:")) {
		t.Fatal("неверный локатор бейкера")
	}
	activeSocket.Store(nil)
	if confirmKeys(ctx, base, keys) == nil || confirmKeys(ctx, signer, keys) == nil {
		t.Fatal("потеря устройства не остановила проверку")
	}
}

func TestLedgerOctezSigner(t *testing.T) {
	signerPath := os.Getenv("OCTEZ_SIGNER_BIN")
	if signerPath == "" {
		t.Skip("укажите абсолютный путь к octez-signer в OCTEZ_SIGNER_BIN")
	}
	if !install.VerifiedSigner(signerPath) {
		t.Fatal("не удалось проверить Octez Signer")
	}
	home := ledgerHome(t)
	if err := PrepareLedger(home, hardwareKey, testLedger); err != nil {
		t.Fatal(err)
	}
	dir, _ := ledgerDir(home, hardwareKey, testLedger)
	for _, check := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "known", "addresses"}, socketKey.Address + " (ledger sk known)"},
		{[]string{"show", "address", "consensus"}, socketKey.Public},
	} {
		args := append([]string{"--base-dir", "."}, check.args...)
		out, err := command(t.Context(), signerPath, dir, args...).CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte(check.want)) || !LedgerMatches(home, hardwareKey, testLedger) {
			t.Fatalf("%v %v %s", args, err, out)
		}
	}
	t.Run("PublicSocket", func(t *testing.T) {
		// Путь t.TempDir на macOS может не поместиться в sockaddr_un.
		short, err := os.MkdirTemp("/tmp", "ledger-test-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(short)
		probe, err := net.Listen("unix", filepath.Join(short, "test.sock"))
		if errors.Is(err, syscall.EPERM) {
			t.Skip("AF_UNIX недоступен в среде тестирования")
		}
		if err != nil {
			t.Fatal(err)
		}
		probe.Close()
		if err := os.Mkdir(filepath.Join(home, "bin"), 0700); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(signerPath)
		if err != nil || os.WriteFile(filepath.Join(home, "bin", "octez-signer"), raw, 0700) != nil {
			t.Fatal("копия подписанта")
		}
		ctx, cancel := context.WithTimeout(WithLedger(t.Context()), 30*time.Second)
		defer cancel()
		confirmed := false
		err = RunLedger(ctx, home, hardwareKey, testLedger, func(ready bool) bool {
			if ready {
				confirmed = confirmKeys(ctx, signerBase(ctx, socketKey.Address), []key{socketKey}) == nil
				cancel()
			}
			return true
		})
		if !confirmed || !errors.Is(err, context.Canceled) || activeSocket.Load() != nil {
			t.Fatalf("проверка публичного ключа: %v", err)
		}
	})
}
