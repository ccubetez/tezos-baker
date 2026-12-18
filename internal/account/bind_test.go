package account

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"baker/internal/octez"
)

// Ответы локального Octez 26.0, остановленного на блоке Shadownet 6360439.
// Все ключи публичные. Подпись в симуляции нулевая.
const (
	bindTestBranch   = "BKxJTS2PB9PQfdQL15PwNBtfcjx2UJqpU5mr2wGcKszdrGNaeyf"
	bindTestBlock    = "/chains/main/blocks/" + bindTestBranch
	bindTestManager  = "edpktosVHk2f3Yrz9Jb6rMrk6uVy4sTxVhP2iyF39AdgzvsTWgbaLy"
	bindTestPK       = "edpkuK9zjcc3erU4FBynNahs26L28szykrzxdAaNpcjUT4UjBki5X8"
	bindTestPKH      = "tz1QR1eWBZ2wNup8rqRhPYwa2BDyKL7cwBbs"
	bindTestPayload  = "031fd524f7332831a223cbb81b3e1c5f1b68a888303e3113d0f32133159569439f7200594e8506ec23543b624f3c04e0fd44b85f52be6dd00f0698750000586666666666666666666666666666666666666666666666666666666666666600"
	bindTestContract = bindTestBlock + "/context/contracts/" + testAddr
	bindTestKeys     = bindTestBlock + "/context/delegates/" + testAddr + "/consensus_key"
	bindTestForge    = bindTestBlock + "/helpers/forge/operations"
	bindTestSim      = bindTestBlock + "/helpers/scripts/run_operation"
	bindTestActive   = `{"active":{"pkh":"` + testKey + `","pk":"` + walletPK + `"}}`
	bindTestContent  = `{"kind":"update_consensus_key","source":"` + testAddr + `","fee":"2000","counter":"6","gas_limit":"15000","storage_limit":"0","pk":"` + bindTestPK + `"}`
	bindTestMetadata = `{"balance_updates":[{"kind":"contract","contract":"` + testAddr + `","change":"-2000","origin":"block"},{"kind":"accumulator","category":"block fees","change":"2000","origin":"block"}],"operation_result":{"status":"applied","kind":true,"consumed_milligas":"168913"}}`
)

func bindTestHeader() string {
	return `{"protocol":"` + BindProtocol + `","chain_id":"` + octez.ChainID + `","hash":"` + bindTestBranch + `","level":6360439}`
}

var (
	bindTestLocal    = LocalKey{State: "ready", Address: bindTestPKH, PublicKey: bindTestPK}
	bindTestExpected = WalletInfo{Level: 6360439, Cycle: 483, Delay: 2, Active: testKey}
	bindTestPlan     = BindPlan{Payload: bindTestPayload, ManagerPK: bindTestManager, Branch: bindTestBranch, Fee: "2000", Gas: "15000", Counter: "6", Level: 6360439}
	bindTestApplied  = `{"contents":[` + strings.TrimSuffix(bindTestContent, "}") + `,"metadata":` + bindTestMetadata + `}],"signature":"` + bindDummy + `"}`
)

func bindTestRPC(t *testing.T, replacements map[string]string) int {
	t.Helper()
	data := map[string]string{
		"/chains/main/chain_id":            strconv.Quote(octez.ChainID),
		"/chains/main/blocks/genesis/hash": strconv.Quote(octez.Genesis),
		walletHead:                         bindTestHeader(),
		bindTestBlock + "/protocols":       `{"protocol":"` + BindProtocol + `","next_protocol":"` + BindProtocol + `"}`,
		bindTestContract + "/manager_key":  strconv.Quote(bindTestManager),
		bindTestContract + "/counter":      `"5"`,
		bindTestKeys:                       bindTestActive,
		bindTestForge:                      strconv.Quote(bindTestPayload[2:]),
		bindTestSim:                        bindTestApplied,
	}
	for path, value := range replacements {
		data[path] = value
	}
	return loopback(t, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.RequestURI()
		value, ok := data[path]
		if !ok {
			t.Errorf("Неожиданный запрос %s", path)
			http.NotFound(w, r)
			return
		}
		if path == bindTestForge || path == bindTestSim {
			want := `{"branch":"` + bindTestBranch + `","contents":[` + bindTestContent + `]}`
			if path == bindTestSim {
				want = `{"chain_id":"` + octez.ChainID + `","operation":` + strings.TrimSuffix(want, "}") + `,"signature":"` + bindDummy + `"}}`
			}
			var got, expected any
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&got) != nil || json.Unmarshal([]byte(want), &expected) != nil || !reflect.DeepEqual(got, expected) {
				t.Errorf("Неверный запрос %s: %v", path, got)
			}
		} else if r.Method != "GET" {
			t.Errorf("Неверный метод %s", r.Method)
		}
		io.WriteString(w, value)
	})
}

