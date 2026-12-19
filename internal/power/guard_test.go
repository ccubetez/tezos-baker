package power

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestGuardPolicy(t *testing.T) {
	var acquired int
	g := Guard{acquire: func() (*inhibitor, error) {
		acquired++
		return logindLock(exec.Command("/bin/cat"))
	}}
	defer g.Close()
	check := func(want string, work bool, policy, source string, pct int) {
		t.Helper()
		status, detail := g.Update(work, policy, Battery{source, pct})
		if status != want || detail == "" {
			t.Fatalf("want %s, got %s (%s)", want, status, detail)
		}
	}
	check("off", false, "always", "ac", 95)
	check("off", true, "off", "ac", 95)
	check("off", true, "invalid", "ac", 95)
	check("waiting", true, "ac", "unknown", -1)
	check("waiting", true, "ac", "battery", 14)
	check("active", true, "ac", "ac", 97)
	first := g.lock
	check("active", true, "ac", "ac", 100)
	if acquired != 1 {
		t.Fatal("duplicate inhibitor")
	}
	check("waiting", true, "ac", "battery", 98)
	if !first.exited() {
		t.Fatal("inhibitor leaked on battery")
	}
	check("active", true, "always", "battery", 10)
	check("waiting", true, "always", "battery", 5)
	check("active", true, "always", "unknown", -1)
	last := g.lock
	check("off", false, "always", "ac", 95)
	if !last.exited() {
		t.Fatal("inhibitor leaked on idle")
	}
	g.Close()
}

func TestRefusalWithCooldown(t *testing.T) {
	var attempts int
	g := Guard{acquire: func() (*inhibitor, error) {
		attempts++
		return logindLock(exec.Command("/usr/bin/false"))
	}}
	defer g.Close()
	for i := 0; i < 5; i++ {
		status, detail := g.Update(true, "ac", Battery{"ac", -1})
		if status != "failed" || detail == "" {
			t.Fatalf("false success on refusal: %q, %q", status, detail)
		}
	}
	if attempts != 1 {
		t.Fatalf("retried %d times", attempts)
	}
	g.retryAfter = time.Now().Add(-time.Second)
	g.Update(true, "ac", Battery{"ac", -1})
	if attempts != 2 {
		t.Fatal("did not retry")
	}
}

func TestHelperExitDetected(t *testing.T) {
	g := Guard{acquire: func() (*inhibitor, error) {
		return logindLock(exec.Command("/bin/cat"))
	}}
	defer g.Close()
	if s, _ := g.Update(true, "always", Battery{}); s != "active" {
		t.Fatal("failed to acquire")
	}
	_ = g.lock.cmd.Process.Kill()
	<-g.lock.done
	if s, _ := g.Update(true, "always", Battery{}); s != "failed" {
		t.Fatal("guard ignored dead helper")
	}
}

// Отдельный процесс имитирует logind. При падении контроллера у него
// должен случиться EOF без команды остановки со стороны теста.
func TestCrashRelease(t *testing.T) {
	switch os.Getenv("BAKER_TEST_LOCK_HELPER") {
	case "echo":
		if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
			os.Exit(1)
		}
		if err := os.WriteFile(os.Getenv("BAKER_TEST_LOCK_RELEASE"), []byte("released"), 0600); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "controller":
		child := exec.Command(os.Args[0], "-test.run=^TestCrashRelease$")
		child.Env = append(os.Environ(), "BAKER_TEST_LOCK_HELPER=echo")
		lock, err := logindLock(child)
		if err != nil || lock.exited() {
			os.Exit(3)
		}
		// os.Exit пропускает defer, как при аварийном завершении.
		os.Exit(0)
	}
	marker := filepath.Join(t.TempDir(), "eof")
	child := exec.Command(os.Args[0], "-test.run=^TestCrashRelease$")
	child.Env = append(os.Environ(), "BAKER_TEST_LOCK_HELPER=controller", "BAKER_TEST_LOCK_RELEASE="+marker, "GORACE=atexit_sleep_ms=0")
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("failed to start controller: %v %s", err, out)
	}
	end := time.Now().Add(4 * time.Second)
	for time.Now().Before(end) {
		if data, err := os.ReadFile(marker); err == nil && string(data) == "released" {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("pipe remained open after controller crash")
}

func TestMacAssertionBelongsToHelper(t *testing.T) {
	report := "   pid 411(caffeinate): [0x01] 00:01:34 PreventUserIdleSystemSleep named: caffeinate\n  pid 42(caffeinate): [0x03] 00:00:11 PreventUserIdleDisplaySleep"
	if !hasAssertion(report, 411) || hasAssertion(report, 41) || hasAssertion(report, 42) || hasAssertion(report, 0) {
		t.Fatal("wrong assertion owner")
	}
}

func TestSystemLock(t *testing.T) {
	if os.Getenv("BAKER_TEST_POWER") != "1" {
		t.Skip("set BAKER_TEST_POWER=1 for native sleep inhibition test")
	}
	var g Guard
	defer g.Close()
	state, msg := g.Update(true, "always", Read())
	t.Logf("%s (%s)", state, msg)
	if state != "active" {
		t.Fatal("host refused or cannot verify power assertion")
	}
	lock := g.lock
	if os.Getenv("BAKER_TEST_LOCK_HELPER") == "native" {
		fmt.Println(lock.cmd.Process.Pid)
		os.Exit(0)
	}
	g.Close()
	if !lock.exited() {
		t.Fatal("leaked helper")
	}
	// Повторяем с аварийным выходом, без вызова Close.
	child := exec.Command(os.Args[0], "-test.run=^TestSystemLock$")
	child.Env = append(os.Environ(), "BAKER_TEST_LOCK_HELPER=native")
	out, err := child.Output()
	if err != nil {
		t.Fatalf("failed to start native test process: %v %s", err, out)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || pid <= 1 {
		t.Fatalf("invalid helper pid: %q", out)
	}
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("inhibitor process survived controller crash")
}

func TestGuardManualRetry(t *testing.T) {
	var count int
	g := Guard{acquire: func() (*inhibitor, error) {
		count++
		if count == 1 {
			return logindLock(exec.Command("/usr/bin/false"))
		}
		return logindLock(exec.Command("/bin/cat"))
	}}
	defer g.Close()
	check := func(want string) {
		t.Helper()
		if status, _ := g.Update(true, "ac", Battery{"ac", 90}); status != want {
			t.Fatal(status)
		}
	}
	check("failed")
	check("failed")
	g.Retry()
	check("active")
	lock := g.lock
	g.Retry()
	check("active")
	if lock != g.lock || count != 2 {
		t.Fatal("лишний запуск")
	}
}
