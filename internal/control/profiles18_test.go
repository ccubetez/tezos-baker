package control

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/platform"
)

func TestProfileLegacyAndValidation(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "shadownet")
	fresh, err := loadConfig(home, "shadownet")
	if err != nil || fresh.Wizard != "welcome" || fresh.WatchOnly || fresh.Root != root {
		t.Fatal(fresh, err)
	}
	legacy := map[string]any{"Address": walletManager, "NodeFolder": "node-snapshot-33", "Root": root, "Policy": "ac"}
	if err := platform.Store(home, "config.json", legacy); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(home, "shadownet")
	if err != nil || cfg.Wizard != "new" || cfg.WatchOnly || cfg.Address != walletManager || cfg.NodeFolder != "node-snapshot-33" || cfg.Policy != "ac" {
		t.Fatal(cfg, err)
	}
	main := Config{Root: filepath.Join(home, "mainnet"), Network: "mainnet", Wizard: "welcome"}
	if err := platform.Store(home, "config.json", main); err != nil {
		t.Fatal(err)
	}
	if ValidateProfile(home, "mainnet") != nil || ValidateProfile(home, "shadownet") == nil {
		t.Fatal("cross-network profile accepted")
	}
	for _, mutate := range []func(*Config){
		func(c *Config) { c.Network = "" },
		func(c *Config) { c.Network = "shadownet" },
		func(c *Config) { c.Root = root },
		func(c *Config) { c.NodeFolder = "../other" },
		func(c *Config) { c.Wizard = "unknown" },
		func(c *Config) { c.Wizard = "existing" },
		func(c *Config) { c.Wizard = "new"; c.WatchOnly = true },
		func(c *Config) { c.Address = "not-an-address" },
	} {
		bad := main
		mutate(&bad)
		if err := platform.Store(home, "config.json", bad); err != nil {
			t.Fatal(err)
		}
		if ValidateProfile(home, "mainnet") == nil {
			t.Errorf("accepted invalid profile %+v", bad)
		}
	}
}

