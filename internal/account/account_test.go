package account

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/octez"
)

// Публичные тестовые адреса и хеш из RPC Shadownet, без ключей.
const (
	testAddr  = "tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M"
	testKey   = "tz4Eis3WVYGQZLsTq2TY71q3zEFWWfWHk8Gb"
	blockHash = "BMAru942aF3wWfbeLLWJ4DqLKXJh3JsjQ6WShU1PsoXTKPiUQcn"
)

func TestValid(t *testing.T) {
	for _, s := range []string{testAddr, "tz2XeDKArj2fSgifW45H1AneEzR4FQrvp5Q1", "tz3iRVQmTjCuZP7ewsUdtxgUWCs7G2HHWzw6", testKey} {
		if !Valid(s) {
			t.Errorf("valid address rejected %s", s)
		}
	}
	for _, s := range []string{"", "KT1" + testAddr[3:], testAddr + " ", testAddr[:35] + "N", testAddr[:12] + "0" + testAddr[13:], testAddr[:35]} {
		if Valid(s) {
			t.Errorf("invalid address accepted %s", s)
		}
	}
}

func TestAmount(t *testing.T) {
	for s, want := range map[string]string{"0": "0", "1": "0.000001", "7500000": "7.5", "2000000000": "2000", "9007199254740997": "9007199254.740997", "?": "", "-3": "", "": ""} {
		if _, got := amount(s); got != want {
			t.Errorf("%s: got %q", s, got)
		}
	}
}
func loopback(t *testing.T, fn http.HandlerFunc) int {
	t.Helper()
	srv := httptest.NewServer(fn)
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().(*net.TCPAddr).Port
}
func testNetwork(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/chains/main/blocks/genesis/hash":
		fmt.Fprintf(w, "%q", octez.Genesis)
	case "/chains/main/chain_id":
		fmt.Fprintf(w, "%q", octez.ChainID)
	default:
		http.NotFound(w, r)
	}
}

