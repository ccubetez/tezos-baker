package control

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
)

// Пользователь меняет условия приёма стейка до настройки подписанта.
// Оба RPC и все ответы Temple в тесте локальные.
func policyFixture(t *testing.T) (*Controller, *account.WalletInfo, string) {
	t.Helper()
	c, w := walletFixture(t, false)
	c.s.LocalKey = account.LocalKey{State: "none"}
	c.s.Node.Protocol = account.BindProtocol
	c.s.Report.HeadTime, c.s.Report.Level, c.s.Report.Cycle = time.Now(), w.Level, w.Cycle
	w.Policy = &account.StakingPolicy{Edge: 1_000_000_000, MaxLimit: 9_000_000, Delay: 5}
	c.s.Report.Policy = w.Policy
	return c, w, "policy:" + chain.Current().Name + ":" + walletManager + ":0:1000000000:9000000:5:2000000:125000000"
}

func createPolicyRequest(t *testing.T, c *Controller, intent string) WalletAction {
	t.Helper()
	if err := c.StartWalletFor("tab", intent); err != nil {
		t.Fatal(err)
	}
	v := walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	want := PolicyDraft{Limit: 2_000_000, Edge: 125_000_000, PreviousEdge: 1_000_000_000, MaxLimit: 9_000_000, Delay: 5}
	if v.Intent != "policy" || v.PolicyReadOnly || !v.Connected || v.KeyAddress != "" || v.PublicKey != "" || v.Bind != nil || v.Policy == nil || *v.Policy != want || v.Info.Policy == nil || !want.matches(v.Info.Policy) {
		t.Fatalf("неверные данные сеанса: %+v", v)
	}
	d := bindRequest(v)
	d.Kind, d.Policy = "policy", v.Policy
	return d
}

func TestPolicyDraftJSON(t *testing.T) {
	const valid = `{"Limit":0,"Edge":0,"PreviousLimit":9000000,"PreviousEdge":1000000000,"MaxLimit":9000000,"Delay":5}`
	var p PolicyDraft
	if err := json.Unmarshal([]byte(valid), &p); err != nil || p.Limit != 0 || p.Edge != 0 || !p.valid() {
		t.Fatal(p, err)
	}
	for _, bad := range []string{
		strings.Replace(valid, `"Edge":0,`, "", 1),
		strings.Replace(valid, `"Limit":0`, `"Limit":null`, 1),
		strings.Replace(valid, `"Limit":0`, `"Limit":"1"`, 1),
		strings.Replace(valid, `"Delay":5`, `"Delay":5.1`, 1),
		strings.Replace(valid, `"Edge":0`, `"Edge":1000000001`, 1),
		strings.Replace(valid, `"Limit":0`, `"Limit":9000001`, 1),
		strings.Replace(valid, `"Delay":5`, `"Delay":5,"Amount":"1"`, 1),
	} {
		if json.Unmarshal([]byte(bad), &p) == nil {
			t.Fatal("ошибочный черновик принят", bad)
		}
	}
}

func TestPolicyStartGuards(t *testing.T) {
	c, w, intent := policyFixture(t)
	for _, bad := range []string{
		"policy", intent + ":0", strings.TrimSuffix(intent, ":125000000"),
		strings.Replace(intent, walletManager, walletOther, 1),
		strings.Replace(intent, "shadownet", "mainnet", 1),
		strings.Replace(intent, ":0:", ":1:", 1), strings.Replace(intent, ":5:", ":4:", 1),
		strings.Replace(intent, ":0:", ":00:", 1),
		strings.Replace(intent, ":2000000:", ":9000001:", 1),
		strings.Replace(intent, ":2000000:", ":-1:", 1),
		strings.Replace(intent, ":2000000:125000000", ":0:1000000000", 1),
	} {
		if c.StartWalletFor("tab", bad) == nil {
			t.Fatalf("принят запрос %q", bad)
		}
	}
	state, report := c.s, *c.s.Report
	for _, change := range []func(){
		func() { c.s.Config.WatchOnly = true },
		func() { c.s.Node.Protocol = "other" },
		func() { c.s.Report.HeadTime = time.Now().Add(-2 * time.Minute) },
		func() { c.s.Report.Forbidden = true },
		func() { c.s.Report.Policy = nil },
		func() {
			p := *w.Policy
			p.Pending = []account.PolicyChange{{Cycle: w.Cycle + 1}}
			c.s.Report.Policy = &p
		},
	} {
		change()
		if c.StartWalletFor("tab", intent) == nil {
			t.Fatal("сеанс открыт без проверки узла или профиля")
		}
		c.s = state
		*c.s.Report = report
	}
}

