package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	ossignal "os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/octez"
	"baker/internal/power"
)

// Отдельный процесс для проверки реальных адаптеров octez.Run и octez.Probe.
// Тестовый исполняемый файл слушает только loopback и ничего не подписывает.
func TestNodeSubprocess(t *testing.T) {
	if os.Getenv("BAKER_DRIVER_CHILD") != "yes" {
		t.Skip("вспомогательный процесс")
	}
	cwd, err := os.Getwd()
	if err != nil || filepath.Base(cwd) != "node" || os.Getenv("BAKER_DRIVER_NODE") != cwd {
		t.Fatal("неожиданная папка тестового узла")
	}
	ctx, stop := ossignal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", rpcPort))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	server := http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "read only", http.StatusMethodNotAllowed)
			return
		}
		mode, _ := os.ReadFile("mode")
		encoder := json.NewEncoder(w)
		switch r.URL.Path {
		case "/chains/main/chain_id":
			switch string(mode) {
			case "offline":
				http.Error(w, "offline", http.StatusServiceUnavailable)
			case "wrong":
				encoder.Encode("NetXdQprcVkpaWU")
			default:
				encoder.Encode(octez.ChainID)
			}
		case "/chains/main/blocks/genesis/hash":
			encoder.Encode(octez.Genesis)
		case "/chains/main/blocks/head/header":
			encoder.Encode(map[string]any{"chain_id": octez.ChainID, "timestamp": time.Now().UTC(), "level": 500, "protocol": "PTtest"})
		case "/chains/main/is_bootstrapped":
			encoder.Encode(map[string]any{"bootstrapped": string(mode) == "ready", "sync_state": "synced"})
		case "/network/connections":
			encoder.Encode([]int{1, 2})
		default:
			http.NotFound(w, r)
		}
	})}
	go server.Serve(listener)
	select {
	case <-time.After(45 * time.Second):
		t.Fatal("тестовый узел не был остановлен")
	case <-ctx.Done():
	}
	server.Close()
	if err := os.WriteFile("stopped", []byte("interrupt"), 0600); err != nil {
		t.Fatal(err)
	}
}

