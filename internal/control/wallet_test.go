package control

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/octez"
)

const (
	walletManager = "tz1burnburnburnburnburnburnburjAYjjX"
	walletOther   = "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF"
	walletHash    = "oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd"
)

// Оба источника данных локальны для теста, включая проверку сети Temple.
func walletNode(t *testing.T, c *Controller, w *account.WalletInfo) {
	t.Helper()
	c.s.Task, c.s.Phase = "node", "ready"
	c.s.Node = octez.Status{ChainID: octez.ChainID, Synced: true, HeadTime: time.Now(), Level: w.Level}
	c.s.Report = &account.Report{Address: walletManager, Delegate: "active", Pending: w.Pending, PendingCycle: w.PendingCycle}
	c.verifyWalletRPC = func(context.Context) error { return nil }
	c.prepareBind = func(_ context.Context, port int, manager string, key account.LocalKey, expected account.WalletInfo) (account.BindPlan, error) {
		if port != rpcPort || manager != walletManager || key != c.s.LocalKey || *w != expected {
			t.Error("изменились данные для назначения")
		}
		return account.BindPlan{Level: w.Level, Payload: "03-test", Fee: account.BindFee, Gas: account.BindGas}, nil
	}
	c.injectBind = func(context.Context, int, string, account.LocalKey, account.BindPlan, string, func() bool) (string, error) {
		t.Fatal("неожиданная отправка")
		return "", attemptError
	}
	c.inspectWallet = func(_ context.Context, port int, addr string) (account.WalletInfo, error) {
		if port != rpcPort || addr != walletManager {
			t.Error("запрос данных чужого адреса или подключение к другому узлу")
		}
		return *w, nil
	}
}

func walletFixture(t *testing.T, live bool) (*Controller, *account.WalletInfo) {
	t.Helper()
	c := newKeyController(t, live)
	if err := c.Do("address", walletManager); err != nil {
		t.Fatal(err)
	}
	if live {
		c.keyPrompt = func(context.Context) (*os.File, error) {
			return testPipe(strings.Repeat(rand.Text()+"\n", 2))
		}
		if err := c.Do("createConsensusKey", ""); err != nil {
			t.Fatal(err)
		}
		c.wg.Wait()
		if c.Read().LocalKey.State != "ready" {
			t.Fatal("не удалось создать временный ключ")
		}
	} else {
		// Только публичные данные. Такого ключа на диске нет.
		c.s.LocalKey = account.LocalKey{State: "ready", Address: walletOther, PublicKey: "edpkteE38F3sjXHPrNR1sfRMgdjXsSLDeJnBPAewkBtN5nmV3KcA7Q"}
	}
	w := &account.WalletInfo{Level: 6360439, Cycle: 483, Delay: 2, Active: walletManager, Staked: "100", Balance: "9329999216", MinPower: "6000000000", MinStake: "600000000"}
	walletNode(t, c, w)
	return c, w
}

func walletOK(t *testing.T, c *Controller, d WalletAction) WalletView {
	t.Helper()
	v, err := c.WalletCall(t.Context(), "tab", d)
	if err != nil {
		t.Fatal(d.Cmd, err)
	}
	return v
}

func walletBlocked(t *testing.T, c *Controller, d WalletAction) {
	t.Helper()
	if v, err := c.WalletCall(t.Context(), "tab", d); err == nil || v != (WalletView{}) {
		t.Fatal("пропущен недопустимый запрос", d.Cmd)
	}
}

func bindRequest(v WalletView) WalletAction {
	return WalletAction{Cmd: "prepare", Manager: v.Address, Kind: "bind", KeyAddress: v.KeyAddress,
		Active: v.Info.Active, Balance: v.Info.Balance, Staked: v.Info.Staked, Cycle: v.Info.Cycle}
}

