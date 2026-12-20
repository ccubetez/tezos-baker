package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/ledger"
)

func usbFixture(t *testing.T) (*Controller, ledger.Device, chan struct{}) {
	t.Helper()
	c := newLaunchRig(t).Controller
	device := ledger.Device{URI: "ledger://masculine-pig-stupendous-dugong/ed25519/2h/0h", Key: c.s.LocalKey, Version: "2.5.0", Model: "Ledger"}
	c.s.LocalKey = account.ReadLocalKey(c.keyDir())
	lost := make(chan struct{})
	c.ledger.watch = func(context.Context) (<-chan struct{}, error) { return lost, nil }
	c.ledger.scan = func(_ context.Context, home, network string, index int) (ledger.Device, error) {
		if home != c.home || network != "shadownet" || index != 2 {
			t.Error("wrong network")
		}
		return device, nil
	}
	c.ledger.authorize = func(_ context.Context, home, network string, expected ledger.Device) (ledger.Device, error) {
		if expected != device || network != "shadownet" || home != c.home {
			t.Error("unexpected authorization")
		}
		expected.Authorized = true
		return expected, nil
	}
	c.ledger.check = func(_ context.Context, home, network string, expected ledger.Device) error {
		if expected.Key != device.Key || expected.URI != device.URI || network != "shadownet" || home != c.home {
			t.Error("invalid check")
		}
		return nil
	}
	return c, device, lost
}

func usbStep(t *testing.T, c *Controller, cmd string) LedgerState {
	t.Helper()
	s := c.Read()
	if err := c.Do(cmd, s.Ledger.Scope); err != nil {
		t.Fatalf("%s blocked (%s): %v", cmd, s.Ledger.Block, err)
	}
	c.wg.Wait()
	return c.Read().Ledger
}
func TestUSBPairReviewAndRestore(t *testing.T) {
	c, d, _ := usbFixture(t)
	old := c.Read()
	c.s.Config.Watchdog, c.s.Config.Recovery = true, true
	reviewed := usbStep(t, c, "ledgerScan")
	if reviewed.Selected || reviewed.Authorized || reviewed.Stage != "review" || reviewed.Address != d.Key.Address || reviewed.Scope == old.Ledger.Scope {
		t.Fatal(reviewed)
	}
	if c.Do("ledgerPair", old.Ledger.Scope) == nil || c.Do("address", "") == nil || c.Do("createConsensusKey", "") == nil || c.SwitchProfile(func() error { return nil }) == nil {
		t.Fatal("review bypassed")
	}
	if c.Read().LocalKey != old.LocalKey {
		t.Fatal("scan replaced previous key")
	}
	selected := usbStep(t, c, "ledgerPair")
	state := c.Read()
	if !selected.Selected || !selected.Authorized || !selected.Verified || state.LocalKey != d.Key || state.Config.Recovery || state.LaunchNonce == old.LaunchNonce {
		t.Fatal(selected, state.LocalKey)
	}
	data, _ := json.Marshal(state)
	if strings.Contains(string(data), "ledger://") || strings.Contains(string(data), "Hardware") {
		t.Fatal("hardware locator exposed")
	}
	if c.Do("ledgerLocal", reviewed.Scope) == nil || c.Do("address", "") == nil || c.Do("wizard", "existing") == nil {
		t.Fatal("stale confirmation or address change allowed")
	}
	restored, err := New(c.home)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	s := restored.Read()
	if !s.Ledger.Selected || s.Ledger.Verified || s.Ledger.Authorized || s.Ledger.Stage != "idle" || s.LocalKey != d.Key || s.Ledger.Scope == selected.Scope {
		t.Fatal(s.Ledger)
	}
	restored.ledger.watch, restored.ledger.check = c.ledger.watch, c.ledger.check
	if !usbStep(t, restored, "ledgerCheck").Verified {
		t.Fatal("fresh check failed")
	}
	if usbStep(t, restored, "ledgerLocal").Selected || restored.Read().LocalKey != old.LocalKey {
		t.Fatal("software key was not restored")
	}
	if _, err := os.Stat(filepath.Join(c.home, "shadownet-ledger", d.Key.Address, "secret_keys")); err != nil {
		t.Fatal("switch removed the hardware wallet")
	}
}
func TestUSBPairMismatchAndExpiry(t *testing.T) {
	c, d, lost := usbFixture(t)
	old := c.Read()
	view := usbStep(t, c, "ledgerScan")
	c.ledger.until = time.Now().Add(-time.Second)
	if c.Do("ledgerPair", view.Scope) == nil || c.Read().Ledger.Problem != "timeout" {
		t.Fatal("stale review did not expire")
	}
	usbStep(t, c, "ledgerScan")
	c.ledger.authorize = func(context.Context, string, string, ledger.Device) (ledger.Device, error) {
		d.URI = "ledger://other-test-device-name/ed25519/2h/0h"
		d.Authorized = true
		return d, nil
	}
	if s := usbStep(t, c, "ledgerPair"); s.Selected || s.Problem != "changed" {
		t.Fatal(s)
	}
	close(lost)
	if s := usbStep(t, c, "ledgerScan"); s.Selected || s.Problem != "lost" {
		t.Fatal(s)
	}
	c.ledger.watch = func(context.Context) (<-chan struct{}, error) { return nil, ledger.ErrUSBMissing }
	if s := usbStep(t, c, "ledgerScan"); s.Selected || s.Problem != "missing" || c.Read().LocalKey != old.LocalKey {
		t.Fatal(s)
	}
}
func TestUSBCancelScan(t *testing.T) {
	c, _, _ := usbFixture(t)
	c.ledger.scan = func(ctx context.Context, _ string, _ string, _ int) (ledger.Device, error) {
		<-ctx.Done()
		return ledger.Device{}, ctx.Err()
	}
	if err := c.Do("ledgerScan", c.Read().Ledger.Scope); err != nil {
		t.Fatal(err)
	}
	if s := usbStep(t, c, "ledgerCancel"); s.Busy || s.Selected || s.Problem != "" || s.Stage != "idle" {
		t.Fatal(s)
	}
}
func TestUSBRemovalStopsSignerAndBaker(t *testing.T) {
	c, d, lost := usbFixture(t)
	usbStep(t, c, "ledgerScan")
	usbStep(t, c, "ledgerPair")
	var checked, stopped atomic.Bool
	c.managed.prompt = func(context.Context) (*os.File, error) {
		t.Error("unexpected software password dialog")
		return nil, errors.New("unexpected")
	}
	c.ledger.check = func(context.Context, string, string, ledger.Device) error { checked.Store(true); return nil }
	started := make(chan struct{})
	c.ledger.run = func(op context.Context, home string, key account.LocalKey, uri string, valid func(bool) bool) error {
		if !checked.Load() || key != d.Key || uri != d.URI || home != c.home || !valid(true) {
			t.Error("unverified USB session")
			return errors.New("rejected")
		}
		close(started)
		<-op.Done()
		if valid(true) {
			t.Error("unplugged USB still valid")
		}
		return op.Err()
	}
	if err := c.Do("startSigner", "confirmed"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no USB signer")
	}
	c.mu.Lock()
	c.stopSigning = func() { stopped.Store(true) }
	c.mu.Unlock()
	close(lost)
	c.wg.Wait()
	s := c.Read()
	if !stopped.Load() || s.ManagedSigner != "failed" || s.Signer == "ready" || s.Ledger.Verified || s.Ledger.Problem != "lost" || !s.Ledger.Selected {
		t.Fatal(s.Ledger, s.Signer, s.ManagedSigner)
	}
	c.stopSigning = nil
	c.ledger.check = func(context.Context, string, string, ledger.Device) error {
		return errors.New("secret command output should not reach UI")
	}
	c.ledger.watch = func(context.Context) (<-chan struct{}, error) { return make(chan struct{}), nil }
	if err := c.Do("startSigner", "confirmed"); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	state, _ := json.Marshal(c.Read())
	if strings.Contains(string(state), "secret command") || c.Read().Ledger.Problem != "failed" {
		t.Fatal("unsafe device error")
	}
}

