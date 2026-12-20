package services

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/octez"
)

// Публичная тестовая пара из контекста Shadownet. Ни одной подписи в тестах.
var consensus = key{"consensus", "tz4Eis3WVYGQZLsTq2TY71q3zEFWWfWHk8Gb", "BLpk1wPGEXanY3BQvnzXAy345QDn89aTDiNJ3f7VPWEpiegMbVdnwjKRsAH9NFEedezb5YdLRroE"}
var companion = key{"companion", "tz4T4PPnHPzqqgoKqvJY6SMQoypvL8jB96hy", "BLpk1pHmPVvFw2SzqYcpD5JAEnZpy7y6eEBpnwnrBEkgUDV5sePukVzDUC7muW1Gp8uhaFEb8hPB"}

func mockNode(t *testing.T, chain string) int {
	t.Helper()
	n := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("недопустимая операция", r.Method)
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/chains/main/chain_id":
			fmt.Fprintf(w, "%q", chain)
		case "/chains/main/blocks/genesis/hash":
			fmt.Fprintf(w, "%q", octez.Genesis)
		case "/chains/main/blocks/head/header":
			fmt.Fprintf(w, `{"chain_id":%q,"level":1,"protocol":"example","timestamp":%q}`, chain, time.Now().UTC().Format(time.RFC3339))
		case "/chains/main/is_bootstrapped":
			fmt.Fprint(w, `{"bootstrapped":true,"sync_state":"synced"}`)
		case "/network/connections":
			fmt.Fprint(w, `[{}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(n.Close)
	return n.Listener.Addr().(*net.TCPAddr).Port
}
func TestRequiresDedicatedKeys(t *testing.T) {
	for _, p := range [][2]string{{"invalid", ""}, {consensus.Address, ""}, {consensus.Address, consensus.Address}, {consensus.Address, "../../config"}, {consensus.Address, "tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M"}} {
		if _, err := endpoints(p[0], p[1]); err == nil {
			t.Fatal("небезопасные ключи", p)
		}
	}
	if k, err := endpoints(consensus.Address, companion.Address); err != nil || len(k) != 2 {
		t.Fatal("ключи tz4")
	}
	if k, err := endpoints("tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M", ""); err != nil || len(k) != 1 {
		t.Fatal("ключ tz1")
	}
}
func TestWrongChainBeforePrograms(t *testing.T) {
	port := mockNode(t, "NetXdQprcVkpaWU")
	err := Check(t.Context(), "/absent/octez-node", filepath.Join(t.TempDir(), "baker"), consensus.Address, companion.Address, port)
	if !errors.Is(err, octez.ErrWrongChain) {
		t.Fatal(err)
	}
}
func TestRefuseChangedSignerAndRedirect(t *testing.T) {
	var forwarded atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { forwarded.Add(1) }))
	defer other.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != "GET" {
			t.Error(req.Method)
		}
		if strings.HasSuffix(req.URL.Path, consensus.Address) {
			http.Redirect(w, req, other.URL, 302)
			return
		}
		fmt.Fprintf(w, `{"public_key":%q}`, consensus.Public)
	}))
	defer s.Close()
	for _, k := range []key{consensus, companion} {
		if _, err := readSigner(t.Context(), s.URL, k); !errors.Is(err, errSigner) {
			t.Fatal(err)
		}
	}
	if forwarded.Load() != 0 {
		t.Fatal("переход на другой адрес")
	}
}
func TestStateAndExclusiveLock(t *testing.T) {
	dir := t.TempDir()
	lk, err := reserve(dir, consensus.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	if other, e := reserve(dir, consensus.Address); e == nil {
		other.Close()
		t.Fatal("повторная блокировка")
	}
	keys := []key{consensus, companion}
	p, err := profile(t.Context(), dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(p, "secret_keys"))
	if err != nil || !strings.Contains(string(data), signer+"/"+consensus.Address) || strings.Contains(string(data), "unencrypted:") {
		t.Fatal("неверная ссылка на подписант")
	}
	if err = os.WriteFile(filepath.Join(p, "nonces"), []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = profile(t.Context(), dir, keys); err != nil {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(filepath.Join(p, "nonces")); e != nil || string(b) != "preserve" {
		t.Fatal("утрата состояния")
	}
	if err = os.WriteFile(filepath.Join(p, "secret_keys"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = profile(t.Context(), dir, keys); !errors.Is(err, errState) {
		t.Fatal("повреждённое состояние принято")
	}
}
func TestStopPairOnSignerLoss(t *testing.T) {
	dir := t.TempDir()
	port := mockNode(t, octez.ChainID)
	orig := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/authorized_keys" {
			fmt.Fprint(w, "{}")
			return
		}
		if r.Method == "GET" && r.URL.Path == "/keys/"+companion.Address {
			fmt.Fprintf(w, `{"public_key":%q}`, companion.Public)
			return
		}
		if r.Method != "GET" || r.URL.Path != "/keys/"+consensus.Address {
			t.Errorf("%s %s", r.Method, r.URL.Path)
			w.WriteHeader(405)
			return
		}
		fmt.Fprintf(w, `{"public_key":%q}`, consensus.Public)
	}))
	defer orig.Close()
	if err := healthy(t.Context(), orig.URL, []key{consensus}, port); err != nil {
		t.Fatal(err)
	}
	lk, err := reserve(dir, consensus.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	// Подменяем только исполнительные файлы в закрытом каталоге теста.
	for _, name := range []string{"octez-accuser", "octez-baker"} {
		role := "Baker"
		if name == "octez-accuser" {
			role = "Accuser"
		}
		script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + name + ".args\necho '" + role + " 26.0 (39d08eee) for PtUSHuaiA2pg started.' >&2\nexec /bin/sleep 45\n"
		if e := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	didStart := false
	err = supervise(ctx, tools{Baker: filepath.Join(dir, "octez-baker"), Accuser: filepath.Join(dir, "octez-accuser")}, []key{consensus, companion}, orig.URL, dir, filepath.Join(dir, "node"), "pass", port, 18733, lk, func(string) { didStart = true; orig.Close() })
	if !didStart || !errors.Is(err, errSigner) {
		t.Fatalf("ожидалась остановка при потере подписанта: %v", err)
	}
	for _, name := range []string{"octez-accuser", "octez-baker"} {
		b, e := os.ReadFile(filepath.Join(dir, name+".args"))
		if e != nil || !strings.Contains(string(b), "--base-dir\n.\n") || !strings.Contains(string(b), "--chain\n"+octez.ChainID+"\n") {
			t.Fatal("не передан ID Shadownet")
		}
		if name == "octez-baker" && !strings.Contains(string(b), "consensus\ncompanion\n--liquidity-baking-toggle-vote\npass\n--dal-node\nhttp://127.0.0.1:18733\n--record-state") {
			t.Fatal("неверные параметры бейкера")
		}
	}
	lk.Close()
	again, err := reserve(dir, consensus.Address)
	if err != nil {
		t.Fatal("завершение дочерних процессов", err)
	}
	again.Close()
}
func TestOctezCLI(t *testing.T) {
	// Только публичный хеш и разбор параметров. Бейкер и подписант не запускаются.
	bin := os.Getenv("OCTEZ_SERVICES_TEST_BIN")
	if bin == "" {
		t.Skip("укажите каталог с проверенными бинарниками Octez 26")
	}
	dir := t.TempDir()
	port := mockNode(t, octez.ChainID)
	client := filepath.Join(bin, "octez-client")
	baker := filepath.Join(bin, "octez-baker")
	accuser := filepath.Join(bin, "octez-accuser")
	if err := versions(t.Context(), dir, client, baker, accuser); err != nil {
		t.Fatal(err)
	}
	for _, k := range []key{consensus, companion} {
		if err := verifyPublic(t.Context(), client, dir, port, k); err != nil {
			t.Fatal(k.Alias, err)
		}
	}
	bad := consensus
	bad.Public = companion.Public
	if err := verifyPublic(t.Context(), client, dir, port, bad); err == nil {
		t.Fatal("клиент принял чужой публичный ключ")
	}
	p, err := profile(t.Context(), dir, []key{consensus, companion})
	if err != nil {
		t.Fatal(err)
	}
	out, err := command(t.Context(), client, p, append(global(p, port), "show", "address", "consensus")...).Output()
	if err != nil || !strings.Contains(string(out), consensus.Address) || !strings.Contains(string(out), consensus.Public) {
		t.Fatal("octez-client не смог прочитать локальный профиль", err)
	}
	for _, bin := range []string{baker, accuser} {
		args := append(global(p, port), "run")
		if bin == baker {
			args = append(args, "with", "local", "node", dir, "consensus", "companion", "--liquidity-baking-toggle-vote", "pass", "--dal-node", "http://127.0.0.1:18733", "--record-state")
		}
		if err := command(t.Context(), bin, p, append(args, "--help")...).Run(); err != nil {
			t.Fatal("CLI", err)
		}
	}
}

func TestUnknownSignerMode(t *testing.T) {
	for _, reply := range []string{`{"authorized_keys":[]}`, "null", ""} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, reply) }))
		if signerMode(t.Context(), s.URL) == nil {
			t.Error("нельзя подтвердить совместимость", reply)
		}
		s.Close()
	}
}

func TestGuardTracksChangesBetweenRuns(t *testing.T) {
	guard, dir := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, consensus.Address)
	if err := validateJournal(guard, path); err != nil {
		t.Fatal(err)
	}
	wallet, e := profile(t.Context(), dir, []key{consensus, companion})
	if e != nil {
		t.Fatal(e)
	}
	if err := saveJournal(guard, wallet, true); err != nil {
		t.Fatal(err)
	}
	if err := validateJournal(guard, wallet); err == nil {
		t.Fatal("нештатное завершение проигнорировано")
	}
	high := filepath.Join(wallet, "level")
	for _, level := range []string{"1", "2"} {
		if err := saveJournal(guard, wallet, true); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(high, []byte(level), 0600); err != nil {
			t.Fatal(err)
		}
		if err := saveJournal(guard, wallet, false); err != nil {
			t.Fatal(err)
		}
		if err := validateJournal(guard, wallet); err != nil {
			t.Fatal("штатный перезапуск", err)
		}
	}
	if err := validateJournal(guard, filepath.Join(t.TempDir(), consensus.Address)); err == nil {
		t.Fatal("обход заменой каталога")
	}
	if err := os.Remove(high); err != nil {
		t.Fatal(err)
	}
	if err := validateJournal(guard, wallet); err == nil {
		t.Fatal("утерянное состояние не обнаружено")
	}
}