func TestPolicyPrepareGuard(t *testing.T) {
	c, w, intent := policyFixture(t)
	d := createPolicyRequest(t, c, intent)
	for _, change := range []func(*WalletAction){
		func(a *WalletAction) { a.Kind, a.Amount, a.Policy = "stake", "1", nil },
		func(a *WalletAction) { a.Kind, a.Policy = "bind", nil },
		func(a *WalletAction) { a.Amount = "1" },
		func(a *WalletAction) { a.KeyAddress = walletOther },
		func(a *WalletAction) { a.Manager = walletOther },
		func(a *WalletAction) { a.Cycle++ },
		func(a *WalletAction) { a.Policy = nil },
		func(a *WalletAction) { a.Policy.Edge++ },
		func(a *WalletAction) { a.Policy.Limit++ },
		func(a *WalletAction) { a.Policy.Delay-- },
		func(a *WalletAction) { a.Policy.MaxLimit++ },
	} {
		bad, p := d, *d.Policy
		bad.Policy = &p
		change(&bad)
		walletBlocked(t, c, bad)
	}
	// Перед записью намерения повторно читаем именно данные сети.
	current := *w
	for _, change := range []func(){
		func() { w.Policy = nil },
		func() { w.Policy.Edge-- },
		func() { w.Policy.Pending = []account.PolicyChange{{Cycle: w.Cycle + 1}} },
		func() { w.Balance = "0" },
	} {
		snapshot := *current.Policy
		w.Policy = &snapshot
		change()
		walletBlocked(t, c, d)
		*w = current
	}
	c.verifyWalletRPC = func(context.Context) error { return wrongRPC }
	walletBlocked(t, c, d)
	c.verifyWalletRPC = func(context.Context) error {
		// За время проверки RPC в приложении обновился снимок делегата.
		newer := *w.Policy
		newer.Limit++
		c.s.Report.Policy = &newer
		return nil
	}
	walletBlocked(t, c, d)
	c.s.Report.Policy = w.Policy
	c.verifyWalletRPC = func(context.Context) error {
		c.s.Config.WatchOnly = true
		return nil
	}
	walletBlocked(t, c, d)
	if a, err := c.attemptLocked(); err != nil || a != nil || c.s.Wallet.Busy {
		t.Fatal("заблокированный запрос попал в журнал", a, err)
	}
}

