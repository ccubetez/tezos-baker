package octez

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Запуск настоящего Octez только по явной команде. Данные в одноразовой папке.
func TestRealShadownet(t *testing.T) {
	if os.Getenv("BAKER_TEST_OCTEZ") != "1" {
		t.Skip("Нужны Octez, Sapling и BAKER_TEST_OCTEZ=1")
	}
	exe, version, err := Detect(os.Getenv("BAKER_TEST_BIN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Octez", version)
	dir := filepath.Join(t.TempDir(), "node")
	port := availablePort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, exe, dir, port, func(s string) { t.Log(s) }) }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			t.Fatalf("узел остановлен до проверки RPC: %v", err)
		case <-ticker.C:
			st, err := Probe(ctx, port)
			if err != nil {
				continue
			}
			t.Logf("RPC %+v", st)
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("остановка: %v", err)
			}
			if st.ChainID != ChainID {
				t.Fatal(st)
			}
			if c, err := net.DialTimeout("tcp4", (&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}).String(), time.Second); err == nil {
				c.Close()
				t.Fatal("RPC продолжает слушать после остановки")
			}
			return
		}
	}
}

func availablePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}