func TestProfileIdleSwitch(t *testing.T) {
	c := testController(t)
	seed := c.s
	calls := 0
	persist := func() error { calls++; return nil }
	for name, mutate := range map[string]func(){
		"stopping":  func() { c.s.Phase = "stopping" },
		"task":      func() { c.s.Task = "node" },
		"proposal":  func() { c.s.Offer = &Offer{} },
		"key":       func() { c.s.LocalKey.State = "creating" },
		"wallet":    func() { c.s.Wallet.Busy = true; c.wallet.signingUntil = time.Now().Add(time.Minute) },
		"baker":     func() { c.s.Baker = "running" },
		"dal":       func() { c.s.DAL = "starting" },
		"node":      func() { c.stop = func() {} },
		"aux":       func() { c.stopAux = func() {} },
		"signature": func() { c.stopSigning = func() {} },
		"signer":    func() { c.managed.cancel = func() {} },
	} {
		mutate()
		if err := c.SwitchProfile(persist); !errors.Is(err, busy) || calls != 0 || c.switching {
			t.Fatalf("%s: %v", name, err)
		}
		c.s = seed
		c.stop, c.stopAux, c.stopSigning, c.managed.cancel = nil, nil, nil, nil
	}
	if err := c.Do("address", walletManager); err != nil {
		t.Fatal(err)
	}
	a := WalletAttempt{Status: "review", Kind: "stake", ID: strings.Repeat("x", 26), Level: 23, Created: 1, Before: "0", Amount: "1"}
	if err := c.recordLocked(a); err != nil {
		t.Fatal(err)
	}
	if c.Read().PendingAction != "stake" || c.SwitchProfile(persist) != attemptError || calls != 0 {
		t.Fatal("lost pending wallet operation")
	}
	if c.Do("address", "") != attemptError || c.Do("address", walletOther) != attemptError || c.Do("wizard", "existing") != attemptError || c.s.Config.Address != walletManager {
		t.Fatal("pending journal hidden by mode or address change")
	}
	if err := os.WriteFile(filepath.Join(c.home, c.attemptName()), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if c.SwitchProfile(persist) != attemptError || calls != 0 {
		t.Fatal("ignored damaged wallet journal")
	}
	if err := c.recordLocked(WalletAttempt{Status: "cleared"}); err != nil {
		t.Fatal(err)
	}
	c.wallet.id = "tab"
	c.s.Wallet.Connected = true
	failed := errors.New("cannot save")
	if c.SwitchProfile(func() error { return failed }) != failed || c.switching || c.wallet.id != "tab" {
		t.Fatal("failed switch changed controller")
	}
	if err := c.SwitchProfile(persist); err != nil || calls != 1 || !c.switching || c.wallet.id != "" || c.s.Wallet.Connected {
		t.Fatal("idle switch", err)
	}
	if c.SwitchProfile(persist) == nil || calls != 1 || c.Do("wizard", "new") == nil || c.Choose(t.TempDir()) == nil {
		t.Fatal("old session still accepts input")
	}
}

func TestProfileWizardWatch(t *testing.T) {
	c, _ := walletFixture(t, false)
	c.stop = func() {}
	if !c.signerEligibleLocked(walletManager, c.s.LocalKey) {
		t.Fatal("fixture not ready")
	}
	if err := c.StartWallet("tab"); err != nil {
		t.Fatal(err)
	}
	c.managed.cancel = func() {}
	if c.Do("wizard", "existing") != busy {
		t.Fatal("changed mode during signing")
	}
	c.managed.cancel = nil
	if err := c.Do("wizard", "existing"); err != nil {
		t.Fatal(err)
	}
	if c.wallet.id != "" || c.signerEligibleLocked(walletManager, c.s.LocalKey) {
		t.Fatal("signing possible in watch mode")
	}
	for _, intent := range []string{"", "bind", "stake", "connect"} {
		if c.StartWalletFor("tab", intent) == nil {
			t.Fatal("wallet enabled", intent)
		}
	}
	walletBlocked(t, c, WalletAction{Cmd: "info"})
	for _, cmd := range []string{"bake", "dal", "startSigner", "createConsensusKey"} {
		if err := c.Do(cmd, ""); err == nil || !strings.Contains(err.Error(), "наблюдения") {
			t.Fatal(cmd, err)
		}
	}
	for _, mode := range []string{"existing", "dashboard", "welcome"} {
		if err := c.Do("wizard", mode); err != nil {
			t.Fatal(err)
		}
		saved, err := loadConfig(c.home, "shadownet")
		if err != nil || !saved.WatchOnly || saved.Wizard != mode || saved.Address != walletManager {
			t.Fatal(mode, saved, err)
		}
		if mode != "welcome" && c.Do("wizard", "new") == nil {
			t.Fatal("watch-only silently became signing account")
		}
	}
	if err := c.Do("wizard", "new"); err != nil {
		t.Fatal(err)
	}
	after, err := loadConfig(c.home, "shadownet")
	if err != nil || after.WatchOnly || after.Wizard != "new" || after.Address != "" || c.s.Report != nil || c.s.Signer != "unknown" {
		t.Fatal(after, err)
	}
	if c.Do("wizard", "invalid") == nil {
		t.Fatal("accepted invalid wizard mode")
	}
}

func TestProfileActivationReminder(t *testing.T) {
	c, _ := walletFixture(t, false)
	base := account.Report{Address: walletManager, Delegate: "active", Cycle: 483, PendingCycle: 485, Pending: walletOther, PendingCount: 1, Consensus: walletManager}
	c.s.Report = &base
	c.SetLanguage("ja")
	c.SetLanguage("unknown")
	if c.Read().Language != "ja" {
		t.Fatal("unsupported language accepted")
	}
	calls := 0
	c.notifyActivation = func(lang, network string, cycle int64) error {
		calls++
		if lang != "ja" || network != "Shadownet" || cycle != 485 {
			t.Errorf("bad notification %s %s %d", lang, network, cycle)
		}
		return nil
	}
	before := c.s
	for _, mutate := range []func(*account.Report){
		func(r *account.Report) { r.PendingCount = 2 },
		func(r *account.Report) { r.Pending = walletManager },
		func(r *account.Report) { r.PendingCycle = r.Cycle },
		func(r *account.Report) { r.Address = walletOther },
	} {
		r := base
		mutate(&r)
		c.s.Report = &r
		if c.Do("remind", "on") == nil {
			t.Fatal("invalid activation accepted", r)
		}
	}
	c.s = before
	guards := []func(*State){
		func(s *State) { s.Node.Synced = false },
		func(s *State) { s.Phase = "sync" },
		func(s *State) { s.Node.ChainID = "NetXdQprcVkpaWU" },
		func(s *State) { s.Node.HeadTime = time.Now().Add(-2 * time.Minute) },
		func(s *State) { s.Node.HeadTime = time.Now().Add(time.Minute) },
		func(s *State) { s.LocalKey.State = "none" },
		func(s *State) { s.LocalKey.Address = walletManager },
	}
	for i, mutate := range guards {
		mutate(&c.s)
		if c.Do("remind", "on") == nil {
			t.Fatal("invalid state accepted", i)
		}
		c.s = before
	}
	if err := c.Do("remind", "on"); err != nil {
		t.Fatal(err)
	}
	if saved, err := loadConfig(c.home, "shadownet"); err != nil || saved.RemindCycle != 485 || saved.RemindKey != walletOther {
		t.Fatal(saved, err)
	}
	active := account.Report{Address: walletManager, Consensus: walletOther, Cycle: 485}
	review := func(r account.Report) {
		c.mu.Lock()
		c.onDelegateLocked(r)
		c.mu.Unlock()
		c.wg.Wait()
	}
	pending := c.s
	for _, mutate := range guards {
		mutate(&c.s)
		review(active)
		c.s = pending
	}
	for _, mutate := range []func(*account.Report){
		func(r *account.Report) { r.Cycle-- },
		func(r *account.Report) { r.Consensus = walletManager },
		func(r *account.Report) { r.Address = walletOther },
	} {
		r := active
		mutate(&r)
		review(r)
	}
	if calls != 0 || c.s.Config.RemindCycle != 485 {
		t.Fatal("premature delivery")
	}
	review(active)
	review(active)
	if calls != 1 || c.s.Notification != "active" {
		t.Fatal(calls, c.s.Notification)
	}
	if saved, err := loadConfig(c.home, "shadownet"); err != nil || saved.RemindCycle != 0 || saved.RemindKey != "" {
		t.Fatal("reminder not cleared", saved, err)
	}
	c.notifyActivation = func(string, string, int64) error { return errors.New("notifications unavailable") }
	if err := c.Do("remind", "on"); err != nil {
		t.Fatal(err)
	}
	review(active)
	if c.s.Notification != "inApp" {
		t.Fatal("missing fallback")
	}
	if c.Do("remind", "on") != nil || c.Do("remind", "off") != nil {
		t.Fatal("cannot cancel reminder")
	}
	review(active)
	if c.s.Notification != "" || c.s.Config.RemindKey != "" || c.s.Config.RemindCycle != 0 {
		t.Fatal("canceled reminder fired")
	}
	if c.Do("remind", "on") != nil || c.Do("address", walletOther) != nil || c.s.Config.RemindKey != "" || c.s.Config.RemindCycle != 0 {
		t.Fatal("reminder carried to a different address")
	}
}