func TestWalletSessionGuards(t *testing.T) {
	c, _ := walletFixture(t, false)
	original := c.s
	for _, mutate := range []func(*State){
		func(s *State) { s.Node.ChainID = "NetXdQprcVkpaWU" },
		func(s *State) { s.Node.Synced = false },
		func(s *State) { s.Node.HeadTime = time.Now().Add(-2 * time.Minute) },
		func(s *State) { s.Node.HeadTime = time.Now().Add(time.Minute) },
		func(s *State) { s.Phase = "stopping" },
		func(s *State) { s.Report = nil },
		func(s *State) { s.Report = &account.Report{Address: walletManager, Delegate: "inactive"} },
		func(s *State) { s.Config.Address = walletOther },
		func(s *State) { s.LocalKey.Address = walletManager },
		func(s *State) { s.LocalKey.State = "blocked" },
	} {
		mutate(&c.s)
		if !errors.Is(c.StartWallet("tab"), notReady) {
			t.Fatal("открыт сеанс с некорректными условиями")
		}
		c.s = original
	}
	if c.StartWallet("") == nil || c.StartWallet("tab") != nil {
		t.Fatal("ошибка проверки идентификатора")
	}
	info := WalletAction{Cmd: "info"}
	conn := WalletAction{Cmd: "connected", Manager: walletManager}
	walletBlocked(t, c, WalletAction{Cmd: "connected", Manager: walletOther})
	walletBlocked(t, c, WalletAction{Cmd: "send", Manager: walletManager})
	v := walletOK(t, c, info)
	if v.Connected || v.Address != walletManager || v.Chain != octez.ChainID || v.KeyAddress != walletOther || v.PublicKey != c.s.LocalKey.PublicKey {
		t.Fatal("данные подключения")
	}
	verify := c.verifyWalletRPC
	c.verifyWalletRPC = func(context.Context) error { return wrongRPC }
	if _, err := c.WalletCall(t.Context(), "tab", conn); !errors.Is(err, wrongRPC) || c.Read().Wallet.Connected {
		t.Fatal("кошелёк подключён к чужой сети")
	}
	c.verifyWalletRPC = verify
	v = walletOK(t, c, conn)
	c.verifyWalletRPC = func(context.Context) error { return wrongRPC }
	if _, err := c.WalletCall(t.Context(), "tab", bindRequest(v)); !errors.Is(err, wrongRPC) {
		t.Fatal("перед подтверждением сеть не проверена повторно")
	}
	c.verifyWalletRPC = verify
	walletBlocked(t, c, bindRequest(v)) // ключ есть только в памяти
	if walletOK(t, c, WalletAction{Cmd: "disconnect", Manager: walletManager}).Connected {
		t.Fatal("кошелёк остался подключён")
	}
	c.wallet.expires = time.Now().Add(-time.Second)
	walletBlocked(t, c, info)
}

func TestWalletStaleResponse(t *testing.T) {
	c, w := walletFixture(t, false)
	if err := c.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	conn := WalletAction{Cmd: "connected", Manager: walletManager}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c.inspectWallet = func(context.Context, int, string) (account.WalletInfo, error) {
		cancel()
		return *w, nil
	}
	if _, err := c.WalletCall(ctx, "tab", conn); err == nil || c.Read().Wallet.Connected {
		t.Fatal("проигнорирована отмена во время чтения RPC")
	}
	c.inspectWallet = func(context.Context, int, string) (account.WalletInfo, error) {
		return *w, c.StartWallet("new")
	}
	walletBlocked(t, c, conn)
	c.CloseWallet("tab")
	if c.Read().Wallet.Connected || c.wallet.id != "new" {
		t.Fatal("старая вкладка изменила состояние новой")
	}
	if err := c.Do("address", walletOther); err != nil || c.wallet.id != "" {
		t.Fatal("при смене адреса сохранился сеанс Temple")
	}
}

func TestWalletOnlyOriginalTabCanAnswer(t *testing.T) {
	c, w := walletFixture(t, false)
	if err := c.StartWallet("old"); err != nil {
		t.Fatal(err)
	}
	// Вкладка закрылась после записи намерения, но до ответа Temple.
	a := WalletAttempt{ID: rand.Text(), Kind: "bind", Before: w.Staked, Level: w.Level, Created: time.Now().Unix(), KeyAddress: walletOther, Status: "review"}
	if err := c.recordLocked(a); err != nil {
		t.Fatal(err)
	}
	c.CloseWallet("old")
	if err := c.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	v := walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	if v.Attempt == nil || *v.Attempt != a || v.CanReset {
		t.Fatal("утрачена проверка предыдущего запроса")
	}
	for _, cmd := range []string{"rejected", "unknown", "submitted"} {
		d := WalletAction{Cmd: cmd, Manager: walletManager, ID: a.ID}
		if cmd == "submitted" {
			d.Hash = walletHash
		}
		if _, err := c.WalletCall(t.Context(), "old", d); !errors.Is(err, walletExpired) {
			t.Fatal("принят ответ из закрытой вкладки")
		}
		walletBlocked(t, c, d)
	}
	w.Level++
	w.Active = walletOther
	if walletOK(t, c, WalletAction{Cmd: "info"}).Attempt != nil {
		t.Fatal("активация ключа в новом блоке не закрыла запрос")
	}
}

