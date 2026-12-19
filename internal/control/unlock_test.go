package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"baker/internal/account"
	"baker/internal/desktop"
	"baker/internal/octez"
	"baker/internal/vault"
)

// Ни системная связка, ни реальный ключ в тестах не используются.
type mockVault struct {
	items                       map[string][]byte
	reads                       []string
	loadErr, saveErr, deleteErr error
	onSave                      func()
}

func (v *mockVault) Capabilities() vault.Caps { return vault.Caps{Automatic: true, Biometric: true} }
func (v *mockVault) Save(_ context.Context, id, mode string, p []byte) error {
	if v.onSave != nil {
		v.onSave()
	}
	if v.saveErr != nil {
		return v.saveErr
	}
	v.items[id+mode] = bytes.Clone(p)
	return nil
}
func (v *mockVault) Load(_ context.Context, id, mode string) ([]byte, error) {
	v.reads = append(v.reads, id+mode)
	if v.loadErr != nil {
		return nil, v.loadErr
	}
	if value, ok := v.items[id+mode]; ok {
		return bytes.Clone(value), nil
	}
	return nil, vault.ErrMissing
}
func (v *mockVault) Delete(_ context.Context, id, mode string) error {
	if v.deleteErr != nil {
		return v.deleteErr
	}
	delete(v.items, id+mode)
	return nil
}

func vaultRig(t *testing.T) (*launchRig, *mockVault) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	f := newLaunchRig(t)
	v := &mockVault{items: map[string][]byte{}}
	f.unlock.store = v
	return f, v
}
func (f *launchRig) rememberRequest(mode string) string {
	return strings.Join([]string{"confirmed", f.s.NetworkID, walletManager, walletOther, mode, f.s.LaunchNonce}, ":")
}
func (f *launchRig) grantRequest() string {
	return strings.Join([]string{"confirmed", f.s.NetworkID, walletManager, walletOther, f.unlock.vote, f.s.NetworkName, f.s.LaunchNonce}, ":")
}

const examplePass = "  пример 🔐 012345  "

func (f *launchRig) testUnlock(t *testing.T, expectPrompt, ready bool) error {
	t.Helper()
	prompted := false
	err := f.runWithPassword(t.Context(), f.s.LocalKey, func(context.Context) (*os.File, error) {
		if !expectPrompt {
			t.Fatal("неожиданный повтор пароля")
		}
		prompted = true
		return testPipe(examplePass + "\n")
	}, func(bool) bool { return true }, func(_ context.Context, _ string, _ account.LocalKey, in *os.File, valid func(bool) bool) error {
		data, e := io.ReadAll(in)
		if e != nil || string(data) != examplePass+"\n" {
			t.Fatal("в stdin должен быть один ответ и EOF")
		}
		if !ready || !valid(false) || !valid(true) {
			return errors.New("signer refused")
		}
		return nil
	})
	if prompted != expectPrompt {
		t.Fatal("неверный источник пароля")
	}
	return err
}
func (f *launchRig) enroll(t *testing.T, mode string) {
	t.Helper()
	value := f.rememberRequest(mode)
	if err := f.Do("unlockMode", value); err != nil {
		t.Fatal(err)
	}
	if f.Do("unlockMode", value) == nil || f.Read().Unlock.Saved {
		t.Fatal("повтор запроса или преждевременное сохранение")
	}
	if err := f.testUnlock(t, true, true); err != nil {
		t.Fatal(err)
	}
}