func fixture(t *testing.T, replacements map[string]string) int {
	data := map[string]string{
		"/context/constants":     `{"minimal_stake":"5000000000","minimal_frozen_stake":"700000000","consensus_key_activation_delay":2,"minimal_block_delay":"6","blocks_per_cycle":100}`,
		"/helpers/current_level": `{"level":400,"cycle":3,"cycle_position":99}`,
		"/protocols":             testProtocols,
		"/context/contracts/" + testAddr + "/manager_key": strconv.Quote(bindTestManager),
		"/context/contracts/" + testAddr:                  `{"balance":"1130201","delegate":"` + testAddr + `"}`,
		"/context/delegates/" + testAddr:                  `{"deactivated":false,"is_forbidden":false,"own_staked":"700000000","baking_power":"5000000000","participation":{"missed_levels":0},"dal_participation":{"delegate_attested_dal_slots":15,"delegate_attestable_dal_slots":20},"consensus_key":{"active":{"pkh":"` + testKey + `","pk":"` + walletPK + `"}},"companion_key":{"active":null}}`,
		"/helpers/attestation_rights":                     `[{"level":401,"delegates":[{"delegate":"` + testKey + `"}]},{"level":402,"delegates":[{"delegate":"` + testAddr + `"}],"estimated_time":"2026-12-15T08:23:00Z"}]`,
		"/helpers/baking_rights":                          `[{"level":405,"delegate":"` + testAddr + `","round":0}]`,
		"~2/operations/0":                                 `[{"chain_id":"` + octez.ChainID + `","contents":[{"kind":"attestations_aggregate","consensus_content":{"level":397},"metadata":{"committee":[{"delegate":"` + testAddr + `"}]}}]}]`,
		"~3/operations/0":                                 "[]", "~4/operations/0": "[]",
	}
	for k, v := range replacements {
		data[k] = v
	}
	return loopback(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write attempt")
		}
		switch r.URL.Path {
		case "/chains/main/chain_id", "/chains/main/blocks/genesis/hash":
			testNetwork(w, r)
		case "/chains/main/blocks/head/header":
			fmt.Fprintf(w, `{"chain_id":%q,"level":400,"hash":%q,"protocol":%q,"timestamp":"2026-12-15T08:22:00Z"}`, octez.ChainID, blockHash, BindProtocol)
		default:
			p := strings.TrimPrefix(r.URL.Path, "/chains/main/blocks/"+blockHash)
			if p != "/helpers/current_level" && strings.HasPrefix(p, "/helpers/") && (r.URL.Query().Get("delegate") != testAddr || len(r.URL.Query()["level"]) != horizon) {
				t.Error("bad rights query")
			}
			if v, ok := data[p]; ok {
				io.WriteString(w, v)
			} else {
				http.NotFound(w, r)
			}
		}
	})
}
func TestInspect(t *testing.T) {
	r, err := Inspect(t.Context(), fixture(t, nil), testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Ready || r.Level != 400 || r.Delegate != "active" || r.Missed != 0 || r.DAL != "15 из 20 слотов за цикл" || r.MinimumStake != "700" || r.MinimumPower != "5000" || r.Staked != "700" || r.Power != "5000" || r.Balance != "1.130201" || r.Consensus != testKey || r.Companion != "" || !strings.Contains(r.Hint, "tz4") || !strings.Contains(r.Next, "402") || r.EvidenceLevel != 397 || !strings.Contains(r.Evidence, "в блок 398") {
		t.Fatalf("bad report: %+v", r)
	}
}
func TestThresholdsAndEvidence(t *testing.T) {
	for _, v := range []string{
		`{"own_staked":"699999999","baking_power":"6000000000","deactivated":false,"is_forbidden":false}`,
		`{"own_staked":"900000000","baking_power":"4999999999","deactivated":false,"is_forbidden":false}`,
		`{"own_staked":"999000000","baking_power":"8000000000","deactivated":true,"is_forbidden":false}`,
		`{"own_staked":"999000000","baking_power":"8000000000","deactivated":false,"is_forbidden":true}`,
		`{"deactivated":false}`,
	} {
		r, err := Inspect(t.Context(), fixture(t, map[string]string{
			"/context/delegates/" + testAddr: v,
			"~2/operations/0":                `[{"chain_id":"` + octez.ChainID + `","contents":[{"kind":"preattestation","level":397,"metadata":{"delegate":"` + testAddr + `"}},{"kind":"attestation","level":396,"metadata":{"delegate":"` + testAddr + `"}}]}]`,
		}), testAddr)
		if err != nil || r.Ready || r.Missed != -1 || r.Evidence != "" {
			t.Errorf("bad status %+v / %v", r, err)
		}
	}
}
func TestRegistrationAndDirectEvidence(t *testing.T) {
	r, err := Inspect(t.Context(), fixture(t, map[string]string{
		"/context/contracts/" + testAddr: `{"balance":"0"}`,
	}), testAddr)
	if err != nil || r.Ready || r.Delegate != "none" || r.Evidence != "" || r.Next != "" || r.Balance != "0" {
		t.Errorf("nondelegate %+v / %v", r, err)
	}
	r, err = Inspect(t.Context(), fixture(t, map[string]string{
		"~2/operations/0": `[{"chain_id":"` + octez.ChainID + `","contents":[{"kind":"attestation_with_dal","level":397,"metadata":{"delegate":"` + testAddr + `"}}]}]`,
	}), testAddr)
	if err != nil || !strings.Contains(r.Evidence, "397") {
		t.Errorf("missing evidence %+v / %v", r, err)
	}
}
func TestWrongNetworkAndRedirect(t *testing.T) {
	var calls atomic.Int32
	port := loopback(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); fmt.Fprint(w, `"NetXdQprcVkpaWU"`) })
	if _, err := Inspect(t.Context(), port, testAddr); !errors.Is(err, invalidNetwork) || calls.Load() != 1 {
		t.Errorf("wrong chain %v", err)
	}
	p := loopback(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, string(endpoint(port)), 302) })
	if _, err := Inspect(t.Context(), p, testAddr); err == nil || calls.Load() != 1 {
		t.Error("redirect followed")
	}
	if _, err := Inspect(t.Context(), port, "not-an-address"); err == nil || calls.Load() != 1 {
		t.Error("invalid address sent")
	}
}
func TestProbeDAL(t *testing.T) {
	for _, s := range []struct {
		body  string
		count int
	}{{"[]", 0}, {`[{"point":"127.0.0.1:2345"}]`, 1}, {"null", -1}, {"{}", -1}, {"[{}]", -1}} {
		p := loopback(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RequestURI() != "/p2p/points/info?connected" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, s.body)
		})
		n, e := ProbeDAL(t.Context(), p)
		if n != s.count || (n < 0) != (e != nil) {
			t.Errorf("%s %d %v", s.body, n, e)
		}
	}
}
func TestDALCancelAndUnknownDirectory(t *testing.T) {
	port := loopback(t, testNetwork)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dalport := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	root := t.TempDir()
	exe := filepath.Join(root, "octez-dal-node")
	if err = os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > args\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if got, e := DetectDAL(filepath.Join(root, "octez-node")); got != exe || e != nil {
		t.Fatal(got, e)
	}
	if err = RunDAL(t.Context(), exe, root, testAddr, port, dalport, nil); err == nil {
		t.Fatal("unmanaged directory reused")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	dir := filepath.Join(root, "managed")
	done := make(chan error, 1)
	go func() { done <- RunDAL(ctx, exe, dir, testAddr, port, dalport, nil) }()
	for {
		a, err := os.ReadFile(filepath.Join(dir, "args"))
		if err == nil && strings.Contains(string(a), "--public-addr=127.0.0.1:11732") {
			if !strings.Contains(string(a), "--rpc-addr=127.0.0.1:"+strconv.Itoa(dalport)) {
				t.Errorf("unsafe args: %s", a)
			}
			break
		}
		select {
		case <-time.After(5 * time.Millisecond):
		case e := <-done:
			t.Fatalf("early exit %v", e)
		}
	}
	cancel()
	if err = <-done; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if err = RunDAL(t.Context(), exe, dir, testKey, port, dalport, nil); err == nil {
		t.Fatal("wrong delegate accepted")
	}
}

// Не отправляем запросы в P2P. Проверяем создание профиля и остановку
// настоящего процесса DAL до получения им параметров сети.
func TestRealDALWithLocalStub(t *testing.T) {
	if os.Getenv("BAKER_TEST_DAL") != "1" {
		t.Skip("Нужны octez-dal-node и BAKER_TEST_DAL=1")
	}
	exe, err := DetectDAL(filepath.Join(os.Getenv("BAKER_TEST_BIN"), "octez-node"))
	if err != nil {
		t.Fatal(err)
	}
	reached := make(chan struct{}, 1)
	p := loopback(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chains/main/chain_id" || r.URL.Path == "/chains/main/blocks/genesis/hash" {
			testNetwork(w, r)
			return
		}
		select {
		case reached <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-time.After(15 * time.Second):
		}
	})
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dalport := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "dal")
	done := make(chan error, 1)
	go func() { done <- RunDAL(ctx, exe, dir, testAddr, p, dalport, nil) }()
	select {
	case <-reached:
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case err := <-done:
		t.Fatalf("Процесс DAL не подключился к тестовому узлу: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"127.0.0.1:" + strconv.Itoa(dalport), string(endpoint(p)), testAddr} {
		if !strings.Contains(string(data), expected) {
			t.Fatalf("В конфигурации DAL нет %s", expected)
		}
	}
}

// Проверка чтения открытых данных через локальный RPC без ключей и подписания.
func TestLocalPublicDelegate(t *testing.T) {
	if os.Getenv("BAKER_TEST_LOCAL_RPC") != "1" {
		t.Skip("Нужен работающий узел Shadownet и BAKER_TEST_LOCAL_RPC=1")
	}
	const port = 18732
	report, err := Inspect(t.Context(), port, testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if report.Level <= 0 || report.Address != testAddr || report.MinimumStake == "" {
		t.Fatal("неполный ответ локального узла")
	}
	t.Log(report.Level, report.Delegate, report.Next, report.Evidence)
}