func TestUSBRevokeIdleWallet(t *testing.T) {
	c, _, _ := usbFixture(t)
	c.wallet.id = "stale"
	c.wallet.signingUntil = time.Now().Add(time.Minute)
	c.s.Wallet.Busy = true
	if c.Do("ledgerScan", c.Read().Ledger.Scope) == nil || c.wallet.id == "" {
		t.Fatal("interrupted pending operation")
	}
	c.s.Wallet.Busy = false
	c.s.Wallet.Connected = true
	if s := usbStep(t, c, "ledgerScan"); s.Stage != "review" || c.wallet.id != "" || c.s.Wallet.Connected {
		t.Fatal("idle wallet session survived scan")
	}
}

// Проверенный Octez создаёт одноразовый программный ключ в изолированной
// папке теста. Проверяем, что переключение не перезаписывает этот кошелёк.
func TestUSBPreservesOctezSoftwareKey(t *testing.T) {
	c, _ := walletFixture(t, true)
	before := c.Read().LocalKey
	path := filepath.Join(c.keyDir(), "secret_keys")
	encrypted, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, d, lost := usbFixture(t)
	c.ledger.watch = func(context.Context) (<-chan struct{}, error) { return lost, nil }
	c.ledger.scan = func(context.Context, string, string, int) (ledger.Device, error) { return d, nil }
	c.ledger.authorize = func(context.Context, string, string, ledger.Device) (ledger.Device, error) {
		d.Authorized = true
		return d, nil
	}
	usbStep(t, c, "ledgerScan")
	if !usbStep(t, c, "ledgerPair").Selected || c.Read().LocalKey != d.Key || before == d.Key {
		t.Fatal("не выбран Ledger")
	}
	if usbStep(t, c, "ledgerLocal").Selected || c.Read().LocalKey != before {
		t.Fatal("не восстановлен ключ Octez")
	}
	same, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(encrypted, same) {
		t.Fatal("изменилось хранилище программного ключа")
	}
}
