package rewards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
)

const confirmHash = "oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd"
const confirmBlock = "BMAru942aF3wWfbeLLWJ4DqLKXJh3JsjQ6WShU1PsoXTKPiUQcn"
const confirmManager = "tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M"
const confirmOther = "tz4Eis3WVYGQZLsTq2TY71q3zEFWWfWHk8Gb"

type confirmationMock struct {
	ops          []map[string]any
	contents     []map[string]any
	lines        []Transfer
	local, index map[string]any
	batch        map[string]any
	minLevel     int64
}

func newConfirmationMock() *confirmationMock {
	stamp := time.Now().UTC().Truncate(time.Second)
	n := chain.Current()
	m := &confirmationMock{minLevel: 99, lines: []Transfer{{address, "1"}, {confirmOther, "3150001"}}}
	for i, line := range append([]Transfer{{}}, m.lines...) {
		kind := "transaction"
		if i == 0 {
			kind = "reveal"
		}
		op := map[string]any{"type": kind, "sender": map[string]string{"address": confirmManager}, "hash": confirmHash, "level": 100, "block": confirmBlock, "counter": 201 + i, "status": "applied"}
		row := map[string]any{"kind": kind, "source": confirmManager, "counter": strconv.Itoa(201 + i), "metadata": map[string]any{"operation_result": map[string]string{"status": "applied"}}}
		if i != 0 {
			amount, _ := strconv.ParseInt(line.Amount, 10, 64)
			op["target"] = map[string]string{"address": line.Address}
			op["amount"] = amount
			row["destination"], row["amount"] = line.Address, line.Amount
		}
		m.ops = append(m.ops, op)
		m.contents = append(m.contents, row)
	}
	m.batch = map[string]any{"chain_id": n.ID, "hash": confirmHash, "contents": m.contents}
	m.local = map[string]any{
		"/chains/main/chain_id":                                                   n.ID,
		"/chains/main/blocks/genesis/hash":                                        n.Genesis,
		"/chains/main/blocks/head/header":                                         map[string]any{"chain_id": n.ID, "level": 102, "timestamp": stamp, "protocol": account.BindProtocol},
		"/chains/main/is_bootstrapped":                                            map[string]any{"bootstrapped": true, "sync_state": "synced"},
		"/network/connections":                                                    []string{"peer"},
		"/chains/main/blocks/100/hash":                                            confirmBlock,
		"/chains/main/blocks/" + confirmBlock + "/operation_hashes/3":             []string{"other", confirmHash},
		"/chains/main/blocks/" + confirmBlock + "/operations/3/1?metadata=always": m.batch,
	}
	m.index = map[string]any{
		"/v1/head":                      map[string]any{"chainId": n.ID, "level": 102, "timestamp": stamp},
		"/v1/operations/" + confirmHash: m.ops,
	}
	return m
}

func (m *confirmationMock) status(values ...string) {
	for i, v := range values {
		m.ops[i]["status"] = v
		m.contents[i]["metadata"] = map[string]any{"operation_result": map[string]string{"status": v}}
	}
}

func (m *confirmationMock) check(t *testing.T, expected bool, want error) {
	t.Helper()
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, ok := m.local[r.URL.RequestURI()]
		if !ok || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(v)
	}))
	defer local.Close()
	port := local.Listener.Addr().(*net.TCPAddr).Port
	cl := &http.Client{Transport: responder(func(r *http.Request) (*http.Response, error) {
		v, ok := m.index[r.URL.RequestURI()]
		if !ok || r.Method != http.MethodGet || r.URL.Host != "api.shadownet.tzkt.io" || r.URL.Scheme != "https" || r.Body != nil {
			t.Fatalf("unexpected index request %s", r.URL)
		}
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return response(string(b))
	})}
	ok, err := confirmPayout(t.Context(), cl, "shadownet", confirmManager, confirmHash, m.lines, port, m.minLevel)
	if ok != expected || !errors.Is(err, want) {
		t.Fatalf("confirmation = %v, %v; want %v, %v", ok, err, expected, want)
	}
}

func TestConfirmPayout(t *testing.T) {
	newConfirmationMock().check(t, true, nil)
	m := newConfirmationMock()
	m.index["/v1/operations/"+confirmHash] = []any{m.ops[2], m.ops[1]}
	m.batch["contents"] = m.contents[1:]
	m.check(t, true, nil)
	m.status("backtracked", "failed", "skipped")
	m.check(t, false, ErrFailed)
	m.status("backtracked", "backtracked", "failed")
	m.check(t, false, ErrFailed)
	m.contents[2]["amount"] = "42"
	m.check(t, false, ErrInvalid)
	m = newConfirmationMock()
	m.status("backtracked", "failed", "skipped")
	m.check(t, false, ErrFailed)
	m.status("failed", "skipped", "skipped")
	m.check(t, false, ErrFailed)
}