func TestWalletPrepareFields(t *testing.T) {
	c, w := walletFixture(t, false)
	if err := c.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	d := bindRequest(walletOK(t, c, WalletAction{Cmd: "info"}))
	check := func(snapshot account.WalletInfo, request WalletAction, valid bool) {
		t.Helper()
		if err := validatePrepare(snapshot, request, walletOther); (err == nil) != valid {
			t.Fatalf("проверка запроса %+v, ошибка %v", request, err)
		}
	}
	check(*w, d, true)
	for _, change := range []func(*WalletAction){
		func(d *WalletAction) { d.Cycle++ },
		func(d *WalletAction) { d.KeyAddress = walletManager },
		func(d *WalletAction) { d.Active = "" },
		func(d *WalletAction) { d.Staked = "0" },
		func(d *WalletAction) { d.Balance = "1" },
		func(d *WalletAction) { d.Kind = "transfer" },
		func(d *WalletAction) { d.Amount = "1" },
	} {
		bad := d
		change(&bad)
		check(*w, bad, false)
	}
	current := *w
	current.Pending = walletManager
	check(current, d, false)
	current.Pending, current.Active, d.Active = "", walletOther, walletOther
	check(current, d, false)
	d.Kind = "stake"
	for _, amount := range []string{"", "0", "-1", "+1", "001", "0.5", "1e2", " 12", "9223372036854775808", w.Balance, "9330000000"} {
		d.Amount = amount
		check(current, d, false)
	}
	d.Amount = "6000000000"
	check(current, d, true)
	current.Balance = "9007199254740993"
	d.Balance, d.Amount = current.Balance, "9007199254740992"
	check(current, d, false) // сумма вне безопасного целочисленного диапазона JS
}

func TestWalletJournalGuard(t *testing.T) {
	c, w := walletFixture(t, false)
	if err := c.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	info := WalletAction{Cmd: "info"}
	path := filepath.Join(c.home, c.attemptName())
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	walletBlocked(t, c, info)
	a := WalletAttempt{ID: rand.Text(), Kind: "stake", Amount: "6000000000", Before: w.Staked, Level: w.Level, Created: time.Now().Unix(), KeyAddress: walletOther, Status: "unknown"}
	for _, mutate := range []func(*WalletAttempt){
		func(a *WalletAttempt) { a.Amount = "0" },
		func(a *WalletAttempt) { a.Amount = "9007199254740992" },
		func(a *WalletAttempt) { a.Kind = "bind" },
		func(a *WalletAttempt) { a.Hash = walletHash },
		func(a *WalletAttempt) { a.Before = "-1" },
		func(a *WalletAttempt) { a.Status = "submitted" },
		func(a *WalletAttempt) { a.Status, a.Hash = "submitted", "invalid" },
		func(a *WalletAttempt) { a.Level = 0 },
		func(a *WalletAttempt) { a.KeyAddress = "tz1" },
	} {
		bad := a
		mutate(&bad)
		raw, err := json.Marshal(bad)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := c.WalletCall(t.Context(), "tab", info); !errors.Is(err, attemptError) {
			t.Fatal("принята повреждённая запись", bad)
		}
	}
	if err := c.recordLocked(a); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	walletBlocked(t, c, info)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	reset := WalletAction{Cmd: "reset", Manager: walletManager, ID: a.ID}
	walletBlocked(t, c, reset)
	a.Created -= 300
	if err := c.recordLocked(a); err != nil {
		t.Fatal(err)
	}
	walletBlocked(t, c, reset) // время прошло, но блок не изменился
	w.Level++
	v := walletOK(t, c, info)
	if !v.CanReset || v.Attempt == nil || *v.Attempt != a {
		t.Fatal("не восстановлена неподтверждённая операция")
	}
	walletBlocked(t, c, WalletAction{Cmd: "reset", Manager: walletManager, ID: rand.Text()})
	if walletOK(t, c, reset).Attempt != nil || walletOK(t, c, info).Attempt != nil {
		t.Fatal("запись не закрыта")
	}
}