func TestUnlockOptInAndForget(t *testing.T) {
	for _, mode := range []string{"auto", "touch"} {
		t.Run(mode, func(t *testing.T) {
			f, v := vaultRig(t)
			if f.Read().Unlock.Mode != "manual" || f.testUnlock(t, true, true) != nil || len(v.items) != 0 {
				t.Fatal("пароль сохранён без согласия")
			}
			for _, bad := range []string{"auto", "", f.rememberRequest("manual"), f.rememberRequest(mode) + "x", strings.Replace(f.rememberRequest(mode), walletManager, walletOther, 1)} {
				if f.Do("unlockMode", bad) == nil {
					t.Fatal("приняты неверные параметры")
				}
			}
			if err := f.Do("unlockMode", f.rememberRequest(mode)); err != nil {
				t.Fatal(err)
			}
			if f.testUnlock(t, true, false) == nil || len(v.items) != 0 {
				t.Fatal("сохранён неверный пароль")
			}
			if err := f.testUnlock(t, true, true); err != nil {
				t.Fatal(err)
			}
			s := f.Read()
			if !s.Unlock.Saved || s.Unlock.Mode != mode || s.Unlock.Login || s.Config.Vault != (vaultRef{}) || len(v.items) != 1 {
				t.Fatal(s.Unlock)
			}
			cfg, e := os.ReadFile(filepath.Join(f.home, "config.json"))
			data, _ := json.Marshal(s)
			if e != nil || bytes.Contains(cfg, []byte(examplePass)) || bytes.Contains(data, []byte(examplePass)) || bytes.Contains(data, []byte(f.s.Config.Vault.Token)) {
				t.Fatal("лишние данные в API или профиле")
			}
			if f.Do("address", "") == nil || f.Do("unlockMode", f.rememberRequest("auto")) == nil {
				t.Fatal("неверная смена профиля или режима")
			}
			restored, e := loadConfig(f.home, "shadownet")
			if e != nil || restored.Vault != f.s.Config.Vault {
				t.Fatal("не сохранена ссылка")
			}
			if f.testUnlock(t, false, true) != nil || len(v.reads) != 1 {
				t.Fatal("не использовано хранилище")
			}
			v.loadErr = vault.ErrCancelled
			if !errors.Is(f.testUnlock(t, false, true), desktop.ErrPasswordCancelled) || f.Read().Unlock.Error != "cancelled" {
				t.Fatal("отмена не обработана")
			}
			v.loadErr = errors.New(examplePass)
			if err := f.testUnlock(t, false, true); err == nil || strings.Contains(err.Error(), examplePass) {
				t.Fatal("небезопасная обработка ошибки")
			}
			v.deleteErr = vault.ErrUnavailable
			if err := f.Do("forgetUnlock", ""); err != nil {
				t.Fatal(err)
			}
			f.wg.Wait()
			if u := f.Read().Unlock; u.Saved || !u.RetryDelete || u.Mode != "manual" || u.Login {
				t.Fatal(u)
			}
			if f.testUnlock(t, true, true) != nil {
				t.Fatal("нет ручного режима")
			}
			v.deleteErr = nil
			if err := f.Do("forgetUnlock", ""); err != nil {
				t.Fatal(err)
			}
			f.wg.Wait()
			if len(v.items) != 0 || f.Read().Unlock.RetryDelete || f.Do("address", "") != nil {
				t.Fatal("не удалось удалить запись")
			}
		})
	}
}

func TestUnlockRollbackAndBinding(t *testing.T) {
	for _, test := range []string{"save", "lost", "wrongNetwork", "modeSwap", "watchOnly", "manager"} {
		t.Run(test, func(t *testing.T) {
			f, v := vaultRig(t)
			if test == "save" || test == "lost" {
				if test == "save" {
					v.saveErr = errors.New(examplePass)
				} else {
					v.onSave = func() { f.s.Node.Synced = false }
				}
				if f.Do("unlockMode", f.rememberRequest("auto")) != nil || f.testUnlock(t, true, true) == nil || f.Read().Unlock.Saved || len(v.items) != 0 {
					t.Fatal("нет отката")
				}
				return
			}
			f.enroll(t, "touch")
			switch test {
			case "wrongNetwork":
				f.s.NetworkID = "other"
			case "modeSwap":
				f.s.Config.Vault.Mode = "auto"
			case "watchOnly":
				f.s.Config.WatchOnly = true
			case "manager":
				f.s.Config.Address = walletOther
			}
			if f.testUnlock(t, false, true) == nil || (test != "modeSwap" && len(v.reads) != 0) {
				t.Fatal("открыт чужой профиль")
			}
		})
	}
}

func TestUnlockRejectsMalformedAnswers(t *testing.T) {
	for _, bad := range []string{"", "\n", " \n", "no newline", "one\ntwo\n", "bad\x00\n", "\xff\n", strings.Repeat("a", 129) + "\n", strings.Repeat("🔑", 129) + "\n"} {
		r, e := testPipe(bad)
		if e != nil {
			t.Fatal(e)
		}
		if p, e := readPassword(r); p != nil || e == nil {
			t.Fatal("принят некорректный ответ")
		}
		r.Close()
	}
}

func (f *launchRig) running(t *testing.T) {
	t.Helper()
	f.s.Config.Resume, f.s.Config.Consent = true, true
	f.s.DAL, f.s.DALPeers, f.stopAux = "ready", 2, func() {}
	f.s.Signer, f.s.ManagedSigner, f.managed.cancel = "ready", "ready", func() {}
	f.s.Baker, f.stopSigning, f.unlock.vote = "running", func() {}, "pass"
	if e := f.Do("login", "on"); e != nil {
		t.Fatal(e)
	}
}

