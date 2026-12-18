package account

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"baker/internal/octez"
)

const (
	testProtocols   = `{"protocol":"` + BindProtocol + `","next_protocol":"` + BindProtocol + `"}`
	walletBlock     = "/chains/main/blocks/" + blockHash
	walletDelegate  = walletBlock + "/context/delegates/" + testAddr
	walletContract  = walletBlock + "/context/contracts/" + testAddr
	walletConstants = walletBlock + "/context/constants"
	walletCycle     = walletBlock + "/helpers/current_level"
	walletHead      = "/chains/main/blocks/head/header"
	walletPK        = "BLpk1wPGEXanY3BQvnzXAy345QDn89aTDiNJ3f7VPWEpiegMbVdnwjKRsAH9NFEedezb5YdLRroE"
	futurePK        = "edpkteE38F3sjXHPrNR1sfRMgdjXsSLDeJnBPAewkBtN5nmV3KcA7Q"
	futurePKH       = "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF"
	futureUpdate    = `{"cycle":485,"pkh":"` + futurePKH + `","pk":"` + futurePK + `"}`
	laterUpdate     = `{"cycle":486,"pkh":"` + testKey + `","pk":"` + walletPK + `"}`
)

func walletResponse(pending string) string {
	return `{"deactivated":false,"is_forbidden":false,"own_staked":"0","baking_power":"0","consensus_key":{"active":{"pkh":"` + testKey + `","pk":"` + walletPK + `"}` + pending + `}}`
}

func walletRPC(t *testing.T, replacements map[string]string) int {
	t.Helper()
	fixtures := map[string]string{
		"/chains/main/chain_id":            strconv.Quote(octez.ChainID),
		"/chains/main/blocks/genesis/hash": strconv.Quote(octez.Genesis),
		walletHead:                         `{"chain_id":"` + octez.ChainID + `","hash":"` + blockHash + `","level":6360439,"protocol":"` + BindProtocol + `","timestamp":"2026-12-15T00:00:00Z"}`,
		walletBlock + "/protocols":         testProtocols,
		walletContract + "/manager_key":    strconv.Quote(bindTestManager),
		walletCycle:                        `{"cycle":483,"level":6360439,"cycle_position":10038}`,
		walletContract:                     `{"delegate":"` + testAddr + `","balance":"9007199254740997"}`,
		walletDelegate:                     walletResponse(""),
		walletConstants:                    `{"minimal_stake":"6000000000","minimal_frozen_stake":"600000000","consensus_key_activation_delay":2,"blocks_per_cycle":14400,"minimal_block_delay":"6"}`,
	}
	for k, v := range replacements {
		fixtures[k] = v
	}
	return loopback(t, func(w http.ResponseWriter, r *http.Request) {
		text, ok := fixtures[r.URL.RequestURI()]
		switch r.URL.Path {
		case walletBlock + "/helpers/baking_rights", walletBlock + "/helpers/attestation_rights", walletBlock + "~2/operations/0", walletBlock + "~3/operations/0", walletBlock + "~4/operations/0":
			text, ok = "[]", true
		}
		if !ok || r.Method != "GET" {
			t.Errorf("неверный запрос %s %s", r.Method, r.URL.RequestURI())
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, text)
	})
}

func TestWalletPinnedSnapshot(t *testing.T) {
	want := WalletInfo{Level: 6360439, Cycle: 483, Delay: 2, Active: testKey, Balance: "9007199254740997", Staked: "0", MinPower: "6000000000", MinStake: "600000000"}
	for _, pending := range []string{"", `,"pendings":[]`, `,"pendings":[` + laterUpdate + `,` + futureUpdate + `]`} {
		port := walletRPC(t, map[string]string{walletDelegate: walletResponse(pending)})
		got, err := InspectWallet(t.Context(), port, testAddr)
		if strings.Contains(pending, "cycle") {
			want.Pending = futurePKH
			want.PendingCycle = 485
		}
		if err != nil || got != want {
			t.Errorf("неверная проверка %v %v", got, err)
		}
	}
}