func TestWalletRealKey(t *testing.T) {
	c, w := walletFixture(t, true)
	if err := c.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	info := WalletAction{Cmd: "info"}
	conn := WalletAction{Cmd: "connected", Manager: walletManager}
	bind := bindRequest(walletOK(t, c, info))
	walletBlocked(t, c, bind)
	walletOK(t, c, conn)
	c.stopSigning = func() {}
	walletBlocked(t, c, bind)
	c.stopSigning = nil
	// Двойной щелчок не должен открыть два запроса в расширении.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := c.WalletCall(t.Context(), "tab", bind)
			results <- err
		}()
	}
	if a, b := <-results, <-results; (a == nil) == (b == nil) {
		t.Fatal("ожидался ровно один успешный запрос", a, b)
	}
	v := walletOK(t, c, info)
	if !v.Busy || v.Attempt == nil || v.Attempt.Status != "review" || v.Attempt.KeyAddress != bind.KeyAddress {
		t.Fatal("не создан запрос смены ключа")
	}
	if c.StartWallet("new") == nil || c.Do("address", walletOther) == nil {
		t.Fatal("изменены параметры открытого запроса")
	}
	walletBlocked(t, c, bind)
	result := WalletAction{Cmd: "rejected", Manager: walletManager, ID: v.Attempt.ID}
	if v := walletOK(t, c, result); v.Busy || v.Attempt != nil {
		t.Fatal("отклонённый запрос остался активным")
	}
	v = walletOK(t, c, bind)
	walletBlocked(t, c, result) // запоздавший ответ предыдущего запроса
	result.Cmd, result.ID, result.Hash = "submitted", v.Attempt.ID, walletHash[:50]+"e"
	walletBlocked(t, c, result)
	result.Hash = walletHash
	walletBlocked(t, c, result) // хеш из вкладки нельзя принять как назначение
	if v.Bind == nil || v.Bind.Payload != "03-test" || walletOK(t, c, info).Bind != nil {
		t.Fatal("неверная область видимости операции")
	}
	result = WalletAction{Cmd: "injectBind", Manager: walletManager, ID: v.Attempt.ID, Signature: "test-signature"}
	for _, change := range []func(*WalletAction){
		func(a *WalletAction) { a.ID = "stale" },
		func(a *WalletAction) { a.Manager = walletOther },
		func(a *WalletAction) { a.Amount = "1" },
		func(a *WalletAction) { a.Signature = "" },
		func(a *WalletAction) { a.Hash = walletHash },
	} {
		bad := result
		change(&bad)
		walletBlocked(t, c, bad)
	}
	c.injectBind = func(_ context.Context, port int, manager string, k account.LocalKey, p account.BindPlan, s string, allowed func() bool) (string, error) {
		if !allowed() || manager != walletManager || k != c.s.LocalKey || p != *v.Bind || s != result.Signature || port != rpcPort {
			t.Fatal("изменён ответ")
		}
		walletBlocked(t, c, result)
		prior := walletOK(t, c, info)
		if !prior.Busy || prior.Attempt == nil || prior.Attempt.Status != "unknown" {
			t.Fatal("запрос не защищён перед отправкой")
		}
		return walletHash, nil
	}
	w.Level++
	v = walletOK(t, c, result)
	raw, err := os.ReadFile(filepath.Join(c.home, c.attemptName()))
	if err != nil || strings.Contains(string(raw), result.Signature) {
		t.Fatal("ошибка хранения результата")
	}
	w.Level--
	if v.Busy || v.Attempt == nil || v.Attempt.Status != "submitted" || v.Attempt.Hash != walletHash {
		t.Fatal("хеш не сохранён")
	}
	walletBlocked(t, c, result)
	c.Close()
	reopened, err := New(c.home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.Close)
	walletNode(t, reopened, w)
	if err = reopened.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	if restored := walletOK(t, reopened, conn); restored.Attempt == nil || *restored.Attempt != *v.Attempt {
		t.Fatal("запрос утрачен после перезапуска")
	}
	walletBlocked(t, reopened, bind)
	w.Pending, w.PendingCycle = bind.KeyAddress, w.Cycle+w.Delay+1
	if walletOK(t, reopened, info).Attempt == nil {
		t.Fatal("подтверждение в том же блоке")
	}
	w.Level++
	v = walletOK(t, reopened, info)
	if v.Attempt != nil || v.Pending != bind.KeyAddress || v.PendingCycle != w.PendingCycle {
		t.Fatal("не распознано назначение отложенного ключа")
	}
	walletBlocked(t, reopened, bind)
	stake := bind
	stake.Kind, stake.Amount = "stake", "6000000000"
	v = walletOK(t, reopened, stake)
	walletBlocked(t, reopened, WalletAction{Cmd: "injectBind", Manager: walletManager, ID: v.Attempt.ID, Signature: "stake"})
	walletOK(t, reopened, WalletAction{Cmd: "unknown", Manager: walletManager, ID: v.Attempt.ID})
	w.Level++
	w.Staked = "6000000099"
	if walletOK(t, reopened, info).Attempt == nil {
		t.Fatal("увеличение стейка на меньшую сумму закрыло запрос")
	}
	w.Level++
	w.Staked = "6000000100"
	if walletOK(t, reopened, info).Attempt != nil {
		t.Fatal("не распознано увеличение собственного стейка")
	}
	walletBlocked(t, reopened, stake)
}

