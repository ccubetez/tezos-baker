package control

import (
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
)

// Подменяем только запуск процессов. Переходы и проверки выполняет контроллер.
type launchRig struct {
	*Controller
	calls   []string
	fail    string
	stopped map[string]bool
}

func newLaunchRig(t *testing.T) *launchRig {
	t.Helper()
	c, _ := walletFixture(t, false)
	signerTestNode(c)
	c.exe = filepath.Join(c.home, "bin", "octez-node")
	c.s.Config.Wizard = "new"
	c.s.Node.Protocol = account.BindProtocol
	c.s.Report.Ready, c.s.Report.Consensus, c.s.Report.HeadTime = true, walletOther, time.Now()
	return &launchRig{Controller: c, stopped: map[string]bool{}}
}

func (f *launchRig) approval(vote string) string {
	return strings.Join([]string{"confirmed", f.s.NetworkID, walletManager, walletOther, "", vote, f.s.NetworkName, f.s.LaunchNonce}, ":")
}

func (f *launchRig) start(cmd, value string) error {
	f.calls = append(f.calls, cmd+":"+value)
	if f.fail == cmd {
		return notReady
	}
	stop := func() { f.stopped[cmd] = true }
	switch cmd {
	case "node":
		f.s.Task, f.s.Phase, f.stop = "node", "starting", stop
	case "dal":
		f.s.DAL, f.stopAux = "waiting", stop
	case "startSigner":
		f.s.ManagedSigner, f.managed.cancel = "starting", stop
	case "bake":
		f.s.Baker, f.stopSigning = "starting", stop
	default:
		return notReady
	}
	return nil
}

func (f *launchRig) begin(t *testing.T, vote string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.startLaunchLocked(f.approval(vote), false, f.start); err != nil {
		t.Fatal(err)
	}
}

func (f *launchRig) connected() {
	f.s.DAL, f.s.DALPeers = "ready", 1
	f.advanceLaunchLocked(nil)
}

func (f *launchRig) unlocked() {
	f.s.ManagedSigner = "ready"
	f.advanceLaunchLocked(nil)
	f.s.Signer = "ready"
}

func TestLaunchSequence(t *testing.T) {
	for _, vote := range []string{"pass", "on", "off"} {
		t.Run(vote, func(t *testing.T) {
			f := newLaunchRig(t)
			f.begin(t, vote)
			a := f.launch
			if a == nil || f.s.LaunchStage != "dal" {
				t.Fatal("нет запуска DAL")
			}
			f.advanceLaunchLocked(nil)
			f.connected()
			if f.s.LaunchStage != "signer" {
				t.Fatal("нет запроса пароля")
			}
			f.connected()
			f.unlocked()
			f.advanceLaunchLocked(nil)
			if f.s.LaunchStage != "verify" || f.stopSigning != nil {
				t.Fatal("пропущена новая проверка подписанта")
			}
			f.advanceLaunchLocked(a)
			f.advanceLaunchLocked(a)
			if f.s.LaunchStage != "baker" || !slices.Equal(f.calls, []string{"dal:", "startSigner:confirmed", "bake:confirmed:" + vote}) {
				t.Fatal(f.calls)
			}
			f.finishLaunchLocked("")
			f.s.Baker = "running"
			if f.Do("cancelLaunch", "") == nil || f.Do("launch", f.approval(vote)) == nil ||
				len(f.stopped) != 0 || f.s.LaunchStage != "" || f.s.LaunchError != "" {
				t.Fatal("изменился работающий бейкер")
			}
		})
	}
}

