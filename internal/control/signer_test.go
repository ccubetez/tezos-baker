package control

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/desktop"
	"baker/internal/octez"
)

const signerTestAddress = "tz1burnburnburnburnburnburnburjAYjjX"

func signerTestNode(c *Controller) {
	_, c.stop = context.WithCancel(c.ctx)
	c.s.Task = "node"
	c.s.Phase = "ready"
	c.s.Node.Synced = true
	c.s.Node.HeadTime = time.Now()
	c.s.Node.ChainID = octez.ChainID
	c.s.Config.Address = signerTestAddress
	c.s.Report = &account.Report{Address: signerTestAddress, Delegate: "active", Consensus: signerTestAddress}
}

func TestManagedSignerRestrictions(t *testing.T) {
	c := newKeyController(t, false)
	if c.Do("startSigner", "confirmed") == nil || c.Do("stopSigner", "data") == nil {
		t.Fatal("неожиданный запуск")
	}
	signerTestNode(c)
	c.stopSigning = func() { t.Error("нельзя останавливать работающий бейкер") }
	if c.Do("stopSigner", "") == nil {
		t.Fatal("остановка подписанта при работающем бейкере")
	}
	c.stopSigning = nil
	if c.Do("startSigner", "confirmed") == nil {
		t.Fatal("нет ключа")
	}
	c.s.LocalKey = account.LocalKey{State: "ready", Address: signerTestAddress}
	if c.Do("startSigner", "confirmed") == nil {
		t.Fatal("управляющий ключ не подходит")
	}
	c.s.LocalKey.Address = "fake"
	c.s.Node.ChainID = "mainnet"
	if c.Do("startSigner", "confirmed") == nil {
		t.Fatal("неверная сеть")
	}
	c.s.Node.ChainID = octez.ChainID
	if c.Do("startSigner", "") == nil || c.Do("startSigner", "untrusted") == nil {
		t.Fatal("не получено подтверждение")
	}
	c.managed.prompt = func(context.Context) (*os.File, error) {
		t.Error("нельзя запрашивать пароль для непроверенного файла")
		return nil, nil
	}
	if err := c.Do("startSigner", "confirmed"); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	if s := c.Read(); s.ManagedSigner != "failed" || s.ManagedSignerInfo == "" {
		t.Fatal("пропущен исполняемый файл")
	}
}

func waitForSigner(t *testing.T, c *Controller) {
	t.Helper()
	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		s := c.Read()
		switch s.ManagedSigner {
		case "ready":
			if s.Signer != "unknown" || s.Baker != "off" || s.Report.Ready {
				t.Fatal("локальный подписант не активирует делегата")
			}
			return
		case "failed", "off":
			t.Fatal("запуск прерван", s.ManagedSignerInfo)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("истекло время запуска")
}

// Временный зашифрованный профиль. Только GET публичного ключа, без подписей
// и сети. При занятом порте чужую службу не трогаем.
func TestRealManagedSigner(t *testing.T) {
	c := newKeyController(t, true)
	var b [20]byte
	rand.Read(b[:])
	pass := "тест-🔐" + hex.EncodeToString(b[:])
	c.keyPrompt = func(context.Context) (*os.File, error) { return testPipe(strings.Repeat(pass+"\n", 2)) }
	if err := c.Do("createConsensusKey", ""); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	if c.Read().LocalKey.State != "ready" {
		t.Fatal("ключ не создан")
	}
	signerTestNode(c)
	start := func() {
		t.Helper()
		if err := c.Do("startSigner", "confirmed"); err != nil {
			t.Fatal(err)
		}
	}
	verify := func(state string) {
		t.Helper()
		until := time.Now().Add(8 * time.Second)
		for time.Now().Before(until) && c.Read().ManagedSigner != state {
			time.Sleep(20 * time.Millisecond)
		}
		if s := c.Read(); s.ManagedSigner != state || s.ManagedSignerInfo == "" {
			t.Fatal("неверное состояние", s.ManagedSigner, s.ManagedSignerInfo)
		}
		c.wg.Wait()
		if c.managed.cancel != nil {
			t.Fatal("сессия осталась активна")
		}
	}
	l, err := net.Listen("tcp4", "127.0.0.1:6732")
	if err != nil {
		t.Skip("порт подписанта занят")
	}
	defer l.Close()
	c.managed.prompt = func(context.Context) (*os.File, error) {
		t.Error("нельзя запрашивать пароль при занятом порте")
		return nil, nil
	}
	start()
	verify("failed")
	if err = c.Do("stopSigner", ""); err != nil || freePort(6732) {
		t.Fatal("затронут внешний процесс")
	}
	l.Close()

	c.managed.prompt = func(context.Context) (*os.File, error) { return nil, desktop.ErrPasswordCancelled }
	start()
	verify("off")
	c.managed.prompt = func(context.Context) (*os.File, error) { return nil, errors.New(pass) }
	start()
	verify("failed")
	c.managed.prompt = func(context.Context) (*os.File, error) { return testPipe(pass + "-incorrect\n") }
	start()
	verify("failed")
	if !strings.Contains(c.Read().ManagedSignerInfo, "пароль") || !freePort(6732) {
		t.Fatal("не обработан неверный пароль")
	}

	calls := 0
	c.managed.prompt = func(context.Context) (*os.File, error) { calls++; return testPipe(pass + "\n") }
	start()
	if c.Do("startSigner", "confirmed") == nil || c.Do("address", "") == nil {
		t.Fatal("повторный запуск в процессе")
	}
	waitForSigner(t, c)
	if freePort(6732) || c.Do("startSigner", "confirmed") == nil {
		t.Fatal("подписант не запущен или запущен дважды")
	}
	if err = c.Do("stopSigner", ""); err != nil {
		t.Fatal(err)
	}
	verify("off")
	if !freePort(6732) || calls != 1 {
		t.Fatal("неверное число запусков")
	}
	start()
	waitForSigner(t, c)
	c.mu.Lock()
	c.s.Node.Synced = false
	c.mu.Unlock()
	verify("failed")
	if !freePort(6732) {
		t.Fatal("после рассинхронизации процесс остался активным")
	}
	c.s.Node.Synced = true
	start()
	waitForSigner(t, c)
	c.close()
	c.wg.Wait()
	if c.Read().ManagedSigner != "off" || !freePort(6732) {
		t.Fatal("не завершён процесс")
	}
	raw, _ := json.Marshal(c.Read())
	for _, marker := range []string{pass, "edesk", "edsk", "encrypted:", "secret_keys"} {
		if bytes.Contains(raw, []byte(marker)) {
			t.Fatal("закрытые данные в состоянии или журнале")
		}
	}
	if err = filepath.WalkDir(c.keyDir(), func(path string, d os.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return e
		}
		raw, e := os.ReadFile(path)
		if bytes.Contains(raw, []byte(pass)) {
			t.Error("пароль на диске")
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
}