func TestConfirmPayoutWaits(t *testing.T) {
	m := newConfirmationMock()
	m.index["/v1/operations/"+confirmHash] = []any{}
	m.check(t, false, nil)
	m = newConfirmationMock()
	m.index["/v1/head"].(map[string]any)["level"] = 101
	m.check(t, false, nil)
	m = newConfirmationMock()
	m.local["/chains/main/blocks/head/header"].(map[string]any)["level"] = 101
	m.check(t, false, nil)
	m = newConfirmationMock()
	delete(m.local, "/chains/main/blocks/100/hash")
	m.check(t, false, ErrUnavailable)
	m = newConfirmationMock()
	m.minLevel = 100
	m.check(t, false, ErrInvalid)
}

func TestConfirmPayoutGuards(t *testing.T) {
	for name, change := range map[string]func(*confirmationMock){
		"stale index": func(m *confirmationMock) {
			m.index["/v1/head"].(map[string]any)["timestamp"] = time.Now().Add(-time.Hour)
		},
		"index chain": func(m *confirmationMock) { m.index["/v1/head"].(map[string]any)["chainId"] = "NetXdQprcVkpaWU" },
		"local chain": func(m *confirmationMock) { m.local["/chains/main/chain_id"] = "NetXdQprcVkpaWU"; m.index = nil },
		"local sync":  func(m *confirmationMock) { m.local["/chains/main/is_bootstrapped"] = false; m.index = nil },
		"wrong block": func(m *confirmationMock) { m.local["/chains/main/blocks/100/hash"] = "wrong" },
		"duplicate hashes": func(m *confirmationMock) {
			m.local["/chains/main/blocks/"+confirmBlock+"/operation_hashes/3"] = []string{confirmHash, confirmHash}
		},
		"wrong hash":    func(m *confirmationMock) { m.batch["hash"] = "other" },
		"mismatch":      func(m *confirmationMock) { m.ops[0]["hash"] = "other" },
		"wrong network": func(m *confirmationMock) { m.batch["chain_id"] = "NetXdQprcVkpaWU" },
		"counter":       func(m *confirmationMock) { m.ops[1]["counter"] = 201 },
		"missing": func(m *confirmationMock) {
			m.batch["contents"] = m.contents[:2]
			m.index["/v1/operations/"+confirmHash] = m.ops[:2]
		},
		"duplicate": func(m *confirmationMock) {
			m.contents[2]["destination"] = address
			m.ops[2]["target"] = m.ops[1]["target"]
		},
		"unexpected":           func(m *confirmationMock) { m.ops[0]["type"] = "transaction"; m.contents[0]["kind"] = "transaction" },
		"wrong sender":         func(m *confirmationMock) { m.contents[2]["source"] = address },
		"wrong indexed sender": func(m *confirmationMock) { m.ops[2]["sender"] = map[string]string{"address": address} },
		"wrong indexed level":  func(m *confirmationMock) { m.ops[2]["level"] = 101 },
		"wrong amount":         func(m *confirmationMock) { m.ops[1]["amount"] = 2 },
		"noncanonical":         func(m *confirmationMock) { m.contents[1]["amount"] = "01" },
		"internal":             func(m *confirmationMock) { m.ops[1]["nonce"] = 0 },
		"no metadata":          func(m *confirmationMock) { delete(m.contents[2], "metadata") },
		"internals": func(m *confirmationMock) {
			m.contents[2]["metadata"].(map[string]any)["internal_operation_results"] = []any{1}
		},
		"implicit parameter": func(m *confirmationMock) { m.contents[1]["parameters"] = map[string]any{"entrypoint": "stake"} },
		"tzkt mismatch":      func(m *confirmationMock) { m.ops[1]["status"] = "failed" },
		"incomplete":         func(m *confirmationMock) { m.status("backtracked", "backtracked", "backtracked") },
		"mixed":              func(m *confirmationMock) { m.status("applied", "applied", "failed") },
		"unknown":            func(m *confirmationMock) { m.status("x", "failed", "skipped") },
	} {
		t.Run(name, func(t *testing.T) {
			m := newConfirmationMock()
			change(m)
			err := ErrInvalid
			switch name {
			case "index chain", "local chain", "wrong block":
				err = ErrNetwork
			case "local sync":
				err = ErrUnavailable
			case "stale index":
				err = ErrStale
			}
			m.check(t, false, err)
		})
	}
}

func TestConfirmPayoutInvalidInput(t *testing.T) {
	for i, lines := range [][]Transfer{nil, {{confirmManager, "1"}}, {{"invalid", "1"}}, {{address, "0"}}, {{address, "01"}}, {{address, "-2"}}, {{address, "1"}, {address, "1"}}, {{address, fmt.Sprint(maxSafe)}, {confirmOther, "1"}}, make([]Transfer, 41)} {
		if ok, err := ConfirmPayout(t.Context(), "shadownet", confirmManager, confirmHash, lines, 1, 1); !errors.Is(err, ErrInvalid) || ok {
			t.Fatalf("batch %d: %v, %v", i, ok, err)
		}
	}
	if ok, err := ConfirmPayout(t.Context(), "shadownet", confirmManager, strings.Repeat("x", 51), newConfirmationMock().lines, 1, 1); !errors.Is(err, ErrInvalid) || ok {
		t.Fatal(ok, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if ok, err := ConfirmPayout(ctx, "shadownet", confirmManager, confirmHash, newConfirmationMock().lines, 1, 1); !errors.Is(err, ErrUnavailable) || ok {
		t.Fatal(ok, err)
	}
}