func TestPolicyConcurrentPrepare(t *testing.T) {
	c, _, intent := policyFixture(t)
	// При наличии локального ключа вкладка по-прежнему не получает его.
	c.s.LocalKey = account.LocalKey{State: "ready", Address: walletOther, PublicKey: "unused"}
	d := createPolicyRequest(t, c, intent)
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := c.WalletCall(t.Context(), "tab", d); results <- err }()
	}
	if a, b := <-results, <-results; (a == nil) == (b == nil) {
		t.Fatal("двойной щелчок должен создать ровно один запрос", a, b)
	}
	v := walletOK(t, c, WalletAction{Cmd: "info"})
	if !v.Busy || v.Bind != nil || v.Attempt == nil || v.Attempt.Policy == nil || *v.Attempt.Policy != *d.Policy || v.Attempt.Kind != "policy" || v.Attempt.Status != "review" || v.Attempt.Amount != "" || v.Attempt.KeyAddress != "" {
		t.Fatal("неверная запись журнала", v.Attempt)
	}
	id := v.Attempt.ID
	walletBlocked(t, c, WalletAction{Cmd: "injectBind", Manager: walletManager, ID: id, Signature: "unused"})
	walletBlocked(t, c, WalletAction{Cmd: "submitted", Manager: walletManager, ID: id, Hash: "invalid"})
	reject := WalletAction{Cmd: "rejected", Manager: walletManager, ID: id}
	if v = walletOK(t, c, reject); v.Busy || v.Attempt != nil || c.Read().PendingAction != "" {
		t.Fatal("отклонённый запрос остался в журнале")
	}
	walletBlocked(t, c, reject)
}

func TestPolicySubmitted(t *testing.T) {
	c, w, intent := policyFixture(t)
	d := createPolicyRequest(t, c, intent)
	v := walletOK(t, c, d)
	if v.Attempt == nil {
		t.Fatal("нет запроса")
	}
	v = walletOK(t, c, WalletAction{Cmd: "submitted", Manager: walletManager, ID: v.Attempt.ID, Hash: walletHash})
	if v.Busy || !v.PolicyReadOnly || v.Attempt == nil || v.Attempt.Hash != walletHash || v.Attempt.Status != "submitted" {
		t.Fatal("утрачен хеш")
	}
	c.CloseWallet("tab")
	if c.StartWalletFor("new", intent) == nil || c.StartWalletFor("new", "stake") == nil || c.Do("address", walletOther) == nil {
		t.Fatal("не защищена незавершённая операция")
	}
	next := account.PolicyChange{Cycle: w.Cycle + w.Policy.Delay + 1, Limit: d.Policy.Limit, Edge: d.Policy.Edge}
	p := *w.Policy
	p.Pending = []account.PolicyChange{next}
	r := account.Report{Address: walletManager, Level: w.Level, Policy: &p}
	check := func(expected string) {
		t.Helper()
		c.onDelegateLocked(r)
		if got := c.Read().PendingAction; got != expected {
			t.Fatalf("ожидалась запись %q, получено %q", expected, got)
		}
	}
	check("policy") // тот же блок
	r.Level++
	r.Address = walletOther
	check("policy")
	r.Address = walletManager
	p.Pending[0].Edge--
	check("policy")
	p.Pending[0] = next
	p.Pending[0].Limit++
	check("policy")
	p.Pending[0] = next
	check("")
}

func TestPolicyRecoverUnknown(t *testing.T) {
	c, w, intent := policyFixture(t)
	d := createPolicyRequest(t, c, intent)
	v := walletOK(t, c, d)
	if v.Attempt == nil {
		t.Fatal("нет запроса")
	}
	answer := WalletAction{Cmd: "unknown", Manager: walletManager, ID: v.Attempt.ID}
	walletOK(t, c, answer)
	c.CloseWallet("tab")
	if err := c.StartWalletFor("tab", "policy"); err != nil {
		t.Fatal(err)
	}
	v = walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	if !v.PolicyReadOnly || v.Attempt == nil || v.Attempt.Status != "unknown" || v.Attempt.ID != answer.ID || v.Attempt.Policy == nil || *v.Attempt.Policy != *d.Policy {
		t.Fatal("не восстановлен запрос", v.Attempt)
	}
	walletBlocked(t, c, answer)
	walletBlocked(t, c, d)
	w.Level++
	p := *w.Policy
	p.Limit, p.Edge = d.Policy.Limit, d.Policy.Edge
	w.Policy = &p
	if walletOK(t, c, WalletAction{Cmd: "info"}).Attempt != nil || c.Read().PendingAction != "" {
		t.Fatal("действующие параметры не распознаны")
	}
	walletBlocked(t, c, d)
}