func TestWalletRefusesIncompleteData(t *testing.T) {
	base := walletResponse("")
	for _, tc := range []struct{ path, value string }{
		{"/chains/main/chain_id", `"NetXdQprcVkpaWU"`},
		{"/chains/main/blocks/genesis/hash", `"wrong"`},
		{walletHead, `{"chain_id":"NetXdQprcVkpaWU","level":6360439,"hash":"` + blockHash + `"}`},
		{walletHead, `{"chain_id":"` + octez.ChainID + `","level":6360439,"hash":"` + blockHash[:50] + `1"}`},
		{walletCycle, `{"level":6360438,"cycle":483}`},
		{walletCycle, `{"level":6360439}`},
		{walletConstants, `{"minimal_stake":"6000000000","minimal_frozen_stake":"600000000"}`},
		{walletConstants, `{"minimal_stake":"0","minimal_frozen_stake":"0","consensus_key_activation_delay":2}`},
		{walletContract, `{"delegate":"` + testKey + `","balance":"1000"}`},
		{walletContract, `{"balance":"1000"}`},
		{walletContract, `{"delegate":"` + testAddr + `","balance":"-2"}`},
		{walletDelegate, strings.Replace(base, "false", "true", 1)},
		{walletDelegate, strings.Replace(base, `"is_forbidden":false`, `"is_forbidden":true`, 1)},
		{walletDelegate, strings.Replace(base, `"own_staked":"0"`, `"own_staked":"0.1"`, 1)},
		{walletDelegate, strings.Replace(base, walletPK, futurePK, 1)},
		{walletDelegate, strings.Replace(base, testKey, "tz1", 1)},
		{walletDelegate, walletResponse(`,"pending":[]`)},
		{walletDelegate, walletResponse(`,"pendings":null`)},
		{walletDelegate, walletResponse(`,"pendings":[` + futureUpdate + `,null]`)},
		{walletDelegate, walletResponse(`,"pendings":[` + futureUpdate + `,` + futureUpdate + `]`)},
		{walletDelegate, walletResponse(`,"pendings":[` + strings.Replace(futureUpdate, "485", "483", 1) + `]`)},
		{walletDelegate, walletResponse(`,"pendings":[` + strings.Replace(futureUpdate, futurePKH, testAddr, 1) + `]`)},
	} {
		got, err := InspectWallet(t.Context(), walletRPC(t, map[string]string{tc.path: tc.value}), testAddr)
		if err == nil || got != (WalletInfo{}) {
			t.Errorf("принят некорректный ответ %s %s", tc.path, tc.value)
		}
	}
	if _, err := InspectWallet(t.Context(), 0, testAddr); err == nil {
		t.Error("некорректный порт")
	}
	port := loopback(t, func(http.ResponseWriter, *http.Request) {
		t.Error("запрос с недопустимым адресом")
	})
	if _, err := InspectWallet(t.Context(), port, "tz1../"); err == nil {
		t.Error("некорректный адрес")
	}
}

func TestReportPendingSerialized(t *testing.T) {
	port := walletRPC(t, map[string]string{walletDelegate: walletResponse(`,"pendings":[` + laterUpdate + `,` + futureUpdate + `]`)})
	report, err := Inspect(t.Context(), port, testAddr)
	if err != nil || report.Pending != futurePKH || report.PendingCycle != 485 || report.Consensus != testKey || report.PendingCount != 2 || report.ActivationLevel != 6379201 {
		t.Fatal("неверный ожидающий ключ", report, err)
	}
	b, err := json.Marshal(report)
	if err != nil || !strings.Contains(string(b), `"pending":"`+futurePKH+`"`) || !strings.Contains(string(b), `"pendingCycle":485`) || strings.Contains(string(b), futurePK) {
		t.Fatal("неверные поля ожидания в JSON")
	}
}

func TestWalletKeyTypes(t *testing.T) {
	for _, pair := range [][2]string{
		{futurePKH, futurePK},
		{"tz2XZYJxkLXquN8TsiMgVRucVVejcoRdTaH3", "sppk7VRbFHJ45yhHuw8KDrnAmrxEunVjuYWs4YTN5Jg9NjwpeEiyVvW"},
		{"tz3jaMGHeCfPHzamHyRwVPMzJrYFPde6N9n8", "p2pk5zh7n5uMBb7TxKWpK9k1sfQYC1G1RwTmT3t3mzxFXFDDLBSrUM4"},
		{testKey, walletPK},
	} {
		if !walletKeyValid(pair[0], pair[1]) || walletKeyValid(pair[0], "1"+pair[1]) || walletKeyValid(testAddr, pair[1]) {
			t.Fatal("неверная проверка", pair[0])
		}
	}
}

func TestValidOperationHash(t *testing.T) {
	const hash = "oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd"
	if !ValidOperationHash(hash) {
		t.Fatal("контрольный хеш не принят")
	}
	for _, bad := range []string{"", hash[1:], hash[:50] + "e", hash + " ", testAddr, blockHash, strings.Repeat("o", 51)} {
		if ValidOperationHash(bad) {
			t.Fatal("принят неверный хеш операции")
		}
	}
}

// Необязательная проверка через уже запущенный тестовый узел без подписания.
func TestWalletShadownetRPC(t *testing.T) {
	raw, ok := os.LookupEnv("BAKER_TEST_WALLET_RPC_PORT")
	if !ok {
		t.Skip("укажите порт локального RPC Shadownet")
	}
	port, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatal(err)
	}
	info, err := InspectWallet(t.Context(), port, testAddr)
	if err != nil || !Valid(info.Active) || info.Level < 1 {
		t.Fatal("ошибка чтения профиля делегата", err)
	}
	t.Logf("уровень %d, цикл %d, задержка %d, пороги в микротезах %s и %s", info.Level, info.Cycle, info.Delay, info.MinStake, info.MinPower)
}
