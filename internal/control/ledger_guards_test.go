package control

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/octez"
	"baker/internal/services"
)

func ledgerTestSession(f *launchRig) chan struct{} {
	done := make(chan struct{})
	f.managed.done = done
	d := &f.s.Ledger
	d.Stage, d.Authorized, d.Verified = "ready", true, true
	d.Address, d.PublicKey = f.s.LocalKey.Address, f.s.LocalKey.PublicKey
	return done
}

// Подменяем USB и запуск процессов, но проводим подтверждение через контроллер.
// Выбор сети фиксируется до конца процесса.
func TestLedgerSigningGuards(t *testing.T) {
	if os.Getenv("BAKER_LEDGER_GUARD_MAINNET") == "1" {
		if err := octez.SelectNetwork("mainnet"); err != nil {
			t.Fatal(err)
		}
	} else {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestLedgerSigningGuards$")
		cmd.Env = append(os.Environ(), "BAKER_LEDGER_GUARD_MAINNET=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("mainnet: %v %s", err, out)
		}
	}
	f := newLaunchRig(t)
	f.s.Ledger.Selected = true
	f.s.Signer = "ready"
	f.s.DAL, f.s.DALPeers, f.stopAux = "ready", 2, func() {}
	if !ledgerActive(&f.s, f.s.Report) {
		t.Fatal("не принят активный отдельный ключ")
	}
	if healthSignerExpected(f.s) || f.services("bake", "confirmed:pass") == nil || f.Do("launch", f.approval("pass")) == nil {
		t.Fatal("принят внешний подписант")
	}
	done := ledgerTestSession(f)
	f.s.ManagedSigner, f.managed.cancel = "ready", func() {}
	if !healthSignerExpected(f.s) || !f.ledgerReadyLocked(f.s.Report, done) {
		t.Fatal("нет готовности действующей сессии")
	}
	base := f.s
	for name, change := range map[string]func(*State){
		"unverified":       func(s *State) { s.Ledger.Verified = false },
		"unauthorized":     func(s *State) { s.Ledger.Authorized = false },
		"different-device": func(s *State) { s.Ledger.Address = walletManager },
		"pending-cycle":    func(s *State) { s.Report.PendingCycle = 123 },
		"watch-only":       func(s *State) { s.Config.WatchOnly = true },
		"pairing":          func(s *State) { s.Ledger.Busy = true },
		"protocol":         func(s *State) { s.Node.Protocol = "unknown" },
		"network":          func(s *State) { s.Node.ChainID = "other" },
		"stale":            func(s *State) { s.Report.HeadTime = time.Now().Add(-2 * time.Minute) },
		"future":           func(s *State) { s.Node.HeadTime = time.Now().Add(time.Minute) },
		"companion":        func(s *State) { s.Report.Companion = walletOther },
		"pending":          func(s *State) { s.Report.Pending = walletOther },
		"pending-count":    func(s *State) { s.Report.PendingCount = 1 },
		"other-key":        func(s *State) { s.Report.Consensus = walletManager },
		"invalid-key":      func(s *State) { s.LocalKey.PublicKey = "edpk" },
		"forbidden":        func(s *State) { s.Report.Forbidden = true },
		"inactive":         func(s *State) { s.Report.Delegate = "inactive" },
		"unstaked":         func(s *State) { s.Report.Ready = false },
	} {
		f.s = base
		r := *base.Report
		f.s.Report = &r
		change(&f.s)
		if healthSignerExpected(f.s) || f.ledgerReadyLocked(f.s.Report, done) || f.services("bake", "confirmed:pass") == nil {
			t.Fatal(name)
		}
	}
	f.s = base
	close(done)
	if f.ledgerReadyLocked(f.s.Report, done) || f.services("bake", "confirmed:pass") == nil {
		t.Fatal("после отключения принята прежняя готовность")
	}
	f.managed.done = make(chan struct{})
	if f.ledgerReadyLocked(f.s.Report, done) || !f.ledgerReadyLocked(f.s.Report, f.managed.done) {
		t.Fatal("перепутаны две сессии Ledger")
	}
}

