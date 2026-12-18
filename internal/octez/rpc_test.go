package octez

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProbe(t *testing.T) {
	otherNetwork := "NetXdQprcVkpaWU"
	if ChainID == otherNetwork {
		otherNetwork = "NetXsqzbfFenSTS"
	}
	for _, tc := range []struct {
		name       string
		wrong      string
		stale      bool
		syncState  string
		wantErr    error
		wantSynced bool
		noPeers    bool
	}{
		{name: "ready", syncState: "synced", wantSynced: true},
		{name: "peer endpoint missing", syncState: "synced", wantSynced: true, noPeers: true},
		{name: "unreliable head", syncState: "synced", stale: true},
		{name: "stuck", syncState: "stuck"},
		{name: "lost connectivity", syncState: "synced", wrong: "peers"},
		{name: "wrong chain", wrong: "id", wantErr: ErrWrongChain},
		{name: "wrong genesis", wrong: "genesis", wantErr: ErrWrongChain},
		{name: "wrong head", wrong: "head", wantErr: ErrWrongChain},
		{name: "redirect", wrong: "redirect", wantErr: errRPC},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, gen, headID, ts := ChainID, Genesis, ChainID, time.Now().UTC()
			switch tc.wrong {
			case "id":
				id = otherNetwork
			case "genesis":
				gen = "foreign"
			case "head":
				headID = otherNetwork
			}
			if tc.stale {
				ts = ts.Add(-2 * time.Hour)
			}
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Error("unexpected write")
				}
				e := json.NewEncoder(w)
				switch r.URL.Path {
				case "/chains/main/chain_id":
					if tc.wrong == "redirect" {
						http.Redirect(w, r, "/fake", http.StatusFound)
						return
					}
					e.Encode(id)
				case "/chains/main/blocks/genesis/hash":
					e.Encode(gen)
				case "/chains/main/blocks/head/header":
					e.Encode(map[string]any{"level": 42, "protocol": "PTtest", "timestamp": ts, "chain_id": headID})
				case "/chains/main/is_bootstrapped":
					e.Encode(map[string]any{"bootstrapped": true, "sync_state": tc.syncState})
				case "/network/connections":
					if tc.noPeers {
						http.NotFound(w, r)
						return
					}
					if tc.wrong == "peers" {
						e.Encode([]any{})
						return
					}
					e.Encode([]any{1, 2})
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
				}
			}))
			defer s.Close()
			st, err := Probe(t.Context(), s.Listener.Addr().(*net.TCPAddr).Port)
			if !errors.Is(err, tc.wantErr) || st.Synced != tc.wantSynced {
				t.Fatalf("status=%+v err=%v", st, err)
			}
			wantPeers := 2
			if tc.wrong == "peers" {
				wantPeers = 0
			}
			if tc.noPeers {
				wantPeers = -1
			}
			if tc.wantErr == nil && (st.Peers != wantPeers || st.Level != 42 || st.Protocol != "PTtest" || !ts.Equal(st.HeadTime)) {
				t.Fatal(st)
			}
		})
	}
}
func TestProbeUnreachable(t *testing.T) {
	if _, err := Probe(context.Background(), availablePort(t)); !errors.Is(err, errRPC) {
		t.Fatal(err)
	}
}