func TestBindPlanShadownet(t *testing.T) {
	port := bindTestRPC(t, nil)
	p, err := PrepareBind(t.Context(), port, testAddr, bindTestLocal, bindTestExpected)
	if err != nil || p != bindTestPlan || !p.Matches(testAddr, bindTestLocal) {
		t.Fatalf("Подготовка %v %v", p, err)
	}
	if raw, err := json.Marshal(p); err != nil || strings.Contains(string(raw), p.ManagerPK) {
		t.Fatal("Ключ менеджера не должен передаваться браузеру")
	}
	if err := p.CheckFresh(t.Context(), port, testAddr); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*BindPlan){
		func(p *BindPlan) { p.Fee = "3000" },
		func(p *BindPlan) { p.Gas = "1" },
		func(p *BindPlan) { p.Counter = "06" },
		func(p *BindPlan) { p.Counter = "7" },
		func(p *BindPlan) { p.Branch = blockHash },
		func(p *BindPlan) { p.ManagerPK = bindTestPK },
		func(p *BindPlan) { p.Payload += "00" },
		func(p *BindPlan) { p.Payload = p.Payload[2:] },
		func(p *BindPlan) { p.Payload = "" },
	} {
		q := p
		mutate(&q)
		if q.Matches(testAddr, bindTestLocal) {
			t.Errorf("Подмена данных %v", q)
		}
	}
	if p.Matches(testAddr, LocalKey{State: "ready", Address: futurePKH, PublicKey: futurePK}) || p.Matches(bindTestPKH, bindTestLocal) {
		t.Fatal("Подмена ключа или адреса")
	}
}

func TestBindRejectsInvalidRPC(t *testing.T) {
	for _, tc := range []struct{ path, value string }{
		{"/chains/main/chain_id", `"NetXdQprcVkpaWU"`},
		{"/chains/main/blocks/genesis/hash", strconv.Quote(blockHash)},
		{walletHead, strings.Replace(bindTestHeader(), octez.ChainID, "", 1)},
		{walletHead, strings.Replace(bindTestHeader(), BindProtocol, "other", 1)},
		{walletHead, strings.Replace(bindTestHeader(), "6360439", "6360460", 1)},
		{bindTestBlock + "/protocols", `{"protocol":"` + BindProtocol + `","next_protocol":"other"}`},
		{bindTestContract + "/manager_key", "null"},
		{bindTestContract + "/manager_key", strconv.Quote(bindTestPK)},
		{bindTestContract + "/counter", `"05"`},
		{bindTestContract + "/counter", `"9223372036854775807"`},
		{bindTestKeys, `{}`},
		{bindTestKeys, strings.TrimSuffix(bindTestActive, "}") + `,"pendings":[` + futureUpdate + `]}`},
		{bindTestForge, strconv.Quote(bindTestPayload[2:] + "00")},
		{bindTestSim, strings.Replace(bindTestApplied, "applied", "failed", 1)},
		{bindTestSim, strings.Replace(bindTestApplied, bindTestPK, futurePK, 1)},
		{bindTestSim, strings.Replace(bindTestApplied, "-2000", "-3000", 1)},
		{bindTestSim, strings.Replace(bindTestApplied, `"contents":[`, `"contents":[{},`, 1)},
		{bindTestSim, strings.Replace(bindTestApplied, `"metadata":`, `"extra":"1","metadata":`, 1)},
		{bindTestSim, strings.Replace(bindTestApplied, `"operation_result":`, `"internal_operation_results":[{}],"operation_result":`, 1)},
	} {
		port := bindTestRPC(t, map[string]string{tc.path: tc.value})
		p, err := PrepareBind(t.Context(), port, testAddr, bindTestLocal, bindTestExpected)
		if err == nil || p != (BindPlan{}) {
			t.Fatalf("Принят неверный ответ %s %s", tc.path, tc.value)
		}
	}
}

func TestBindFreshness(t *testing.T) {
	for _, tc := range []struct {
		age               int64
		ancestor, counter string
		ok                bool
	}{
		{0, bindTestBranch, "5", true},
		{0, blockHash, "5", false},
		{0, bindTestBranch, "6", false},
		{20, blockHash, "5", true},
		{20, bindTestBranch, "5", false},
		{21, blockHash, "5", false},
		{-1, bindTestBranch, "5", false},
	} {
		p := bindTestPlan
		p.Level -= tc.age
		if tc.age > 0 {
			p.Branch = blockHash
		} else {
			p.Branch = tc.ancestor
		}
		port := bindTestRPC(t, map[string]string{
			bindTestContract + "/counter": strconv.Quote(tc.counter),
			bindTestBlock + "~20/hash":    strconv.Quote(tc.ancestor),
		})
		if err := p.CheckFresh(t.Context(), port, testAddr); (err == nil) != tc.ok {
			t.Errorf("Проверка срока действия %v: %v", tc, err)
		}
	}
}

// Только чтение, forge и симуляция. Не обращается к кошельку, не отправляет операции.
func TestBindIsolatedOctez(t *testing.T) {
	value := os.Getenv("BAKER_TEST_BIND_RPC_PORT")
	if value == "" {
		t.Skip("Нужен изолированный Octez с тестовым снимком Shadownet")
	}
	port, err := strconv.Atoi(value)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := InspectWallet(t.Context(), port, testAddr)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PrepareBind(t.Context(), port, testAddr, bindTestLocal, snapshot)
	if err != nil || p != bindTestPlan || !p.Matches(testAddr, bindTestLocal) {
		t.Fatalf("Неверная подготовка Octez %v %v", p, err)
	}
	if err := p.CheckFresh(t.Context(), port, testAddr); err != nil {
		t.Fatal(err)
	}
}