func testController(t *testing.T) *Controller {
	t.Helper()
	home := t.TempDir()
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	// Эмулятор поддерживает ровно те действия, которые нужны при первом запуске.
	script := `#!/bin/sh
set -eu
case "$1" in
--version) echo 'test (Octez 26.0)' ;;
config) printf '{"network":"shadownet","data-dir":"%s"}' "$PWD" >config.json ;;
identity) echo '{}' >identity.json ;;
run) export BAKER_DRIVER_CHILD=yes; exec "$BAKER_DRIVER_EXE" -test.run=^TestNodeSubprocess$ ;;
*) exit 12 ;;
esac
`
	exe := filepath.Join(bin, "octez-node")
	if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	testExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAKER_DRIVER_EXE", testExe)
	t.Setenv("BAKER_DRIVER_NODE", filepath.Join(home, "shadownet", "node"))
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	c, err := New(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if c.exe != exe || c.s.Version != "26.0" {
		t.Fatalf("адаптер не нашёл эмулятор: %s (%s)", c.exe, c.s.NodeError)
	}
	c.s.Battery = power.Battery{Source: "ac", Percent: -1}
	return c
}

func authorizedNode(t *testing.T) *Controller {
	t.Helper()
	c := testController(t)
	if !freePort(rpcPort) {
		t.Skip("порт занят реальным сервисом")
	}
	if c.s.Machine.Disk < reserve {
		t.Skip("для теста запуска требуется резерв 2 ГиБ")
	}
	if err := c.Do("policy", "off"); err != nil {
		t.Fatal(err)
	}
	return c
}

func waitPhase(t *testing.T, c *Controller, want string) State {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		s := c.Read()
		if s.Phase == want {
			return s
		}
		if time.Now().After(deadline) || s.Phase == "idle" && s.Problem != "" {
			t.Fatalf("ожидали %q, получили %q. %s %s", want, s.Phase, s.Step, s.Problem)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestControllerNodeLifecycle(t *testing.T) {
	c := authorizedNode(t)
	// Все запросы проходят через один контроллер, как при повторном открытии окна.
	var calls atomic.Int32
	c.run = func(ctx context.Context, exe, dir string, port int, log func(string)) error {
		calls.Add(1)
		return octez.Run(ctx, exe, dir, port, log)
	}
	results := make(chan error, 10)
	for range cap(results) {
		go func() { results <- c.Do("start", "") }()
	}
	ok := 0
	for range cap(results) {
		err := <-results
		if err == nil {
			ok++
		} else if !errors.Is(err, busy) {
			t.Fatal(err)
		}
	}
	if ok != 1 {
		t.Fatalf("успешных запусков %d", ok)
	}
	state := waitPhase(t, c, "sync")
	nodeDir := filepath.Join(state.Config.Root, "node")
	mode := func(value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(nodeDir, "mode"), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if state.Node.Synced || state.Node.ChainID != octez.ChainID || !state.Config.Resume {
		t.Fatal("неверное начальное состояние")
	}
	mode("ready")
	state = waitPhase(t, c, "ready")
	if !state.Node.Synced || state.Node.Level != 500 || state.Node.Peers != 2 {
		t.Fatalf("нет проверенной головы сети: %+v", state.Node)
	}

	// Отказ RPC должен немедленно отозвать разрешение на подписание.
	signing, stopSigning := context.WithCancel(c.ctx)
	defer stopSigning()
	c.mu.Lock()
	c.stopSigning = stopSigning
	c.s.Signer = "ready"
	c.mu.Unlock()
	mode("offline")
	state = waitPhase(t, c, "reconnect")
	if signing.Err() == nil || state.Node.Synced || state.Signer == "ready" {
		t.Fatal("устаревшее разрешение на подписание")
	}
	mode("ready")
	state = waitPhase(t, c, "ready")
	if state.Try != 0 || calls.Load() != 1 || state.Signer == "ready" {
		t.Fatal("при восстановлении RPC запущен дубликат или восстановлена старая подпись")
	}
	mode("wrong")
	state = waitPhase(t, c, "idle")
	if !strings.Contains(state.Problem, octez.ErrWrongChain.Error()) || state.Config.Resume || state.Node.Synced || calls.Load() != 1 {
		t.Fatalf("неверная сеть не заблокирована: %+v", state)
	}
	if _, err := os.Stat(filepath.Join(nodeDir, "stopped")); err != nil || !freePort(rpcPort) {
		t.Fatal("не подтверждена штатная остановка процесса и RPC")
	}
}

func TestStartPreconditions(t *testing.T) {
	c := testController(t)
	if err := c.Do("start", ""); err == nil {
		t.Fatal("запуск без выбора режима питания")
	}
	if err := c.Do("policy", "arbitrary"); err == nil {
		t.Fatal("принята неизвестная политика")
	}
	if err := c.Do("policy", "off"); err != nil {
		t.Fatal(err)
	}
	c.s.Battery = power.Battery{Source: "battery", Percent: 2}
	if err := c.Do("start", ""); err == nil {
		t.Fatal("запуск при критическом заряде")
	}
	c.s.Battery = power.Battery{Source: "ac", Percent: -1}
	c.exe = ""
	for _, command := range []string{"start", "confirm", "mainnet", "shell"} {
		if err := c.Do(command, ""); err == nil {
			t.Fatalf("небезопасная команда %q", command)
		}
	}
	if c.Read().Task != "" || c.Read().Config.Resume {
		t.Fatal("побочные эффекты после отказа")
	}
}

func TestSpace(t *testing.T) {
	for _, test := range []struct {
		free, required int64
		ok             bool
	}{
		{-1, reserve, false}, {0, reserve, false}, {reserve - 1, reserve, false}, {reserve, reserve, true},
		{reserve + 100, reserve + 101, false}, {reserve + 102, reserve + 101, true},
	} {
		if err := checkSpace(test.free, test.required); (err == nil) != test.ok {
			t.Errorf("free=%d required=%d err=%v", test.free, test.required, err)
		}
	}
}

func TestStopDuringRetry(t *testing.T) {
	c := authorizedNode(t)
	c.delays = []time.Duration{time.Hour}
	var calls atomic.Int32
	c.run = func(context.Context, string, string, int, func(string)) error {
		calls.Add(1)
		return errors.New("имитация отказа")
	}
	if err := c.Do("start", ""); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, c, "retry")
	if err := c.Do("stop", ""); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, c, "idle")
	if calls.Load() != 1 || st.Config.Resume || st.Task != "" || st.Problem != "" {
		t.Fatalf("повтор не отменён: %+v", st)
	}
}

func TestBoundedRecovery(t *testing.T) {
	c := authorizedNode(t)
	c.delays = []time.Duration{time.Millisecond, 2 * time.Millisecond}
	var calls atomic.Int32
	c.run = func(context.Context, string, string, int, func(string)) error {
		calls.Add(1)
		return errors.New("имитация отказа")
	}
	if err := c.Do("start", ""); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, c, "idle")
	if calls.Load() != 3 || st.Try != 2 || st.Problem == "" || st.Config.Resume {
		t.Fatalf("ожидали две повторные попытки, вызовов %d, состояние %+v", calls.Load(), st)
	}
}

func TestManualStopReleasesNode(t *testing.T) {
	c := authorizedNode(t)
	launched, released := make(chan struct{}), make(chan struct{})
	c.run = func(ctx context.Context, _ string, _ string, _ int, _ func(string)) error {
		close(launched)
		<-ctx.Done()
		close(released)
		return ctx.Err()
	}
	if err := c.Do("start", ""); err != nil {
		t.Fatal(err)
	}
	select {
	case <-launched:
	case <-time.After(3 * time.Second):
		t.Fatal("процесс не запустился")
	}
	if err := c.Do("stop", ""); err != nil {
		t.Fatal(err)
	}
	state := waitPhase(t, c, "idle")
	select {
	case <-released:
	default:
		t.Fatal("статус сброшен до остановки процесса")
	}
	if state.Config.Resume || state.Task != "" || state.Problem != "" {
		t.Fatal("остались признаки работающего узла")
	}
	c.Close()
	if err := c.Do("start", ""); err == nil {
		t.Fatal("запуск после выхода")
	}
	data, err := os.ReadFile(filepath.Join(c.home, "config.json"))
	var disk Config
	if err != nil || json.Unmarshal(data, &disk) != nil || disk.Resume {
		t.Fatal("при новом входе узел запустится вопреки ручной остановке")
	}
}

func TestOccupiedRPC(t *testing.T) {
	c := authorizedNode(t)
	addr := fmt.Sprintf("127.0.0.1:%d", rpcPort)
	external, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Skip(err)
	}
	defer external.Close()
	var calls atomic.Int32
	c.run = func(context.Context, string, string, int, func(string)) error {
		calls.Add(1)
		return nil
	}
	if err := c.Do("start", ""); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, c, "idle")
	if st.Problem == "" || calls.Load() != 0 || st.Config.Resume {
		t.Fatal("контроллер попытался занять чужой порт")
	}
	probe, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal("чужой сервис остановлен")
	}
	probe.Close()
}