func TestLedgerManualLaunch(t *testing.T) {
	for _, mode := range []string{"quick", "cold", "disconnect", "switch"} {
		t.Run(mode, func(t *testing.T) {
			f := newLaunchRig(t)
			f.s.Ledger.Selected = true
			f.mu.Lock()
			defer f.mu.Unlock()
			defer f.cancelLaunchLocked("cancelled")
			node, report := f.s.Node, f.s.Report
			if mode == "cold" {
				if f.s.Machine.Disk < reserve {
					t.Skip("нет резерва для узла")
				}
				f.stop()
				f.stop, f.s.Task, f.s.Phase, f.s.Node, f.s.Report = nil, "", "idle", octez.Status{}, nil
				f.s.Config.Consent = true
				if err := os.MkdirAll(filepath.Join(nodeDir(f.s.Config), "store"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := f.startLaunchLocked(f.approval("pass"), mode == "cold", f.start); err != nil {
				t.Fatal(err)
			}
			if mode == "cold" {
				if !slices.Equal(f.calls, []string{"node:"}) {
					t.Fatal(f.calls)
				}
				f.s.Phase, f.s.Node, f.s.Report = "ready", node, report
				f.advanceLaunchLocked(nil)
			}
			f.connected()
			done := ledgerTestSession(f)
			f.unlocked()
			if f.s.LaunchStage != "verify" || f.stopSigning != nil {
				t.Fatal("пропущена проверка устройства")
			}
			if mode == "disconnect" {
				close(done)
			} else if mode == "switch" {
				f.s.Ledger.Selected = false
			}
			f.advanceLaunchLocked(f.launch)
			if mode == "disconnect" || mode == "switch" {
				if f.launch != nil || f.stopSigning != nil || !f.stopped["startSigner"] {
					t.Fatal("не отменён запуск", f.calls)
				}
			} else if f.s.LaunchStage != "baker" || f.calls[len(f.calls)-1] != "bake:confirmed:pass" {
				t.Fatal(f.calls)
			}
		})
	}
}

func TestLedgerNoPasswordOrAutomation(t *testing.T) {
	f, store := vaultRig(t)
	f.s.Ledger.Selected = true
	if f.Do("unlockMode", f.rememberRequest("auto")) == nil || f.Do("unlockMode", f.rememberRequest("touch")) == nil {
		t.Fatal("включено сохранение пароля")
	}
	f.s.Config.Login, f.s.Config.Resume = true, true
	r := vaultRef{Mode: "auto", Token: "stale", Manager: walletManager, Key: walletOther, Grant: "stale", Vote: "pass"}
	f.s.Config.Vault = r
	u := f.unlockStateLocked()
	if u.CanEnable || u.CanLogin || u.Saved || u.Login || f.loginAllowedLocked(r) || f.startAtLoginLocked(f.start) || len(f.calls) != 0 {
		t.Fatal("использованы старые разрешения", u)
	}
	if _, err := f.loadPassword(t.Context(), r, true); err == nil || len(store.reads) != 0 {
		t.Fatal("обращение к связке ключей")
	}
	f.s.LocalKey.State = "none"
	if f.startKey("") == nil {
		t.Fatal("начато создание программного ключа")
	}

	w := watchArmedRig(t)
	w.s.Ledger.Selected = true
	if w.Do("watchRecovery", w.s.NetworkName+":on") == nil || w.watchStateLocked().Armed {
		t.Fatal("разрешено автоматическое восстановление")
	}
	now := time.Now()
	w.watchLost(now)
	w.watchAdvance(now, 3)
	w.watchWithLocked(now.Add(time.Second), w.start)
	w.watchWithLocked(now.Add(10*time.Second), w.start)
	if w.watch.grant != nil || len(w.calls) != 0 {
		t.Fatal("возобновлена подпись после перехода на Ledger")
	}
}

func TestLedgerPairingBlocksWallet(t *testing.T) {
	f := newLaunchRig(t)
	for _, stage := range []string{"review", "scan"} {
		f.s.Ledger.Stage, f.s.Ledger.Busy = stage, stage == "scan"
		f.ledger.until = time.Now().Add(time.Minute)
		for _, intent := range []string{"", "bind", "stake", "governance:test", "policy", "payout:test"} {
			if err := f.StartWalletFor("tab", intent); err != busy {
				t.Fatal(stage, intent, err)
			}
		}
	}
}

// Temple видит только открытый ключ. Подменяем RPC и ответ расширения,
// сохраняя настоящие файлы профиля и журнал намерений в каталоге теста.
func TestLedgerTempleBinding(t *testing.T) {
	const uri = "ledger://masculine-pig-stupendous-dugong/ed25519/2h/0h"
	for _, mode := range []string{"ok", "before-prepare", "before-submit", "before-inject"} {
		t.Run(mode, func(t *testing.T) {
			c, _ := walletFixture(t, false)
			key := c.s.LocalKey
			if err := services.PrepareLedger(c.home, key, uri); err != nil {
				t.Fatal(err)
			}
			ref := ledgerRef{Network: c.s.NetworkName, Manager: walletManager, Address: key.Address, PublicKey: key.PublicKey, URI: uri}
			if err := c.chooseLedgerLocked(ref); err != nil || c.s.LocalKey != key || !c.s.Ledger.Selected {
				t.Fatal("нет выбранного профиля", err)
			}
			if err := c.StartWalletFor("tab", "bind"); err != nil {
				t.Fatal(err)
			}
			view := walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
			if data, err := json.Marshal(view); err != nil || view.PublicKey != key.PublicKey || view.KeyAddress != key.Address || strings.Contains(string(data), uri) {
				t.Fatal("неверные данные для Temple")
			}
			breakProfile := func() {
				path := filepath.Join(c.home, c.s.NetworkName+"-ledger", key.Address, "secret_keys")
				if err := os.WriteFile(path, []byte("[]"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			request := bindRequest(view)
			if mode == "before-prepare" {
				breakProfile()
				walletBlocked(t, c, request)
				return
			}
			prepared := walletOK(t, c, request)
			if prepared.Attempt == nil || prepared.Attempt.KeyAddress != key.Address || prepared.Bind == nil {
				t.Fatal("ожидался запрос смены ключа")
			}
			result := WalletAction{Cmd: "injectBind", Manager: walletManager, ID: prepared.Attempt.ID, Signature: "test-signature"}
			if mode == "before-submit" {
				breakProfile()
				walletBlocked(t, c, result)
				return
			}
			c.injectBind = func(_ context.Context, _ int, manager string, k account.LocalKey, p account.BindPlan, signature string, allowed func() bool) (string, error) {
				if !allowed() || manager != walletManager || k != key || p != *prepared.Bind || signature != result.Signature {
					t.Fatal("запрос смены ключа изменился")
				}
				if mode == "before-inject" {
					breakProfile()
					if allowed() {
						t.Fatal("подмена профиля не обнаружена")
					}
					return "", attemptError
				}
				return walletHash, nil
			}
			if mode == "before-inject" {
				walletBlocked(t, c, result)
				return
			}
			v := walletOK(t, c, result)
			if v.Busy || v.Attempt == nil || v.Attempt.Status != "submitted" || v.Attempt.Hash != walletHash {
				t.Fatal("назначение Ledger не зарегистрировано")
			}
			walletBlocked(t, c, result)
		})
	}
}