type walletRoundTrip func(*http.Request) (*http.Response, error)

func (fn walletRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestTempleNetwork(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
		want bool
	}{
		{200, `"NetXsqzbfFenSTS"`, true},
		{200, `"NetXdQprcVkpaWU"`, false},
		{200, `"NetXsqzbfFenSTS"{}`, false},
		{200, `"NetXsqzbfFenSTS"` + strings.Repeat(" ", 129), false},
		{200, `{}`, false},
		{302, `"NetXsqzbfFenSTS"`, false},
		{500, `"NetXsqzbfFenSTS"`, false},
	} {
		count := 0
		err := verifyTempleNetwork(t.Context(), walletRoundTrip(func(req *http.Request) (*http.Response, error) {
			count++
			if req.URL.String() != "https://rpc.shadownet.teztnets.com/chains/main/chain_id" || req.Method != "GET" || req.Body != nil || req.Header.Get("Authorization") != "" {
				t.Fatal("неверный запрос проверки сети")
			}
			return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": {"https://elsewhere.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}))
		if (err == nil) != tc.want || count != 1 {
			t.Errorf("status %d result %v requests %d", tc.code, err, count)
		}
	}
}

func TestWalletConfirmBindSafety(t *testing.T) {
	c, w := walletFixture(t, true)
	if err := c.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	start := walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	req := bindRequest(start)
	clear := func() {
		t.Helper()
		a, err := c.attemptLocked()
		if err != nil || a == nil || a.Status != "unknown" {
			t.Fatal("не защищено от повтора")
		}
		a.Created -= 200
		if err := c.recordLocked(*a); err != nil {
			t.Fatal(err)
		}
		w.Level++
		walletOK(t, c, WalletAction{Cmd: "reset", Manager: walletManager, ID: a.ID})
	}
	confirm := func() WalletAction {
		t.Helper()
		v := walletOK(t, c, req)
		return WalletAction{Cmd: "injectBind", Manager: walletManager, ID: v.Attempt.ID, Signature: "test-signature"}
	}
	for _, change := range []func(){
		func() { w.Cycle++ }, func() { w.Balance = "2001" }, func() { w.Active = walletOther },
		func() { w.Pending = walletOther }, func() { w.Staked = "6000000000" }, func() { w.Level-- },
	} {
		r := confirm()
		old := *w
		change()
		walletBlocked(t, c, r)
		*w = old
		walletBlocked(t, c, r)
		clear()
	}
	r := confirm()
	c.injectBind = func(_ context.Context, _ int, _ string, _ account.LocalKey, _ account.BindPlan, _ string, allow func() bool) (string, error) {
		if !allow() {
			t.Fatal("ложная блокировка")
		}
		walletOK(t, c, WalletAction{Cmd: "disconnect", Manager: walletManager})
		if allow() {
			t.Fatal("сеанс закрыт, отправка разрешена")
		}
		return "", walletExpired
	}
	walletBlocked(t, c, r)
	clear()
	walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	r = confirm()
	c.injectBind = func(context.Context, int, string, account.LocalKey, account.BindPlan, string, func() bool) (string, error) {
		return walletHash, errors.New("ответ потерян")
	}
	walletBlocked(t, c, r)
	walletBlocked(t, c, r)
	v := walletOK(t, c, WalletAction{Cmd: "info"})
	if v.Busy || v.Attempt == nil || v.Attempt.Status != "unknown" || v.Attempt.Hash != walletHash {
		t.Fatal("хеш неизвестной операции утрачен")
	}
	clear()
	r = confirm()
	c.wallet.signingUntil = time.Now().Add(-time.Second)
	walletBlocked(t, c, r)
}