func readyForBaking(t *testing.T) *Controller {
	t.Helper()
	c := testController(t)
	const address = "tz1burnburnburnburnburnburnburjAYjjX"
	const consensus = "tz1VSUr8wwNhLAzempoch5d6hLRiTh8Cjcjb"
	if !account.Valid(address) || !account.Valid(consensus) {
		t.Fatal("некорректные данные теста")
	}
	c.s.Config.Address = address
	c.s.Task = "node"
	c.s.Phase = "ready"
	c.s.Node = octez.Status{ChainID: octez.ChainID, Synced: true, HeadTime: time.Now(), Level: 185}
	c.s.Report = &account.Report{Address: address, Consensus: consensus, Delegate: "active", Ready: true}
	c.s.Signer = "ready"
	c.s.DAL = "ready"
	c.s.DALPeers = 2
	c.stopAux = func() {}
	return c
}

func TestSigningInterlocks(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Controller)
		vote   string
	}{
		{"DAL offline", func(c *Controller) { c.s.DAL = "waiting"; c.s.DALPeers = 0 }, "confirmed:pass"},
		{"DAL stopped", func(c *Controller) { c.stopAux = nil }, "confirmed:pass"},
		{"signer offline", func(c *Controller) { c.s.Signer = "unavailable" }, "confirmed:pass"},
		{"signer unknown", func(c *Controller) { c.s.Signer = "unknown" }, "confirmed:pass"},
		{"missing consensus key", func(c *Controller) { c.s.Report.Consensus = "" }, "confirmed:pass"},
		{"manager key", func(c *Controller) { c.s.Report.Consensus = c.s.Config.Address }, "confirmed:pass"},
		{"manager as companion", func(c *Controller) { c.s.Report.Companion = c.s.Config.Address }, "confirmed:pass"},
		{"duplicate signer", func(c *Controller) { c.stopSigning = func() {} }, "confirmed:pass"},
		{"foreign chain", func(c *Controller) { c.s.Node.ChainID = "NetXdQprcVkpaWU" }, "confirmed:pass"},
		{"stale head", func(c *Controller) { c.s.Node.HeadTime = time.Now().Add(-2 * time.Minute) }, "confirmed:pass"},
		{"no rights", func(c *Controller) { c.s.Report.Ready = false }, "confirmed:pass"},
		{"vote not confirmed", func(c *Controller) {}, "pass"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := readyForBaking(t)
			test.change(c)
			if err := c.Do("bake", test.vote); err == nil || c.Read().Baker != "off" {
				t.Fatal("подписание разрешено при нарушении условий")
			}
		})
	}
}

func TestWakeInvalidatesSigningState(t *testing.T) {
	c := readyForBaking(t)
	session, cancel := context.WithCancel(c.ctx)
	defer cancel()
	c.stopSigning = cancel
	c.mu.Lock()
	c.wakeLocked()
	c.mu.Unlock()
	s := c.Read()
	if session.Err() == nil || s.Phase != "reconnect" || s.DAL == "ready" || s.Report != nil || s.Signer != "unknown" || s.Node.Synced || s.Node.Level != 0 || s.ServiceError == "" {
		t.Fatalf("пробуждение сохранило устаревшие состояния: %+v", s)
	}
	select {
	case <-c.check:
	default:
		t.Fatal("проверка подключения не запрошена")
	}
}

func TestReviewFailureStopsSigning(t *testing.T) {
	c := readyForBaking(t)
	session, stop := context.WithCancel(c.ctx)
	defer stop()
	c.stopSigning = stop
	ctx, cancel := context.WithCancel(c.ctx)
	cancel()
	c.review(ctx, c.s.Config.Address, c.s.Config.Root, c.exe)
	state := c.Read()
	if session.Err() == nil || state.Signer == "ready" || state.Report != nil || state.ServiceError == "" {
		t.Fatal("после сбоя повторной проверки сохранено разрешение на подписание")
	}
}