func TestLaunchReuseAndOldReview(t *testing.T) {
	f := newLaunchRig(t)
	f.stopAux = func() { t.Error("остановлен ранее запущенный DAL") }
	f.managed.cancel = func() { t.Error("остановлен ранее запущенный подписант") }
	f.connected()
	f.unlocked()
	previous := f.approval("on")
	if err := f.Do("launch", previous); err != nil || f.s.LaunchStage != "verify" {
		t.Fatal(err)
	}
	old := f.launch
	if err := f.Do("cancelLaunch", ""); err != nil {
		t.Fatal(err)
	}
	if f.Do("launch", previous) == nil {
		t.Fatal("повторно принято отозванное разрешение")
	}
	// Запоздалый результат проверки от первой попытки не подходит для второй.
	f.begin(t, "off")
	f.advanceLaunchLocked(old)
	if len(f.calls) != 0 || f.s.LaunchStage != "verify" {
		t.Fatal(f.calls)
	}
	f.advanceLaunchLocked(f.launch)
	if !slices.Equal(f.calls, []string{"bake:confirmed:off"}) {
		t.Fatal(f.calls)
	}
	if err := f.Do("cancelLaunch", ""); err != nil || !f.stopped["bake"] {
		t.Fatal(err)
	}
}

func TestLaunchConsentAndGuards(t *testing.T) {
	f := newLaunchRig(t)
	valid := f.approval("pass")
	for _, bad := range []string{"", valid + ":extra", f.approval(""), f.approval("yes"), strings.TrimPrefix(valid, "confirmed"),
		strings.Replace(valid, f.s.NetworkID, "other", 1), strings.Replace(valid, "shadownet", "mainnet", 1),
		strings.Replace(valid, walletManager, walletOther, 1), strings.Replace(valid, walletOther, walletManager, 1), strings.Replace(valid, "::", ":other:", 1)} {
		if f.Do("launch", bad) == nil || f.launch != nil {
			t.Fatal("принято неверное согласие", bad)
		}
	}
	initial, report := f.s, *f.s.Report
	for name, change := range map[string]func(*State){
		"watch":           func(s *State) { s.Config.WatchOnly = true },
		"network":         func(s *State) { s.Config.Network = "mainnet" },
		"wrong chain":     func(s *State) { s.Node.ChainID = "other" },
		"unsynced":        func(s *State) { s.Node.Synced = false },
		"old block":       func(s *State) { s.Node.HeadTime = time.Now().Add(-2 * time.Minute) },
		"old report":      func(s *State) { s.Report.HeadTime = time.Now().Add(-2 * time.Minute) },
		"clock":           func(s *State) { s.Report.HeadTime = time.Now().Add(time.Minute) },
		"missing report":  func(s *State) { s.Report = nil },
		"inactive":        func(s *State) { s.Report.Delegate = "inactive" },
		"forbidden":       func(s *State) { s.Report.Forbidden = true },
		"stake":           func(s *State) { s.Report.Ready = false },
		"pending":         func(s *State) { s.Report.PendingCount = 1 },
		"key":             func(s *State) { s.Report.Consensus = walletManager },
		"companion":       func(s *State) { s.Report.Companion = walletManager },
		"blocked":         func(s *State) { s.LocalKey.State = "blocked" },
		"wallet":          func(s *State) { s.Wallet.Busy = true },
		"wallet address":  func(s *State) { s.Wallet.Connected = true; s.Wallet.Address = walletOther },
		"external signer": func(s *State) { s.Signer = "ready" },
		"missing signer":  func(s *State) { s.ManagedSigner = "ready" },
	} {
		r := report
		f.s = initial
		f.s.Report = &r
		change(&f.s)
		if f.Do("launch", valid) == nil || f.launch != nil {
			t.Fatal(name)
		}
	}
	f.s = initial
	if err := f.recordLocked(WalletAttempt{Status: "review", Kind: "stake", ID: strings.Repeat("x", 26), Level: 23, Created: 1, Before: "0", Amount: "1"}); err != nil {
		t.Fatal(err)
	}
	if f.Do("launch", valid) == nil {
		t.Fatal("пропущена незавершённая операция Temple")
	}
}

func TestLaunchConcurrentCommands(t *testing.T) {
	f := newLaunchRig(t)
	f.begin(t, "pass")
	for cmd, value := range map[string]string{
		"launch": f.approval("pass"), "dal": "", "startSigner": "confirmed", "bake": "confirmed:on",
		"address": "", "wizard": "existing", "createConsensusKey": "", "cancelLaunch": "unexpected",
	} {
		if f.Do(cmd, value) == nil || f.launch == nil {
			t.Fatal(cmd)
		}
	}
	if f.StartWalletFor("test", "bind") == nil {
		t.Fatal("открыт кошелёк во время запуска")
	}
	if err := f.Do("wizard", "dashboard"); err != nil || f.launch == nil {
		t.Fatal(err)
	}
	if err := f.Do("cancelLaunch", ""); err != nil || !f.stopped["dal"] || f.s.LaunchError != "cancelled" {
		t.Fatal(err)
	}
}

