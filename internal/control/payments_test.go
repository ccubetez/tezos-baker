package control

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
	"baker/internal/rewards"
)

func sampleSplit(_ context.Context, network, manager string, cycle, bps int64) (rewards.Split, error) {
	if network != chain.Current().Name || manager != walletManager {
		return rewards.Split{}, rewards.ErrNetwork
	}
	row := rewards.Share{Address: walletOther, Delegated: 100_000_000, Gross: 1_000_000, Fee: 100 * bps, Net: 1_000_000 - 100*bps}
	return rewards.Split{Cycle: cycle, FeeBPS: bps, Pool: 1_500_000, Own: 500_000, Gross: row.Gross, Fee: row.Fee, Net: row.Net, Rows: []rewards.Share{row}}, nil
}

func paymentFixture(t *testing.T) (*Controller, *account.WalletInfo, string) {
	t.Helper()
	c, w, _ := policyFixture(t)
	prefix := c.s.Config.Network + ":" + walletManager + ":"
	c.payments.calculate = sampleSplit
	c.payments.confirm = func(context.Context, string, string, string, []rewards.Transfer, int, int64) (bool, error) {
		return false, nil
	}
	if err := c.Do("payoutFee", prefix+"5"); err != nil {
		t.Fatal(err)
	}
	return c, w, prefix
}
func enablePayments(t *testing.T, c *Controller, prefix string) {
	t.Helper()
	if err := c.Do("payoutSetup", prefix+"on:481:1000000:5"); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
}
func startBatch(t *testing.T, c *Controller) WalletAction {
	t.Helper()
	v := c.ReadState(true).Payouts
	if v.Next == nil || v.Next.Total != "1900000" || v.Next.Lines[0].Address != walletOther {
		t.Fatalf("нет ожидаемого пакета %+v", v)
	}
	if err := c.StartWalletFor("tab", "payout:"+v.Next.ID); err != nil {
		t.Fatal(err)
	}
	initial := walletOK(t, c, WalletAction{Cmd: "info"})
	if initial.Intent != "payout" || initial.Payout == nil || initial.KeyAddress != "" || initial.PublicKey != "" || initial.Policy != nil || initial.Attempt != nil || initial.Bind != nil {
		t.Fatal("неверная область запроса")
	}
	raw, _ := json.Marshal(initial.Payout)
	var keys map[string]any
	if json.Unmarshal(raw, &keys) != nil || len(keys) != 5 || len(initial.Payout.Lines) != 1 {
		t.Fatal("неверная проекция")
	}
	initial.Payout.Lines[0].Amount = "1"
	linked := walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	if linked.Payout.Lines[0].Amount != "1900000" {
		t.Fatal("изменяемый снимок")
	}
	return WalletAction{Cmd: "prepare", Manager: walletManager, ID: v.Next.ID, Kind: "payout", Cycle: linked.Info.Cycle, Balance: linked.Info.Balance, Staked: linked.Info.Staked, Active: linked.Info.Active}
}

