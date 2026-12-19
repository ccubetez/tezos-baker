package control

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/octez"
	"baker/internal/power"
)

// Не запускаем общие фоновые опросы. Подменяем время срабатывания таймера,
// но настройки, состояние, разрешения и запуск DAL проверяем через контроллер.
func tickWatchdogForTest(c *Controller, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.watchTickLocked(at)
}

func enableWatchdogForTest(t *testing.T, c *Controller) {
	t.Helper()
	for _, cmd := range []string{"watchdog", "watchRecovery"} {
		if err := c.Do(cmd, c.Read().Config.Network+":on"); err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
	}
}

func TestWatchdogProfileRoundTrip(t *testing.T) {
	c := testController(t)
	if v := c.Read().Watchdog; v.Enabled || v.Recovery || v.Armed || v.CanArm {
		t.Fatal("наблюдение включено без согласия", v)
	}
	for _, cmd := range []string{"watchdog", "watchRecovery", "watchArm"} {
		for _, bad := range []string{"on", "mainnet:on", "shadownet:on:unexpected", ""} {
			if c.Do(cmd, bad) == nil {
				t.Fatalf("принята неверная команда %s %q", cmd, bad)
			}
		}
	}
	if c.Do("watchRecovery", "shadownet:on") == nil {
		t.Fatal("восстановление без наблюдения")
	}
	enableWatchdogForTest(t, c)
	c.Close()
	restored, err := New(c.home)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	tickWatchdogForTest(restored, time.Now())
	s := restored.Read()
	if !s.Watchdog.Enabled || !s.Watchdog.Recovery || s.Watchdog.Armed || s.Watchdog.CanArm ||
		s.Task != "" || s.Baker != "off" || s.DAL != "off" || s.Config.Resume {
		t.Fatal("изменились настройки или запущены службы при открытии", s.Watchdog)
	}
	if err := restored.Do("wizard", "existing"); err != nil {
		t.Fatal(err)
	}
	if restored.Do("watchRecovery", "shadownet:on") == nil || restored.Read().Watchdog.Recovery {
		t.Fatal("восстановление доступно в режиме наблюдения за чужим адресом")
	}
	if err := restored.Do("watchdog", "shadownet:off"); err != nil {
		t.Fatal(err)
	}
	if err := restored.SwitchProfile(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if restored.Do("watchdog", "shadownet:on") == nil {
		t.Fatal("старый контроллер принял изменение настроек")
	}
}

func watchdogFixture(t *testing.T) *launchRig {
	t.Helper()
	f, _ := vaultRig(t)
	f.s.Config.Resume, f.s.Config.Consent = true, true
	f.s.Config.Wizard = "dashboard"
	f.s.Machine.Disk = 50 << 30
	f.s.Machine.Network, f.s.Machine.Clock = "ok", "ok"
	f.s.Battery = power.Battery{Source: "ac", Percent: -1}
	f.s.Node.Peers, f.s.Node.Level = 8, 1000
	f.s.Report.Level = f.s.Node.Level
	enableWatchdogForTest(t, f.Controller)
	return f
}

func watchdogRunningFixture(t *testing.T) *launchRig {
	t.Helper()
	f := watchdogFixture(t)
	if f.s.NetworkName == "mainnet" {
		if err := f.Do("unlockMode", strings.Replace(f.rememberRequest("auto"), "confirmed", "confirmed-mainnet", 1)); err != nil {
			t.Fatal(err)
		}
		if err := f.testUnlock(t, true, true); err != nil {
			t.Fatal(err)
		}
	} else {
		f.enroll(t, "auto")
	}
	f.s.DAL, f.s.DALPeers, f.stopAux = "ready", 2, func() {}
	f.s.Signer, f.s.ManagedSigner, f.managed.cancel = "ready", "ready", func() {}
	f.s.Baker, f.stopSigning, f.unlock.vote = "running", func() {}, "pass"
	tickWatchdogForTest(f.Controller, time.Now())
	return f
}

func TestWatchdogMainnetSessionApproval(t *testing.T) {
	// Состояние Octez в основном процессе остаётся привязано к Shadownet.
	if os.Getenv("TEST_MAINNET_WATCHDOG") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		sub := exec.CommandContext(t.Context(), exe, "-test.run=^TestWatchdogMainnetSessionApproval$")
		sub.Env = append(os.Environ(), "TEST_MAINNET_WATCHDOG=1", "GORACE=atexit_sleep_ms=0")
		if out, err := sub.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	f := watchdogRunningFixture(t)
	signed := "watch-" + f.grantRequest()
	if f.Do("watchArm", signed) == nil || f.Read().Watchdog.Armed {
		t.Fatal("пропущено дополнительное подтверждение Mainnet")
	}
	mainnet := strings.Replace(signed, "watch-confirmed", "watch-confirmed-mainnet", 1)
	if err := f.Do("watchArm", mainnet); err != nil {
		t.Fatal(err)
	}
	if !f.Read().Watchdog.Armed || f.Do("watchArm", "shadownet:off") == nil || !f.Read().Watchdog.Armed {
		t.Fatal("настройки другой сети повлияли на Mainnet")
	}
	if err := f.Do("watchArm", "mainnet:off"); err != nil || f.Read().Watchdog.Armed || f.Do("watchArm", mainnet) == nil {
		t.Fatal("отозванное разрешение Mainnet осталось доступным")
	}
}

func TestWatchdogSessionApproval(t *testing.T) {
	for _, cmd := range []string{"bakeStop", "dalStop", "stop", "watchdog", "watchRecovery", "watchArm"} {
		t.Run(cmd, func(t *testing.T) {
			f := watchdogRunningFixture(t)
			initial := f.Read().Watchdog
			if !initial.CanArm || initial.Armed || initial.Vote != "pass" {
				t.Fatal(initial)
			}
			grant := "watch-" + f.grantRequest()
			for _, bad := range []string{f.grantRequest(), strings.Replace(grant, ":pass:", ":off:", 1),
				strings.Replace(grant, "shadownet", "mainnet", 1), grant + ":x"} {
				if f.Do("watchArm", bad) == nil || f.Read().Watchdog.Armed {
					t.Fatal("принято несвязанное согласие")
				}
			}
			if err := f.Do("watchArm", grant); err != nil {
				t.Fatal(err)
			}
			if !f.Read().Watchdog.Armed || f.Read().Unlock.Login {
				t.Fatal("согласие на текущий сеанс связано с автозапуском ОС")
			}
			// Новый процесс должен запрашивать разрешение заново.
			restored, err := New(f.home)
			if err != nil {
				t.Fatal(err)
			}
			defer restored.Close()
			if restored.Read().Watchdog.Armed || restored.Do("watchArm", grant) == nil {
				t.Fatal("согласие пережило перезапуск")
			}
			value := ""
			if strings.HasPrefix(cmd, "watch") {
				value = "shadownet:off"
			}
			if err := f.Do(cmd, value); err != nil {
				t.Fatal(err)
			}
			if f.Read().Watchdog.Armed || f.Do("watchArm", grant) == nil {
				t.Fatal("остановка не отозвала согласие")
			}
		})
	}
}

// Проверяем настоящий дочерний процесс и RPC на loopback. Вместо Octez
// исполняется скрипт из временного каталога, ключей и кошелька нет.
func TestWatchdogDALRecovery(t *testing.T) {
	f := watchdogFixture(t)
	serve := func(port int) *http.Server {
		t.Helper()
		ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			t.Skip(err)
		}
		srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/chains/main/chain_id":
				fmt.Fprintf(w, "%q", octez.ChainID)
			case "/chains/main/blocks/genesis/hash":
				fmt.Fprintf(w, "%q", octez.Genesis)
			case "/p2p/points/info":
				fmt.Fprint(w, `[{"point":"127.0.0.1:11732"}]`)
			default:
				http.NotFound(w, r)
			}
		})}
		go srv.Serve(ln)
		t.Cleanup(func() { _ = srv.Close() })
		return srv
	}
	serve(rpcPort)
	if !freePort(dalPort) {
		t.Skip("порт DAL занят")
	}
	exe := filepath.Join(filepath.Dir(f.exe), "octez-dal-node")
	script := `#!/bin/sh
set -eu
echo run >> runs
if [ -e crash ]; then exec sleep 15; fi
while [ ! -e crash ]; do sleep 0.05; done
exit 43
`
	if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.s.Config.Root, "dal", f.s.Config.Address)
	waitRuns := func(want string) {
		t.Helper()
		until := time.Now().Add(4 * time.Second)
		for {
			data, _ := os.ReadFile(filepath.Join(dir, "runs"))
			if string(data) == want {
				return
			}
			if time.Now().After(until) {
				t.Fatalf("перезапуск DAL: %q, %v", data, f.Read().Watchdog)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if err := f.Do("dal", ""); err != nil {
		t.Fatal(err)
	}
	waitRuns("run\n")
	srv := serve(dalPort)
	f.checkDAL(t.Context())
	srv.Close()
	if f.Read().DAL != "ready" {
		t.Fatal("узел DAL не подключился")
	}
	now := time.Now()
	tickWatchdogForTest(f.Controller, now)
	if err := os.WriteFile(filepath.Join(dir, "crash"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	f.wg.Wait()
	tickWatchdogForTest(f.Controller, now.Add(time.Second))
	if v := f.Read(); v.DAL != "off" || v.Watchdog.Next == 0 {
		t.Fatalf("сбой не привёл к отложенному повтору: %v", v.Watchdog)
	}
	tickWatchdogForTest(f.Controller, now.Add(8*time.Second))
	waitRuns("run\nrun\n")
	if err := f.Do("dalStop", ""); err != nil {
		t.Fatal(err)
	}
	f.wg.Wait()
	for _, d := range []int{9, 20, 38} {
		tickWatchdogForTest(f.Controller, now.Add(time.Duration(d)*time.Second))
	}
	if s := f.Read(); s.DAL != "off" || s.Baker != "off" || s.ManagedSigner != "off" || s.Watchdog.Armed {
		t.Fatal("службы запущены вопреки остановке", s.Watchdog)
	}
}

// После запроса остановки процесс ещё может показывать «Готов» до Wait().
// Тик в этом окне не должен повторно разрешать восстановление службы.
func TestWatchdogDelayedManualStop(t *testing.T) {
	for name, commands := range map[string][][2]string{
		"stop":             {{"dalStop", ""}},
		"toggleRecovery":   {{"dalStop", ""}, {"watchRecovery", "shadownet:off"}, {"watchRecovery", "shadownet:on"}},
		"toggleWatchdog":   {{"dalStop", ""}, {"watchdog", "shadownet:off"}, {"watchdog", "shadownet:on"}, {"watchRecovery", "shadownet:on"}},
		"monitorAfterStop": {{"watchdog", "shadownet:off"}, {"dalStop", ""}, {"watchdog", "shadownet:on"}, {"watchRecovery", "shadownet:on"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := watchdogRunningFixture(t)
			for _, cmd := range commands {
				if err := f.Do(cmd[0], cmd[1]); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Now()
			tickWatchdogForTest(f.Controller, now)
			f.mu.Lock()
			defer f.mu.Unlock()
			f.s.DAL, f.s.DALPeers, f.stopAux = "off", 0, nil
			f.s.Baker, f.stopSigning, f.unlock.vote = "off", nil, ""
			f.watch.stoppingDAL, f.watch.stoppingBaker = false, false
			for _, d := range []int{1, 8, 24, 50} {
				f.watchWithLocked(now.Add(time.Duration(d)*time.Second), f.start)
			}
			if len(f.calls) != 0 {
				t.Fatal("перезапуск после ручной остановки", f.calls)
			}
		})
	}
}

func TestWatchdogRejectedSignerStop(t *testing.T) {
	f := watchdogRunningFixture(t)
	if err := f.Do("watchArm", "watch-"+f.grantRequest()); err != nil {
		t.Fatal(err)
	}
	if f.Do("stopSigner", "") == nil || !f.Read().Watchdog.Armed {
		t.Fatal("отклонённая остановка подписанта повлияла на действующий сеанс")
	}
}

func TestWatchdogCancelReusedServices(t *testing.T) {
	f := watchdogRunningFixture(t)
	if err := f.Do("watchArm", "watch-"+f.grantRequest()); err != nil {
		t.Fatal(err)
	}
	// Сбой связи уже прервал бейкер. DAL и подписант всё ещё работают.
	f.mu.Lock()
	now := time.Now()
	f.watchInterruptLocked(now, "rpc")
	f.s.Baker, f.stopSigning, f.unlock.vote = "off", nil, ""
	f.s.Node.Level += 2
	f.s.Report.Level = f.s.Node.Level
	f.watchWithLocked(now.Add(time.Second), f.start)
	f.watchWithLocked(now.Add(8*time.Second), f.start)
	f.mu.Unlock()
	if s := f.Read(); s.LaunchStage != "verify" || !s.Watchdog.Armed {
		t.Fatalf("ожидалась проверка подписи, получили %q %v", s.LaunchStage, s.Watchdog)
	}
	if err := f.Do("cancelLaunch", ""); err != nil {
		t.Fatal(err)
	}
	if s := f.Read(); s.Watchdog.Armed || s.DAL != "ready" || s.ManagedSigner != "ready" || s.LaunchStage != "" {
		t.Fatal("отмена затронула ранее запущенные службы")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.watch.stoppingDAL || f.watch.stoppingBaker {
		t.Fatal("остановка ожидается для служб, не принадлежащих попытке")
	}
}