func TestLaunchInterrupted(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		change     func(*launchRig)
	}{
		{"stop", "interrupted", func(f *launchRig) { f.stopLocked("") }},
		{"wake", "interrupted", func(f *launchRig) { f.wakeLocked() }},
		{"cancel", "cancelled", func(f *launchRig) { f.cancelLaunchLocked("cancelled") }},
		{"lost peers", "dal", func(f *launchRig) { f.s.DALPeers = 0 }},
		{"lost signer", "signer", func(f *launchRig) { f.s.Signer = "unavailable" }},
		{"consensus", "changed", func(f *launchRig) { f.s.Report.Consensus = walletManager }},
		{"pending", "changed", func(f *launchRig) { f.s.Report.Pending = walletManager }},
		{"changed local key", "changed", func(f *launchRig) { f.s.LocalKey.PublicKey = "other" }},
		{"unsynced", "changed", func(f *launchRig) { f.s.Node.Synced = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newLaunchRig(t)
			f.begin(t, "pass")
			f.connected()
			f.unlocked()
			a := f.launch
			tc.change(f)
			f.advanceLaunchLocked(a)
			if f.launch != nil || f.s.LaunchError != tc.code || f.s.LaunchStage != "" ||
				!f.stopped["dal"] || !f.stopped["startSigner"] || f.stopSigning != nil {
				t.Fatal(f.s.LaunchError, f.calls, f.stopped)
			}
		})
	}
}

func TestLaunchTimeout(t *testing.T) {
	f := newLaunchRig(t)
	// Проверяем истечение разрешения при очередном событии DAL без ожидания таймера.
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.start("dal", ""); err != nil {
		t.Fatal(err)
	}
	f.launch = &launchAttempt{deadline: time.Now().Add(-time.Second), done: make(chan struct{}), ownDAL: true}
	f.s.LaunchStage = "dal"
	f.connected()
	if f.launch != nil || f.s.LaunchError != "timeout" || !f.stopped["dal"] || len(f.calls) != 1 {
		t.Fatal("просроченный запуск")
	}
}

func TestLaunchFailure(t *testing.T) {
	for cmd, code := range map[string]string{"dal": "dal", "startSigner": "signer", "bake": "failed"} {
		f := newLaunchRig(t)
		f.fail = cmd
		f.begin(t, "on")
		if f.launch != nil {
			f.connected()
		}
		if f.launch != nil {
			f.unlocked()
			f.advanceLaunchLocked(f.launch)
		}
		if f.launch != nil || f.s.LaunchError != code || f.stopped[cmd] ||
			f.stopped["dal"] != (cmd != "dal") || f.stopped["startSigner"] != (cmd == "bake") {
			t.Fatal(cmd, f.s.LaunchError, f.stopped)
		}
	}
}

func TestLaunchMainnet(t *testing.T) {
	// Octez фиксирует выбранную сеть до конца процесса.
	if os.Getenv("BAKER_LAUNCH_MAINNET_TEST") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestLaunchMainnet$")
		cmd.Env = append(os.Environ(), "BAKER_LAUNCH_MAINNET_TEST=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return
	}
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	f := newLaunchRig(t)
	f.s.Node.Protocol = "other"
	if f.Do("launch", f.approval("pass")) == nil {
		t.Fatal("непроверенный протокол")
	}
	f.s.Node.Protocol = account.BindProtocol
	if f.Do("launch", strings.Replace(f.approval("pass"), "mainnet", "shadownet", 1)) == nil {
		t.Fatal("нет подтверждения Mainnet")
	}
	f.begin(t, "pass")
	f.connected()
	f.unlocked()
	f.advanceLaunchLocked(f.launch)
	if f.s.LaunchStage != "baker" {
		t.Fatal(f.s.LaunchError)
	}
	f.cancelLaunchLocked("cancelled")
	if !f.stopped["bake"] || !f.stopped["startSigner"] || !f.stopped["dal"] {
		t.Fatal(f.stopped)
	}
}