func TestPayoutSetupAndAccrual(t *testing.T) {
	c, w, prefix := paymentFixture(t)
	if c.Read().Payouts != nil || c.ReadState(true).Payouts.Enabled {
		t.Fatal("отсутствие согласия")
	}
	for _, bad := range []string{"", "mainnet:" + walletManager + ":on:481:0:5", prefix + "on:422:0:5", prefix + "on:483:0:5", prefix + "on:482:1:4", prefix + "on:482:-1:5", prefix + "on:482:9007199254740992:5"} {
		if c.Do("payoutSetup", bad) == nil {
			t.Fatal("принята настройка", bad)
		}
	}
	c.s.Config.WatchOnly = true
	if c.Do("payoutSetup", prefix+"on:481:0:5") == nil {
		t.Fatal("режим просмотра")
	}
	c.s.Config.WatchOnly = false
	enablePayments(t, c, prefix)
	v := c.ReadState(true).Payouts
	if len(v.Cycles) != 2 || v.Cycles[0].Cycle != 481 || v.Cycles[1].Cycle != 482 || v.Cycles[1].FeeBPS != 500 || v.Next.Total != "1900000" {
		t.Fatal(v)
	}
	if err := c.Do("payoutRefresh", strings.TrimSuffix(prefix, ":")); err != nil {
		t.Fatal(err)
	}
	if err := c.Do("payoutFee", prefix+"10.25"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	w.Cycle++
	c.s.Report.Cycle = w.Cycle
	c.refreshPayoutsLocked()
	c.mu.Unlock()
	c.wg.Wait()
	v = c.ReadState(true).Payouts
	if len(v.Cycles) != 3 || v.Cycles[0].FeeBPS != 500 || v.Cycles[2].FeeBPS != 1025 || v.Next.Total != "2797500" {
		t.Fatalf("ставки или остатки изменились %+v", v)
	}
	if c.Do("payoutSetup", prefix+"on:482:0:10.25") == nil {
		t.Fatal("повторная запись старого цикла")
	}
	if err := c.Do("payoutSetup", prefix+"off:481:0:10.25"); err != nil {
		t.Fatal(err)
	}
	if c.ReadState(true).Payouts.Next != nil || c.StartWalletFor("tab", "payout:"+v.Next.ID) == nil {
		t.Fatal("расчёт приостановлен")
	}
	if err := c.Do("address", walletOther); err != nil {
		t.Fatal(err)
	}
	if v := c.ReadState(true).Payouts; v.Enabled || len(v.Cycles) > 0 || c.s.Config.PayoutFee != "" {
		t.Fatal("смешаны профили")
	}
}

func TestPayoutRejectStaleAndMixedIntents(t *testing.T) {
	c, w, prefix := paymentFixture(t)
	enablePayments(t, c, prefix)
	d := startBatch(t, c)
	for _, f := range []func(*WalletAction){
		func(a *WalletAction) { a.Amount = "1" }, func(a *WalletAction) { a.ID = "bad" }, func(a *WalletAction) { a.Kind = "stake" },
		func(a *WalletAction) { a.KeyAddress = walletOther }, func(a *WalletAction) { a.Cmd = "injectBind" }, func(a *WalletAction) { a.Manager = walletOther },
		func(a *WalletAction) { a.Balance = "200" }, func(a *WalletAction) { a.Cmd = "reset" }, func(a *WalletAction) { a.Cycle-- },
		func(a *WalletAction) { a.Policy = &PolicyDraft{} }, func(a *WalletAction) { a.Signature = "test" },
	} {
		bad := d
		f(&bad)
		walletBlocked(t, c, bad)
	}
	w.Balance = "1900000"
	d.Balance = w.Balance
	walletOK(t, c, WalletAction{Cmd: "info"})
	walletBlocked(t, c, d)
	w.Balance = "2000000"
	d.Balance = w.Balance
	walletOK(t, c, WalletAction{Cmd: "info"})
	old := c.verifyWalletRPC
	c.verifyWalletRPC = func(context.Context) error { c.s.Report.HeadTime = time.Now().Add(-time.Hour); return nil }
	walletBlocked(t, c, d)
	c.verifyWalletRPC = old
	c.s.Report.HeadTime = time.Now()
	if c.ReadState(true).Payouts.Pending != nil {
		t.Fatal("некорректный резерв")
	}
	if err := c.Do("payoutSetup", prefix+"on:481:1:5"); err != nil {
		t.Fatal(err)
	}
	walletBlocked(t, c, d)
	if c.StartWalletFor("tab", "payout:"+d.ID) == nil {
		t.Fatal("устаревший пакет")
	}
}

func TestPayoutConcurrentPrepareRecoveryAndCSV(t *testing.T) {
	c, w, prefix := paymentFixture(t)
	enablePayments(t, c, prefix)
	d := startBatch(t, c)
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := c.WalletCall(t.Context(), "tab", d)
			if err == nil && v.Busy && !v.PayoutReadOnly {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal("двойная подготовка", accepted.Load())
	}
	if c.StartWalletFor("other", "payout:"+d.ID) == nil || c.Do("payoutFee", prefix+"1") == nil {
		t.Fatal("запрос ещё не завершён")
	}
	result := WalletAction{Cmd: "submitted", ID: d.ID, Manager: walletManager, Hash: walletHash}
	// Локальный RPC временно недоступен. Сохраняем хеш, без новой подписи.
	c.s.Phase = "sync"
	v := walletOK(t, c, result)
	if v.Busy || !v.PayoutReadOnly {
		t.Fatal("нет результата")
	}
	walletBlocked(t, c, result)
	c.CloseWallet("tab")
	newer, err := New(c.home)
	if err != nil {
		t.Fatal(err)
	}
	defer newer.Close()
	c = newer
	walletNode(t, c, w)
	c.s.Report.HeadTime, c.s.Report.Cycle, c.s.Report.Level, c.s.Node.Protocol = time.Now(), w.Cycle, w.Level, account.BindProtocol
	if pv := c.ReadState(true).Payouts; pv.Pending == nil || pv.Pending.Hash != walletHash || pv.Next != nil {
		t.Fatalf("потерян резерв %+v", pv)
	}
	if c.StartWalletFor("tab", "payout:"+d.ID) == nil || c.Do("payoutDismiss", d.ID+":NOT_PAID") == nil {
		t.Fatal("повтор после перезапуска")
	}
	seen := false
	c.payments.confirm = func(ctx context.Context, n, address, h string, lines []rewards.Transfer, port int, level int64) (bool, error) {
		seen = n == "shadownet" && address == walletManager && h == walletHash && port == rpcPort && level == w.Level && len(lines) == 1 && lines[0].Amount == "1900000" && lines[0].Address == walletOther
		return seen, nil
	}
	if err = c.Do("payoutVerify", d.ID+":"+walletHash); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	pv := c.ReadState(true).Payouts
	if !seen || pv.Pending != nil || pv.Next != nil || len(pv.Due) != 0 || len(pv.Batches) != 1 || pv.Batches[0].Status != "paid" {
		t.Fatalf("платёж не учтён %+v", pv)
	}
	if c.StartWalletFor("tab", "payout:"+d.ID) == nil {
		t.Fatal("повторный платёж")
	}
	for kind, want := range map[string]string{"history": walletHash, "split": "950000", "due": "reserved_mutez"} {
		var buf bytes.Buffer
		if err := writePayoutCSV(&buf, c.payments.cache.book, "shadownet", walletManager, kind, 482); err != nil {
			t.Fatal(err)
		}
		if _, err := csv.NewReader(bytes.NewReader(buf.Bytes())).ReadAll(); err != nil || !strings.Contains(buf.String(), want) {
			t.Fatal(kind, err)
		}
	}
}

func TestPayoutUnknownAndRejection(t *testing.T) {
	for _, result := range []string{"rejected", "unknown", "submitted"} {
		t.Run(result, func(t *testing.T) {
			c, _, prefix := paymentFixture(t)
			enablePayments(t, c, prefix)
			d := startBatch(t, c)
			walletOK(t, c, d)
			answer := WalletAction{Cmd: result, ID: d.ID, Manager: walletManager}
			c.payments.confirm = func(context.Context, string, string, string, []rewards.Transfer, int, int64) (bool, error) {
				return false, rewards.ErrFailed
			}
			if result == "submitted" {
				answer.Hash = walletHash
			}
			walletOK(t, c, answer)
			c.wg.Wait()
			walletBlocked(t, c, d)
			v := c.ReadState(true).Payouts
			if result == "unknown" {
				if v.Next != nil || v.Pending == nil || c.Do("payoutDismiss", d.ID+":NOT_PAID") == nil {
					t.Fatal("повтор при неизвестном результате")
				}
				if err := c.Do("payoutVerify", d.ID+":"+walletHash); err != nil {
					t.Fatal(err)
				}
				c.wg.Wait()
				if c.ReadState(true).Payouts.Pending == nil {
					t.Fatal("ручной хеш снял резерв без платежа")
				}
			} else if v.Next == nil || v.Next.ID == d.ID || v.Pending != nil {
				t.Fatal("не обновился пакет")
			}
		})
	}
}

func TestPayoutCancelAndErrors(t *testing.T) {
	c, _, prefix := paymentFixture(t)
	started := make(chan struct{})
	c.payments.calculate = func(ctx context.Context, n, a string, k, f int64) (rewards.Split, error) {
		close(started)
		<-ctx.Done()
		return sampleSplit(ctx, n, a, k, f)
	}
	if err := c.Do("payoutSetup", prefix+"on:481:0:5"); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := c.Do("payoutSetup", prefix+"off:481:0:5"); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	if v := c.ReadState(true).Payouts; v.Enabled || len(v.Cycles) != 0 {
		t.Fatal("поздний ответ после отмены")
	}
	for code, fail := range map[string]error{"notFinal": rewards.ErrNotFinal, "invalid": rewards.ErrNetwork, "unavailable": errors.New("timeout")} {
		c.payments.calculate = func(context.Context, string, string, int64, int64) (rewards.Split, error) {
			return rewards.Split{}, fail
		}
		if err := c.Do("payoutSetup", prefix+"off:481:0:5"); err != nil {
			t.Fatal(err)
		}
		enablePayments(t, c, prefix)
		if v := c.ReadState(true).Payouts; v.Problem != code || len(v.Cycles) != 0 || v.Next != nil {
			t.Fatal(code, v)
		}
	}
}
func TestPayoutMainnet(t *testing.T) {
	if os.Getenv("BAKER_PAYOUT_MAIN") != "1" {
		exe, e := os.Executable()
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(exe, "-test.run=^TestPayoutMainnet$")
		cmd.Env = append(os.Environ(), "BAKER_PAYOUT_MAIN=1")
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
		return
	}
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	c, _, prefix := paymentFixture(t)
	enablePayments(t, c, prefix)
	d := startBatch(t, c)
	walletBlocked(t, c, d)
	d.MainnetConfirmed = true
	if !walletOK(t, c, d).Busy {
		t.Fatal("подтверждение не принято")
	}
}
