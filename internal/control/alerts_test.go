package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"baker/internal/chain"
	"baker/internal/telegram"
)

const sampleBot = "123456789:" + "abcdefghijklmnopqrstuvw"
const sampleChat = "-100987643251"

type fakeTelegram struct {
	unavailable                          bool
	calls                                []string
	texts                                []string
	id                                   string
	saveErr, testErr, sendErr, deleteErr error
	onSend                               func(context.Context) error
}

func (f *fakeTelegram) Available() bool { return !f.unavailable }
func (f *fakeTelegram) Test(_ context.Context, token, chat, text string) error {
	f.calls = append(f.calls, "test")
	if token != sampleBot || chat != sampleChat {
		return telegram.ErrInvalid
	}
	f.texts = append(f.texts, text)
	return f.testErr
}
func (f *fakeTelegram) Save(_ context.Context, id, token, chat string) error {
	f.calls = append(f.calls, "save")
	if token != sampleBot || chat != sampleChat || len(id) != 64 {
		return telegram.ErrInvalid
	}
	f.id = id
	return f.saveErr
}
func (f *fakeTelegram) Send(ctx context.Context, id, text string) error {
	f.calls = append(f.calls, "send")
	if id != f.id || id == "" {
		return telegram.ErrStorage
	}
	f.texts = append(f.texts, text)
	if f.onSend != nil {
		return f.onSend(ctx)
	}
	return f.sendErr
}
func (f *fakeTelegram) Delete(_ context.Context, id string) error {
	f.calls = append(f.calls, "delete")
	if id != f.id || id == "" {
		return telegram.ErrStorage
	}
	return f.deleteErr
}

func alertSetupForTest(t *testing.T, c *Controller, bot *fakeTelegram) TelegramState {
	t.Helper()
	c.alerts.client = bot
	raw, _ := json.Marshal(telegramSetup{chain.Current().Name, sampleBot, sampleChat})
	if err := c.Do("telegramSet", string(raw)); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	return c.Read().Telegram
}

func emitAlerts(c *Controller, codes ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, code := range codes {
		c.alertLocked(code)
	}
}

