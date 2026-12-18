package octez

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/platform"
)

// Сеть выбирается один раз, как при перезапуске приложения из селектора.
func TestMainnet(t *testing.T) {
	if os.Getenv("BAKER_MAINNET_FIXTURE") != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainnet$", "-test.v")
		cmd.Env = append(os.Environ(), "BAKER_MAINNET_FIXTURE=1")
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	n := chain.Current()
	if n.Name != "mainnet" || ChainID != "NetXdQprcVkpaWU" ||
		Genesis != "BLockGenesisGenesisGenesisGenesisGenesisf79b5d1CoW2" ||
		SelectNetwork("shadownet") == nil || ChainID != n.ID || Genesis != n.Genesis {
		t.Fatal("incorrect network", n)
	}
	t.Run("node", TestNodeLifecycle)
	t.Run("rpc", TestProbe)
	t.Run("import", TestSnapshotVerification)
	t.Run("rejectForeignProfile", func(t *testing.T) {
		exe, dir := fixture(t)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, fields := range []string{
			`"network":"shadownet"`,
			`"shell":{"history_mode":"rolling"}`,
			`"network":"mainnet","rpc":{"listen-addrs":["0.0.0.0:8732"]}`,
		} {
			cfg := fmt.Sprintf(`{"data-dir":%q,%s}`, dir, fields)
			path := filepath.Join(dir, "config.json")
			if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
				t.Fatal(err)
			}
			if err := prepare(t.Context(), exe, dir, nil); err != ErrWrongChain {
				t.Fatal(cfg, err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != cfg {
				t.Fatal("existing configuration changed")
			}
		}
	})
	t.Run("network", mainnetRPC)
	if bin := os.Getenv("BAKER_TEST_MAINNET_NODE_BIN"); bin != "" {
		if err := prepare(t.Context(), bin, filepath.Join(t.TempDir(), "node"), nil); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("BAKER_TEST_MAINNET_READONLY") == "1" {
		p, err := install.PlanSnapshot(t.Context())
		if err != nil {
			t.Error(err)
		} else {
			t.Log(p.Title, p.Hash, p.Size)
		}
		h, err := platform.FetchNetworkHead(t.Context())
		if err != nil {
			t.Error(err)
		} else {
			t.Log(h.Level, h.Source)
		}
	}
}

type mainnetTransport func(*http.Request) (*http.Response, error)

func (f mainnetTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func mainnetRPC(t *testing.T) {
	const (
		url    = "https://snapshots.tzinit.org/mainnet/rolling"
		hash   = "BL2PcywfffvUgd5n2e3vFA5jn8Nwm6YybFUECpfzogzPd9A6qzU"
		rpc    = "https://rpc.tzkt.io/mainnet/chains/main"
		backup = "https://rpc.tzbeta.net/chains/main"
	)
	prior := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prior })
	for _, ok := range []bool{true, false} {
		id := "NetXdQprcVkpaWU"
		if !ok {
			id = "NetXsqzbfFenSTS"
		}
		http.DefaultTransport = mainnetTransport(func(r *http.Request) (*http.Response, error) {
			res := &http.Response{StatusCode: 200, Header: make(http.Header)}
			var body string
			switch r.Method + " " + strings.SplitN(r.URL.String(), "?", 2)[0] {
			case "GET " + url + ".json":
				body = fmt.Sprintf(`{"snapshot_header":{"version":9,"chain_name":"TEZOS_MAINNET","mode":"rolling","block_hash":%q,"level":16253489}}`, hash)
			case "GET " + rpc + "/chain_id":
				body = fmt.Sprintf("%q", id)
			case "GET " + rpc + "/blocks/16253489/hash":
				body = fmt.Sprintf("%q", hash)
			case "HEAD " + url:
				res.ContentLength = 12446807552
				res.Header.Set("ETag", `"v1"`)
				res.Header.Set("X-Goog-Hash", "crc32c=LKPckQ==")
			case "GET " + rpc + "/blocks/head/header":
				res.StatusCode = http.StatusServiceUnavailable
			case "GET " + backup + "/blocks/head/header":
				body = fmt.Sprintf(`{"chain_id":%q,"level":16255278,"timestamp":%q}`, id, time.Now().UTC().Format(time.RFC3339))
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL)
				res.StatusCode = 404
			}
			res.Body = io.NopCloser(strings.NewReader(body))
			return res, nil
		})
		if status, _ := platform.Connection(t.Context(), ChainID); (status == "ok") != ok {
			t.Errorf("status: %s", status)
		}
		p, err := install.PlanSnapshot(t.Context())
		if (err == nil) != ok || ok && (p.Hash != hash || p.Size != 12446807552) {
			t.Errorf("plan: %+v, %v", p, err)
		}
		h, err := platform.FetchNetworkHead(t.Context())
		if (err == nil) != ok || ok && (h.Level != 16255278 || h.Source != "rpc.tzbeta.net") {
			t.Errorf("head: %+v, %v", h, err)
		}
	}
}