func TestLoginSeparateApproval(t *testing.T) {
	for _, test := range []string{"manual", "touch", "auto", "changedVote", "noGrant", "forget", "off", "stop", "cold", "newProfile"} {
		t.Run(test, func(t *testing.T) {
			f, v := vaultRig(t)
			if test != "manual" {
				mode := "auto"
				if test == "touch" {
					mode = "touch"
				}
				f.enroll(t, mode)
			}
			if f.Do("autoBake", f.grantRequest()) == nil {
				t.Fatal("разрешение до запуска")
			}
			f.running(t)
			if test == "manual" || test == "touch" {
				if f.Read().Unlock.CanLogin || f.Do("autoBake", f.grantRequest()) == nil {
					t.Fatal("автозапуск без режима auto")
				}
				return
			}
			if f.Do("autoBake", f.grantRequest()+"x") == nil || f.Do("autoBake", strings.Replace(f.grantRequest(), ":pass:", ":on:", 1)) == nil {
				t.Fatal("принято устаревшее разрешение")
			}
			if err := f.Do("autoBake", f.grantRequest()); err != nil {
				t.Fatal(err)
			}
			f.wg.Wait()
			if !f.Read().Unlock.Login || len(v.items) != 2 {
				t.Fatal(f.Read().Unlock)
			}
			switch test {
			case "forget", "off", "stop":
				cmd, val := "autoBake", "off"
				if test == "forget" {
					cmd, val = "forgetUnlock", ""
				}
				if test == "stop" {
					cmd, val = "bakeStop", ""
				}
				if err := f.Do(cmd, val); err != nil {
					t.Fatal(err)
				}
				f.wg.Wait()
				if f.Read().Unlock.Login || len(v.items) > 1 || (test == "forget" && len(v.items) != 0) {
					t.Fatal("доступ не отозван")
				}
				return
			case "cold", "newProfile":
				f.stop()
				f.s.Baker, f.s.ManagedSigner, f.s.Signer, f.s.DAL = "off", "off", "unknown", "off"
				f.stop, f.stopSigning, f.managed.cancel, f.stopAux = nil, nil, nil, nil
				f.s.Task, f.s.Phase, f.s.Report, f.s.Node = "", "idle", nil, octez.Status{}
				if err := os.MkdirAll(filepath.Join(nodeDir(f.s.Config), "store"), 0700); err != nil {
					t.Fatal(err)
				}
				if test == "newProfile" {
					f.s.Config.Address = walletOther
				}
				f.mu.Lock()
				defer f.mu.Unlock()
				ok := f.startAtLoginLocked(f.start)
				if test == "newProfile" {
					if ok || len(f.calls) != 0 {
						t.Fatal("запущен изменённый профиль")
					}
					return
				}
				if !ok || f.launch.login.Grant == "" || len(f.calls) != 1 || f.calls[0] != "node:" || len(v.reads) != 0 {
					t.Fatal("холодный запуск должен сначала проверить узел")
				}
				f.cancelLaunchLocked("cancelled")
				return
			case "changedVote":
				f.s.Config.Vault.Vote = "on"
			case "noGrant":
				delete(v.items, f.s.Config.Vault.grantID()+"auto")
			}
			f.launch = &launchAttempt{login: f.s.Config.Vault}
			err := f.testUnlock(t, false, true)
			if test == "auto" {
				if err != nil || len(v.reads) != 2 {
					t.Fatal("не проверены обе записи")
				}
			} else if err == nil || len(v.reads) != 1 {
				t.Fatal("прочитан пароль без разрешения")
			}
		})
	}
}

func TestMainnetUnlockExtraConsent(t *testing.T) {
	// Выбор сети закреплён на весь срок жизни процесса.
	if os.Getenv("TEST_MAINNET_UNLOCK") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestMainnetUnlockExtraConsent$")
		cmd.Env = append(os.Environ(), "TEST_MAINNET_UNLOCK=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}

	f, _ := vaultRig(t)
	value := f.rememberRequest("auto")
	if f.Do("unlockMode", value) == nil || f.Do("unlockMode", strings.Replace(value, "confirmed", "confirmed-mainnet", 1)) != nil {
		t.Fatal("требуется подтверждение Mainnet")
	}
	if f.testUnlock(t, true, true) != nil {
		t.Fatal("сбой проверки подписанта")
	}
	f.running(t)
	value = f.grantRequest()
	if f.Do("autoBake", value) == nil || f.Do("autoBake", strings.Replace(value, "confirmed", "confirmed-mainnet", 1)) != nil {
		t.Fatal("неверная проверка автозапуска Mainnet")
	}
	f.wg.Wait()
	if !f.Read().Unlock.Login {
		t.Fatal("настройка входа не сохранена")
	}
}