func TestTelegramConfigAndPrivacy(t *testing.T) {
	c := testController(t)
	f := &fakeTelegram{}
	c.alerts.client = f
	if v := c.Read().Telegram; v.Enabled || v.Saved || !v.Available || v.Busy || v.LastSent != 0 {
		t.Fatal(v)
	}
	emitAlerts(c, "disk", "offline")
	for _, command := range []struct{ cmd, value string }{
		{"telegramSet", `{"Network":"mainnet","Token":"x","ChatID":"y"}`},
		{"telegramSet", `{"Network":"shadownet","Token":"x","ChatID":"y","Address":"bad"}`},
		{"telegramSet", `{"Network":"shadownet"}{}`},
		{"telegramToggle", "shadownet:on"}, {"telegramTest", "shadownet"}, {"telegramForget", "shadownet"},
	} {
		if c.Do(command.cmd, command.value) == nil {
			t.Fatal("unexpected command", command.cmd)
		}
	}
	if len(f.calls) != 0 {
		t.Fatal("contacted bot without authorization")
	}
	v := alertSetupForTest(t, c, f)
	if !v.Saved || !v.Enabled || v.Busy || v.Status != "tested" || v.Error != "" || v.LastSent <= 0 ||
		strings.Join(f.calls, " ") != "test save" {
		t.Fatal(v, f.calls)
	}
	emitAlerts(c, "disk")
	c.wg.Wait()
	if len(f.calls) != 2 {
		t.Fatal("automatic alert when Watchdog disabled")
	}
	b, err := os.ReadFile(filepath.Join(c.home, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := json.Marshal(c.Read())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{sampleBot, sampleChat, f.id} {
		if bytes.Contains(b, []byte(secret)) || bytes.Contains(api, []byte(secret)) {
			t.Fatal("secret or vault key leaked")
		}
	}
	ref := c.s.Config.Telegram
	if ref.id() != f.id || bytes.Contains(api, []byte(ref.ID)) || ref.valid("mainnet") {
		t.Fatal("wrong vault reference")
	}
	another := ref
	another.Network = "mainnet"
	if another.id() == ref.id() || another.valid("shadownet") {
		t.Fatal("mixed networks")
	}
	c.Close()
	next, err := New(c.home)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	next.alerts.client = f
	if v := next.Read().Telegram; !v.Saved || !v.Enabled || len(f.calls) != 2 {
		t.Fatal("unexpected message on restart", v)
	}
	for _, cmd := range []string{"telegramSet", "telegramToggle", "telegramTest", "telegramForget"} {
		if next.Do(cmd, "mainnet") == nil {
			t.Fatal("accepted wrong network", cmd)
		}
	}
	if err := next.Do("telegramToggle", "shadownet:off"); err != nil {
		t.Fatal(err)
	}
	if v := next.Read().Telegram; !v.Saved || v.Enabled {
		t.Fatal(v)
	}
	next.SetLanguage("ja")
	if err := next.Do("telegramTest", "shadownet"); err != nil {
		t.Fatal(err)
	}
	next.wg.Wait()
	if len(f.texts) != 2 || f.texts[1] != telegramMessage("ja", "test") || next.Read().Telegram.Enabled {
		t.Fatal("manual test incorrectly changed settings")
	}
	if err := next.Do("telegramToggle", "shadownet:on"); err != nil {
		t.Fatal(err)
	}
	f.deleteErr = errors.New(sampleBot)
	if err := next.Do("telegramForget", "shadownet"); err != nil {
		t.Fatal(err)
	}
	next.wg.Wait()
	if v := next.Read().Telegram; v.Error != "delete" || v.Enabled || !v.Saved {
		t.Fatal(v)
	}
	if next.Do("telegramToggle", "shadownet:on") == nil || next.Do("telegramTest", "shadownet") == nil {
		t.Fatal("used retired bot")
	}
	f.deleteErr = nil
	if err := next.Do("telegramForget", "shadownet"); err != nil {
		t.Fatal(err)
	}
	next.wg.Wait()
	if v := next.Read().Telegram; v.Enabled || v.Saved || v.LastSent != 0 || v.Error != "" || next.s.Config.Telegram != (telegramRef{}) {
		t.Fatal(v)
	}
}

func TestTelegramSetupFailure(t *testing.T) {
	cases := []struct {
		name         string
		bot          fakeTelegram
		calls, issue string
	}{
		{"unavailable vault", fakeTelegram{unavailable: true}, "", "storage"},
		{"rejected", fakeTelegram{testErr: fmt.Errorf("%w %s", telegram.ErrRejected, sampleBot)}, "test", "rejected"},
		{"unknown", fakeTelegram{testErr: errors.New(sampleBot)}, "test", "unavailable"},
		{"invalid", fakeTelegram{testErr: telegram.ErrInvalid}, "test", "invalid"},
		{"limited", fakeTelegram{testErr: telegram.ErrLimited}, "test", "limited"},
		{"vault", fakeTelegram{saveErr: telegram.ErrStorage}, "test save delete", "storage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testController(t)
			v := alertSetupForTest(t, c, &tc.bot)
			if v.Error != tc.issue || v.Enabled || v.Saved || v.Busy || strings.Join(tc.bot.calls, " ") != tc.calls {
				t.Fatal(v, tc.bot.calls)
			}
			state, err := json.Marshal(c.Read())
			if err != nil || bytes.Contains(state, []byte(sampleBot)) {
				t.Fatal("error not redacted")
			}
		})
	}
}

// Виртуальные часы позволяют проверить повторы и отмену без реального ожидания.
func simulatedAlerts(t *testing.T) (*Controller, *fakeTelegram) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r := telegramRef{Network: chain.Current().Name, ID: vaultID("test"), Enabled: true}
	f := &fakeTelegram{id: r.id()}
	c := &Controller{ctx: ctx, close: cancel}
	c.s.Config = Config{Watchdog: true, Telegram: r, Network: r.Network}
	c.s.NetworkName, c.s.Language = r.Network, "en"
	c.alerts.client = f
	return c, f
}

func TestTelegramCoalescing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := simulatedAlerts(t)
		emitAlerts(c, "test", "", sampleChat, "low disk "+sampleBot)
		synctest.Wait()
		if len(f.calls) != 0 {
			t.Fatal("untrusted data")
		}
		emitAlerts(c, "disk", "disk")
		synctest.Wait()
		emitAlerts(c, "disk")
		synctest.Wait()
		if len(f.calls) != 1 {
			t.Fatal(f.calls)
		}
		start := time.Now()
		emitAlerts(c, "offline", "rpc", "recovered")
		c.wg.Wait()
		if time.Since(start) != 3*time.Second {
			t.Fatal("rate limit")
		}
		if len(f.texts) != 2 || f.texts[1] != telegramMessage("en", "recovered") || c.alerts.worker != nil {
			t.Fatal(f.texts)
		}
		time.Sleep(5 * time.Minute)
		emitAlerts(c, "recovered")
		c.wg.Wait()
		if len(f.calls) != 3 {
			t.Fatal("cooldown did not expire")
		}
	})
}

func TestTelegramRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := simulatedAlerts(t)
		f.sendErr = telegram.ErrUnavailable
		start := time.Now()
		emitAlerts(c, "offline")
		c.wg.Wait()
		if len(f.calls) != 4 || time.Since(start) != 105*time.Second || c.alerts.issue != "unavailable" {
			t.Fatal(f.calls, time.Since(start))
		}
		f.sendErr = telegram.ErrRejected
		emitAlerts(c, "disk")
		c.wg.Wait()
		emitAlerts(c, "node")
		c.wg.Wait()
		if len(f.calls) != 5 || c.alerts.issue != "rejected" {
			t.Fatal("retried permanent error")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		c, f := simulatedAlerts(t)
		start := time.Now()
		f.sendErr = telegram.ErrLimited
		emitAlerts(c, "offline")
		synctest.Wait()
		if c.alerts.status != "retry" || len(f.texts) != 1 {
			t.Fatal("not throttled")
		}
		f.sendErr = nil
		time.Sleep(59 * time.Second)
		emitAlerts(c, "recovered")
		c.wg.Wait()
		if time.Since(start) != time.Minute {
			t.Fatal("did not respect Retry-After")
		}
		if len(f.texts) != 2 || f.texts[1] != telegramMessage("en", "recovered") || c.alerts.issue != "" {
			t.Fatal(f.texts)
		}
	})
}

func TestTelegramCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, f := simulatedAlerts(t)
		f.onSend = func(ctx context.Context) error { <-ctx.Done(); return errors.New(sampleBot) }
		emitAlerts(c, "offline")
		synctest.Wait()
		start := time.Now()
		c.mu.Lock()
		c.stopAlertsLocked()
		c.mu.Unlock()
		c.wg.Wait()
		if c.alerts.issue != "" || c.alerts.status != "" || len(f.calls) != 1 || time.Since(start) > 0 {
			t.Fatal("late callback after cancel")
		}
		f.onSend = nil
		f.sendErr = telegram.ErrUnavailable
		emitAlerts(c, "disk")
		synctest.Wait()
		c.Close()
		if len(f.calls) != 2 || time.Since(start) > 0 {
			t.Fatal("shutdown blocked")
		}
	})
}

func TestTelegramTranslations(t *testing.T) {
	for _, code := range strings.Fields("test offline rpc stalled wake dal signer baker disk battery missed payout recovered changed blocked exhausted node started") {
		unique := map[string]bool{}
		for _, language := range strings.Fields("en ru es fr ja") {
			text := telegramMessage(language, code)
			if !strings.HasPrefix(text, "Tezos Baker · "+chain.Current().Title+"\n") || unique[text] || strings.Contains(text, "http") || strings.Contains(text, walletManager) {
				t.Fatal(code, language)
			}
			unique[text] = true
		}
	}
}

func TestTelegramWatchdogDelivery(t *testing.T) {
	c := testController(t)
	f := &fakeTelegram{}
	if !alertSetupForTest(t, c, f).Enabled {
		t.Fatal("setup failed")
	}
	if err := c.Do("watchdog", "shadownet:on"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.alerts.nextSend = time.Time{}
	c.s.ServiceError = sampleBot
	c.watchLogLocked(time.Now(), "missed", true)
	c.mu.Unlock()
	c.wg.Wait()
	if len(f.texts) != 2 || f.texts[1] != telegramMessage(c.s.Language, "missed") || strings.Contains(f.texts[1], sampleBot) {
		t.Fatal("incorrect notification")
	}
	c.mu.Lock()
	c.alerts.nextSend = time.Now().Add(time.Hour)
	c.watchLogLocked(time.Now(), "offline", true)
	c.mu.Unlock()
	if err := c.Do("watchdog", "shadownet:off"); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	if len(f.texts) != 2 || c.alerts.worker != nil || c.alerts.next != "" {
		t.Fatal("did not cancel pending alert")
	}
}