func TestPolicyJournalGuard(t *testing.T) {
	c, _, intent := policyFixture(t)
	v := walletOK(t, c, createPolicyRequest(t, c, intent))
	if v.Attempt == nil || v.Attempt.Policy == nil {
		t.Fatal("нет запроса")
	}
	c.CloseWallet("tab")
	for _, change := range []func(*WalletAttempt){
		func(a *WalletAttempt) { a.KeyAddress = walletOther },
		func(a *WalletAttempt) { a.Kind, a.Amount = "stake", "1" },
		func(a *WalletAttempt) { a.Amount = "1" },
		func(a *WalletAttempt) { a.Policy = nil },
		func(a *WalletAttempt) { a.Policy.Edge = -1 },
	} {
		a, p := *v.Attempt, *v.Attempt.Policy
		a.Policy = &p
		change(&a)
		if err := c.recordLocked(a); err != nil {
			t.Fatal(err)
		}
		if c.StartWalletFor("tab", "policy") == nil || c.Read().PendingAction != "error" {
			t.Fatal("принята повреждённая запись", a)
		}
	}
}

func TestPolicyMainnetConsent(t *testing.T) {
	if os.Getenv("BAKER_MAINNET_POLICY_TEST") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestPolicyMainnetConsent$")
		cmd.Env = append(os.Environ(), "BAKER_MAINNET_POLICY_TEST=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Mainnet: %v %s", err, out)
		}
		return
	}
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	c, _, intent := policyFixture(t)
	d := createPolicyRequest(t, c, intent)
	walletBlocked(t, c, d)
	d.MainnetConfirmed = true
	if v := walletOK(t, c, d); !v.Busy || v.Attempt == nil || v.Chain != chain.Current().ID || v.RPC != chain.Current().RPC {
		t.Fatal("неверный запрос Mainnet")
	}
}

func TestLocalPayoutFee(t *testing.T) {
	c, _ := walletFixture(t, false)
	c.s.Task, c.s.Phase = "", "idle"
	c.verifyWalletRPC = func(context.Context) error {
		t.Fatal("для локальной комиссии запрошена сеть")
		return wrongRPC
	}
	c.inspectWallet = func(context.Context, int, string) (account.WalletInfo, error) {
		t.Fatal("локальная комиссия запросила делегата")
		return account.WalletInfo{}, notReady
	}
	const prefix = "shadownet:" + walletManager + ":"
	for _, value := range []string{"0", "100", "100.00", "", "7.50"} {
		if err := c.Do("payoutFee", prefix+value); err != nil {
			t.Fatal(err)
		}
		cfg, err := loadConfig(c.home, chain.Current().Name)
		if err != nil || cfg.PayoutFee != value || c.s.Config.PayoutFee != value || c.Read().PendingAction != "" || c.wallet.id != "" {
			t.Fatalf("комиссия %q, ожидалась %q, %v", cfg.PayoutFee, value, err)
		}
	}
	for _, bad := range []string{
		"15", "mainnet:" + walletManager + ":15", "shadownet:" + walletOther + ":15",
		prefix + "100.01", prefix + "1.234", prefix + "1e1", prefix + "01", prefix + "-1", prefix + "NaN", prefix + "1:2",
	} {
		if c.Do("payoutFee", bad) == nil || c.s.Config.PayoutFee != "7.50" {
			t.Fatal("принята неверная комиссия", bad)
		}
	}
	c.s.Config.WatchOnly = true
	if c.Do("payoutFee", prefix+"5") == nil {
		t.Fatal("изменена комиссия в режиме наблюдения")
	}
	c.s.Config.WatchOnly = false
	if err := c.Do("address", walletOther); err != nil || c.s.Config.PayoutFee != "" {
		t.Fatal("комиссия перенесена на другой адрес", err)
	}
}
