package octez

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"baker/internal/chain"
)

// В тестах тот же бинарник принимает роль локального процесса Octez.
func TestMain(m *testing.M) {
	if os.Getenv("BAKER_MAINNET_FIXTURE") == "1" {
		if err := SelectNetwork("mainnet"); err != nil {
			panic(err)
		}
	}
	if filepath.Base(os.Args[0]) == "octez-node" && os.Getenv("BAKER_OCTEZ_FIXTURE") == "1" {
		fake(os.Args[1:])
		return
	}
	os.Exit(m.Run())
}

func fake(args []string) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	write := func(name, text string) { must(os.WriteFile(name, []byte(text), 0600)) }
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("39d08eee (2026-11-23 12:15:04 +0100) (Octez 26.0 (build: 0))")
		return
	}
	dir, err := os.Getwd()
	must(err)
	if !slices.Contains(args, dir) {
		panic("missing data dir")
	}
	switch args[0] {
	case "config":
		if args[1] != "init" || !slices.Contains(args, chain.Current().Name) || !slices.Contains(args, "rolling") {
			panic("unsafe config")
		}
		cfg := map[string]any{"data-dir": dir, "shell": map[string]string{"history_mode": "rolling"}}
		// В Octez 26 для встроенной сети Mainnet поле network пропущено.
		if chain.Current().Name != "mainnet" {
			cfg["network"] = "shadownet"
		}
		b, err := json.Marshal(cfg)
		must(err)
		write("config.json", string(b))
	case "identity":
		if _, e := os.Stat("identity.json"); !os.IsNotExist(e) {
			panic("existing identity")
		}
		write("identity.json", "fixture")
	case "run":
		if !slices.Contains(args, chain.Current().Name) || !slices.Contains(args, "127.0.0.1:18849") {
			panic("unsafe run")
		}
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt)
		write("started", "1")
		<-signals
		write("stopped", "1")
	case "snapshot":
		if args[1] != "import" || slices.Contains(args, "--no-check") || slices.Contains(args, "--force") || !slices.Contains(args, Genesis) || !slices.Contains(args, "--block") {
			panic("unsafe snapshot")
		}
		write("imported", "1")
	default:
		panic("unexpected command")
	}
}
func fixture(t *testing.T) (string, string) {
	t.Helper()
	t.Setenv("BAKER_OCTEZ_FIXTURE", "1")
	me, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	exe := filepath.Join(temp, "octez-node")
	if err := os.Symlink(me, exe); err != nil {
		t.Fatal(err)
	}
	return exe, filepath.Join(temp, "node with spaces")
}

func TestNodeLifecycle(t *testing.T) {
	exe, dir := fixture(t)
	path, version, err := Detect(filepath.Dir(exe))
	if err != nil || version != "26.0" || path != exe {
		t.Fatalf("%v %q %q", err, version, path)
	}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		done := make(chan error, 1)
		go func() { done <- Run(ctx, exe, dir, 18849, nil) }()
		started := filepath.Join(dir, "started")
		for {
			if _, err := os.Stat(started); err == nil {
				break
			}
			select {
			case err := <-done:
				cancel()
				t.Fatalf("stopped early: %v", err)
			case <-time.After(20 * time.Millisecond):
			}
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		for _, name := range []string{"started", "stopped"} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestRejectInvalidConfig(t *testing.T) {
	exe, dir := fixture(t)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, config := range []string{
		`{}`,
		fmt.Sprintf(`{"network":"mainnet","data-dir":%q}`, dir),
		fmt.Sprintf(`{"network":"shadownet","data-dir":%q,"rpc":{"listen-addrs":["0.0.0.0:8732"]}}`, dir),
		`{"network":"shadownet","data-dir":"/other"}`,
		fmt.Sprintf(`{"network":{"chain_name":"shadownet","genesis":{"block":"other"}},"data-dir":%q}`, dir),
	} {
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		if err := prepare(t.Context(), exe, dir, nil); !errors.Is(err, ErrWrongChain) {
			t.Fatal(config, err)
		}
	}
}
func TestSnapshotVerification(t *testing.T) {
	exe, dir := fixture(t)
	file := filepath.Join(filepath.Dir(dir), "snapshot")
	if err := os.WriteFile(file, []byte("snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Import(t.Context(), exe, dir, file, "--no-check", nil); err == nil {
		t.Fatal("invalid block")
	}
	if err := Import(t.Context(), exe, dir, file, Genesis, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "imported")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "store"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := Import(t.Context(), exe, dir, file, Genesis, nil); err == nil {
		t.Fatal("overwriting existing node")
	}
}
func TestSecretNotExposed(t *testing.T) {
	var l limited
	l.Write([]byte(strings.Repeat("x", 13000) + " PRIVATE_DATA"))
	if len(l) > 8192 || strings.Contains(reason(l, "Ошибка запуска").Error(), "PRIVATE_DATA") {
		t.Fatal("unsafe log")
	}
}
