package control

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/octez"
)

func TestHealthProbePortConflicts(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	s := State{Phase: "idle", DAL: "off"}
	v := probeHealthAt(t.Context(), s, "", port, port, port, port)
	if v.RPC != "busy" || v.DAL != "busy" || v.P2P != "busy" || v.Signer != "" || v.Binary != "" {
		t.Fatal(v)
	}
	listener.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second))
	c, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(time.Second))
	if n, err := c.Read(make([]byte, 1)); n > 0 || err != io.EOF {
		t.Fatal("диагностика отправила данные чужой службе")
	}
	spare, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	free := spare.Addr().(*net.TCPAddr).Port
	spare.Close()
	v = probeHealthAt(t.Context(), s, "", free, free, port, free)
	if v.RPC != "free" || v.DAL != "free" || v.P2P != "free" {
		t.Fatal("свободный запасной порт", v)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if v = probeHealth(cancelled, s, ""); v != (healthProbeResult{DALPeers: -1}) {
		t.Fatal("отмена проверки", v)
	}
}

func TestHealthProbeLoopback(t *testing.T) {
	for _, mode := range []string{"ready", "sync", "wrong", "offline", "unavailable", "redirect", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("запрос на запись: %s", r.Method)
				}
				if r.URL.Path == "/other" {
					t.Error("переход по ссылке")
				}
				switch mode {
				case "timeout":
					<-r.Context().Done()
					return
				case "redirect":
					http.Redirect(w, r, "/other", http.StatusFound)
					return
				case "unavailable":
					w.Write([]byte("invalid-json"))
					return
				}
				e := json.NewEncoder(w)
				switch r.URL.RequestURI() {
				case "/chains/main/chain_id":
					e.Encode(octez.ChainID)
				case "/chains/main/blocks/genesis/hash":
					if mode == "wrong" {
						e.Encode("wrong-genesis")
					} else {
						e.Encode(octez.Genesis)
					}
				case "/chains/main/blocks/head/header":
					e.Encode(map[string]any{"chain_id": octez.ChainID, "timestamp": time.Now(), "protocol": account.BindProtocol, "level": 654})
				case "/chains/main/is_bootstrapped":
					e.Encode(map[string]any{"bootstrapped": mode != "sync", "sync_state": "synced"})
				case "/network/connections":
					e.Encode([]int{1, 2, 3})
				case "/p2p/points/info?connected":
					if mode == "offline" {
						e.Encode([]int{})
					} else {
						e.Encode([]map[string]string{{"point": "127.0.0.1:9000"}})
					}
				default:
					t.Error(r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			port := server.Listener.Addr().(*net.TCPAddr).Port
			s := State{Task: "node", Phase: "ready", DAL: "ready"}
			ctx := t.Context()
			if mode == "timeout" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 200*time.Millisecond)
				defer cancel()
			}
			v := probeHealthAt(ctx, s, "", port, port, port, port)
			if v.P2P != "" || v.Signer != "" {
				t.Fatal(v)
			}
			switch mode {
			case "timeout", "unavailable", "redirect":
				if v.RPC != "unavailable" || v.DAL != "unavailable" || v.DALPeers != -1 {
					t.Fatal(v)
				}
			case "wrong":
				if v.RPC != "wrong" || v.Node != (octez.Status{}) {
					t.Fatal(v)
				}
			case "offline":
				if v.DAL != "offline" || v.DALPeers != 0 {
					t.Fatal(v)
				}
			default:
				if v.RPC != "ok" || v.Node.Synced != (mode == "ready") || v.Node.Level != 654 || v.Node.Peers != 3 ||
					v.DAL != "ok" || v.DALPeers != 1 {
					t.Fatal(v)
				}
			}
		})
	}
}

func TestHealthProbeBinaryDoesNotExecute(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "octez-node")
	if err := os.WriteFile(path, []byte("#!/bin/sh\ntouch \"$(dirname \"$0\")/ran\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s := State{Task: "node", Phase: "starting"}
	if v := probeHealth(t.Context(), s, path); v.Binary != "ok" || v.RPC != "" {
		t.Fatal(v)
	}
	if _, err := os.Stat(filepath.Join(dir, "ran")); !os.IsNotExist(err) {
		t.Fatal("узел запущен во время проверки")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if v := probeHealth(t.Context(), s, path); v.Binary != "missing" {
		t.Fatal(v)
	}
}

func TestHealthSignerEligibility(t *testing.T) {
	s := State{
		Phase: "ready", NetworkID: octez.ChainID,
		Config:        Config{Network: "shadownet", Address: walletManager},
		Node:          octez.Status{ChainID: octez.ChainID, HeadTime: time.Now(), Synced: true},
		Report:        &account.Report{Address: walletManager, HeadTime: time.Now(), Delegate: "active", Ready: true, Consensus: walletOther},
		LocalKey:      account.LocalKey{State: "ready", Address: walletOther},
		ManagedSigner: "ready",
	}
	if !healthSignerExpected(s) {
		t.Fatal("ожидается локальный подписант")
	}
	s.Signer, s.ManagedSigner = "ready", "off"
	if !healthSignerExpected(s) {
		t.Fatal("ожидается внешний тестовый подписант")
	}
	for _, change := range []func(*State){
		func(s *State) { s.Config.WatchOnly = true },
		func(s *State) { s.Config.Network = "mainnet" },
		func(s *State) { s.NetworkID = "another-chain" },
		func(s *State) { s.Report.HeadTime = time.Now().Add(-2 * time.Minute) },
		func(s *State) { s.Node.Synced = false },
		func(s *State) { s.Report.Consensus = s.Config.Address },
		func(s *State) { s.Report.Delegate = "inactive" },
		func(s *State) { s.ManagedSigner = "ready"; s.LocalKey.Address = walletManager },
		func(s *State) { s.ManagedSigner = "starting" },
		func(s *State) { s.Signer = "unknown" },
		func(s *State) { s.Report = nil },
	} {
		copy, r := s, *s.Report
		copy.Report = &r
		change(&copy)
		if healthSignerExpected(copy) {
			t.Fatal("неожиданный запрос подписанту")
		}
	}
}