// Холодный запуск сначала поднимает только узел. Первое чтение делегата
// может вернуть другой ключ или оказаться неуспешным.
func TestLaunchColdChecksFirstReport(t *testing.T) {
	for _, scenario := range []string{"active", "different", "unavailable"} {
		t.Run(scenario, func(t *testing.T) {
			f := newLaunchRig(t)
			if f.s.Machine.Disk < reserve {
				t.Skip("нет резерва для узла")
			}
			f.stop()
			f.stop = nil
			f.s.Task, f.s.Phase = "", "idle"
			rep, node := f.s.Report, f.s.Node
			f.s.Report, f.s.Node = nil, octez.Status{}
			f.s.Config.Consent = true
			if err := os.MkdirAll(filepath.Join(nodeDir(f.s.Config), "store"), 0700); err != nil {
				t.Fatal(err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if err := f.startLaunchLocked(f.approval("pass"), true, f.start); err != nil {
				t.Fatal(err)
			}
			if f.s.LaunchStage != "node" || !slices.Equal(f.calls, []string{"node:"}) {
				t.Fatal(f.calls)
			}
			f.s.Phase, f.s.Node = "ready", node
			if scenario != "unavailable" {
				f.s.Report = rep
			}
			if scenario == "different" {
				rep.Consensus = walletManager
			}
			f.advanceLaunchLocked(nil)
			if scenario == "active" {
				if f.s.LaunchStage != "dal" || !slices.Equal(f.calls, []string{"node:", "dal:"}) {
					t.Fatal(f.calls)
				}
				f.cancelLaunchLocked("cancelled")
			} else if f.launch != nil || len(f.calls) != 1 || f.s.LaunchError != "changed" {
				t.Fatal(f.calls)
			}
			if f.stopped["node"] || f.s.Task != "node" {
				t.Fatal("узел должен продолжить работу")
			}
		})
	}
}

func TestLaunchColdController(t *testing.T) {
	c := setupController(t)
	if !freePort(rpcPort) || c.s.Machine.Disk < reserve {
		t.Skip("порт занят либо диск заполнен")
	}
	c.s.Config.Address = walletManager
	c.s.LocalKey = account.LocalKey{State: "ready", Address: walletOther, PublicKey: "edpkteE38F3sjXHPrNR1sfRMgdjXsSLDeJnBPAewkBtN5nmV3KcA7Q"}
	f := &launchRig{Controller: c}
	request := f.approval("pass")
	c.s.Config.Consent = true
	if c.Do("launchCold", request) == nil {
		t.Fatal("запуск на пустом профиле")
	}
	dir := nodeDir(c.s.Config)
	if err := os.MkdirAll(filepath.Join(dir, "store"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg, _ := json.Marshal(map[string]string{"network": "shadownet", "data-dir": dir})
	if err := os.WriteFile(filepath.Join(dir, "config.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	c.s.Config.Consent = false
	if c.Do("launchCold", request) == nil {
		t.Fatal("не выбран режим питания")
	}
	if err := c.Do("policy", "off"); err != nil {
		t.Fatal(err)
	}
	if err := c.Do("launchCold", request); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, c, "sync")
	if st.LaunchStage != "node" || st.DAL != "off" || st.ManagedSigner != "off" || st.Baker != "off" {
		t.Fatal("не дождались синхронизации")
	}
	if err := c.Do("cancelLaunch", ""); err != nil {
		t.Fatal(err)
	}
	if st = c.Read(); st.LaunchStage != "" || st.Task != "node" || st.LaunchError != "cancelled" {
		t.Fatal("отмена запуска затронула узел")
	}
	if err := c.Do("stop", ""); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, c, "idle")
	if c.Do("launchCold", request) == nil {
		t.Fatal("повторный запуск без согласия")
	}
}
