package account

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"baker/internal/chain"
	"baker/internal/octez"
)

func TestVerifiedClockAndActivation(t *testing.T) {
	const pending = `,"pendings":[{"cycle":486,"pkh":"` + futurePKH + `","pk":"` + futurePK + `"}]`
	port := walletRPC(t, map[string]string{walletDelegate: walletResponse(pending)})
	r, err := Inspect(t.Context(), port, testAddr)
	if err != nil || r.Level != 6360439 || r.HeadTime.Format(time.RFC3339) != "2026-12-15T00:00:00Z" || r.Cycle != 483 ||
		r.CyclePosition != 10038 || r.BlocksPerCycle != 14400 || r.BlockDelay != 6 || r.ActivationDelay != 2 ||
		r.Pending != futurePKH || r.PendingCount != 1 || r.PendingCycle != 486 || r.ActivationLevel != 6393601 ||
		r.Consensus != testKey || r.EvidenceLevel != 0 || r.Forbidden || r.Ready {
		t.Fatalf("report: %+v %v", r, err)
	}
	info, err := InspectWallet(t.Context(), port, testAddr)
	if err != nil || info.Active != r.Consensus || info.Pending != r.Pending || info.PendingCycle != r.PendingCycle || info.Cycle != r.Cycle || info.Delay != r.ActivationDelay {
		t.Fatalf("wallet: %+v %v", info, err)
	}
	// The last block of a cycle must predict the next level, even when
	// previous cycles were shorter. Do not equate the pending key to active.
	first := strings.Replace(futureUpdate, "485", "4", 1)
	r, err = Inspect(t.Context(), fixture(t, map[string]string{"/context/delegates/" + testAddr: walletResponse(`,"pendings":[` + first + `]`)}), testAddr)
	if err != nil || r.ActivationLevel != 401 || r.Pending == r.Consensus {
		t.Fatal(r, err)
	}
	r, err = Inspect(t.Context(), fixture(t, nil), testAddr)
	if err != nil || r.Pending != "" || r.PendingCycle != 0 || r.PendingCount != 0 || r.ActivationLevel != 0 {
		t.Fatal(r, err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"cycle", "cyclePosition", "headTime", "blockDelay", "blocksPerCycle", "activationDelay", "activationLevel", "pending", "pendingCycle", "pendingCount", "forbidden", "evidenceLevel"} {
		if !bytes.Contains(raw, []byte(strconv.Quote(k)+":")) {
			t.Errorf("missing %s", k)
		}
	}
}

func TestRefuseUnverifiedClockOrDelegate(t *testing.T) {
	for _, test := range []struct{ path, value string }{
		{walletBlock + "/protocols", strings.Replace(testProtocols, BindProtocol, "unknown", 1)},
		{walletBlock + "/protocols", strings.Replace(testProtocols, `"next_protocol":"`+BindProtocol+`"`, `"next_protocol":"new"`, 1)},
		{walletCycle, `{"level":6360439,"cycle":483}`},
		{walletCycle, `{"level":6360438,"cycle":483,"cycle_position":10}`},
		{walletCycle, `{"level":6360439,"cycle":483,"cycle_position":14400}`},
		{walletCycle, `{"level":6360439,"cycle":483,"cycle_position":-1}`},
		{walletConstants, `{"minimal_stake":"60","minimal_frozen_stake":"6","consensus_key_activation_delay":2,"minimal_block_delay":"0","blocks_per_cycle":14400}`},
		{walletConstants, `{"minimal_stake":"60","minimal_frozen_stake":"6","consensus_key_activation_delay":2,"minimal_block_delay":"6","blocks_per_cycle":0}`},
		{walletDelegate, strings.Replace(walletResponse(""), walletPK, futurePK, 1)},
		{walletDelegate, walletResponse(`,"pending":[]`)},
		{walletDelegate, walletResponse(`,"pendings":[` + strings.Replace(futureUpdate, "485", "483", 1) + `]`)},
		{walletDelegate, walletResponse(`,"pendings":[` + strings.Replace(futureUpdate, "485", "487", 1) + `]`)},
		{walletDelegate, walletResponse(`,"pendings":[` + strings.Replace(futureUpdate, futurePKH, testAddr, 1) + `]`)},
	} {
		port := walletRPC(t, map[string]string{test.path: test.value})
		if r, err := Inspect(t.Context(), port, testAddr); err == nil || r.Ready || r.ActivationLevel != 0 {
			t.Errorf("invalid report accepted for %s: %+v", test.path, r)
		}
		if w, err := InspectWallet(t.Context(), port, testAddr); err == nil || w != (WalletInfo{}) {
			t.Errorf("invalid wallet accepted for %s: %+v", test.path, w)
		}
	}
	forbidden := strings.Replace(walletResponse(""), `"is_forbidden":false`, `"is_forbidden":true`, 1)
	r, err := Inspect(t.Context(), walletRPC(t, map[string]string{walletDelegate: forbidden}), testAddr)
	if err != nil || !r.Forbidden || r.Ready {
		t.Fatal(r, err)
	}
}

func TestSignerPublicBytes(t *testing.T) {
	hash, public, ok := Ed25519Public(futurePKH, futurePK)
	if !ok || !bytes.Equal(hash, checked58(futurePKH, 23)[3:]) || !bytes.Equal(public, checked58(futurePK, 36)[4:]) {
		t.Fatal("valid signer key rejected")
	}
	for _, pair := range [][2]string{{testKey, walletPK}, {futurePKH, walletPK}, {testAddr, futurePK}, {"", ""}} {
		if h, p, ok := Ed25519Public(pair[0], pair[1]); ok || h != nil || p != nil {
			t.Fatal("bad signer key accepted")
		}
	}
}

// Network selection is process-wide. The helper has no wallet files, external
// connections or keys. Even the simulation is served by an HTTP test fixture.
func TestMainnetAccount(t *testing.T) {
	if os.Getenv("BAKER_ACCOUNT_MAINNET_FIXTURE") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestMainnetAccount$")
		cmd.Env = append(os.Environ(), "BAKER_ACCOUNT_MAINNET_FIXTURE=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("mainnet fixture: %v %s", err, out)
		}
		return
	}
	shadow := chain.Current()
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	if octez.ChainID == shadow.ID || octez.Genesis == shadow.Genesis {
		t.Fatal("network did not change")
	}
	r, err := Inspect(t.Context(), fixture(t, nil), testAddr)
	if err != nil || !r.Ready || r.Consensus != testKey || r.EvidenceLevel != 397 {
		t.Fatal(r, err)
	}
	w, err := InspectWallet(t.Context(), walletRPC(t, nil), testAddr)
	if err != nil || w.Active != testKey || w.Level != 6360439 {
		t.Fatal(w, err)
	}
	port := bindTestRPC(t, nil)
	p, err := PrepareBind(t.Context(), port, testAddr, bindTestLocal, bindTestExpected)
	if err != nil || p != bindTestPlan {
		t.Fatal(p, err)
	}
	if err := p.CheckFresh(t.Context(), port, testAddr); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{
		{"/chains/main/chain_id": strconv.Quote(shadow.ID)},
		{"/chains/main/blocks/genesis/hash": strconv.Quote(shadow.Genesis)},
		{walletHead: strings.Replace(bindTestHeader(), octez.ChainID, shadow.ID, 1)},
		{walletContract + "/manager_key": strconv.Quote(futurePK)},
		{walletContract + "/manager_key": "null"},
	} {
		port := walletRPC(t, bad)
		if r, err := Inspect(t.Context(), port, testAddr); err == nil || r.Ready {
			t.Fatal("wrong network or manager in report")
		}
		if _, err := InspectWallet(t.Context(), port, testAddr); err == nil {
			t.Fatal("wrong network or manager in wallet")
		}
	}
	if _, err := PrepareBind(t.Context(), bindTestRPC(t, map[string]string{"/chains/main/chain_id": strconv.Quote(shadow.ID)}), testAddr, bindTestLocal, bindTestExpected); !errors.Is(err, invalidNetwork) {
		t.Fatal(err)
	}
	r, err = Inspect(t.Context(), fixture(t, map[string]string{"/context/contracts/" + testAddr: `{"balance":"0"}`}), testAddr)
	if err != nil || strings.Contains(r.Hint, "Shadownet") || r.Ready {
		t.Fatal(r, err)
	}
	exe, dir, l1, rpc := newDALFixture(t, "exit 1")
	_ = RunDAL(t.Context(), exe, dir, testAddr, l1, rpc, nil)
	if b, e := os.ReadFile(filepath.Join(dir, ".baker-mainnet")); e != nil || string(b) != octez.ChainID+"/"+testAddr {
		t.Fatal("wrong DAL profile", e)
	}
	if _, e := os.Stat(filepath.Join(dir, ".baker-shadownet")); !os.IsNotExist(e) {
		t.Fatal("touched Shadownet DAL profile")
	}
}
