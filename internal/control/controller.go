// Package control управляет одной локальной сессией выбранной сети.
package control

import (
	"baker/internal/chain"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"baker/internal/account"
	"baker/internal/desktop"
	"baker/internal/install"
	"baker/internal/octez"
	"baker/internal/platform"
	"baker/internal/power"
	"baker/internal/vault"
)

const rpcPort = 18732
const dalPort = 18733
const reserve int64 = 2 << 30

type Config struct {
	Hardware            ledgerRef     `json:",omitzero"`
	Watchdog            bool          `json:",omitempty"`
	Recovery            bool          `json:",omitempty"`
	Telegram            telegramRef   `json:",omitzero"`
	Payments            payoutProfile `json:",omitzero"`
	PayoutFee           string
	Vault               vaultRef `json:",omitzero"`
	Network, Wizard     string
	WatchOnly           bool
	Advanced            bool
	RewardsAddress      string `json:",omitempty"`
	ParticipantsAddress string `json:",omitempty"`
	RemindKey           string
	RemindCycle         int64
	Policy              string
	Theme               string
	FirstEvidence       string
	Consent             bool
	Login               bool
	Address             string
	Root                string
	NodeFolder          string `json:",omitempty"`
	Resume              bool
}
type Offer struct {
	Kind, Title, Hash string
	Size              int64
	Libraries         *install.Requirements
	Approval          string
	Items             []SetupItem
	SkipSnapshot      bool
}
type Entry struct{ Time, Message string }
type State struct {
	Ledger                              LedgerState
	Center                              EventState
	Governance                          *GovernanceState `json:",omitempty"`
	Delegators                          DirectoryStatus
	Diagnostics                         DiagnosticState
	Updates                             UpdateState
	Watchdog                            WatchdogState
	Telegram                            TelegramState
	Payouts                             *PayoutState `json:",omitempty"`
	Dashboard                           DashboardState
	Unlock                              UnlockState
	Language, NetworkName, Notification string
	BakerStartLevel                     int64
	PendingAction                       string
	LaunchStage, LaunchError            string
	LaunchNonce                         string
	Config                              Config
	Fresh, LocalNode, LocalServices     bool
	Machine                             platform.Machine
	Battery                             power.Battery
	Protection, ProtectionInfo          string
	Version, NodeError                  string
	NetworkID                           string
	Port                                int
	Phase, Task, Problem, Step          string
	Bytes, Total                        int64
	Try                                 int
	Offer                               *Offer
	Node                                octez.Status
	Metrics                             Metrics
	Report                              *account.Report
	LocalKey                            account.LocalKey
	ManagedSigner, ManagedSignerInfo    string
	Wallet                              WalletStatus
	AccountError                        string
	DAL, Signer, Baker, ServiceError    string
	DALPeers, DALPort                   int
	DALInfo, DALFailure                 string
	Events                              []Entry
}
type Controller struct {
	ledger                       ledgerSession
	center                       *eventSession
	centerRead                   func(context.Context, int, string) (account.Schedule, error)
	centerNotify                 func(string, string, string) error
	bakerStopRequested           bool
	governance                   governanceService
	participants                 participantService
	health                       diagnosticSession
	updates                      updateSession
	watch                        watchSession
	alerts                       alertSession
	payments                     payoutService
	dashboard                    dashboardSession
	unlock                       unlockSession
	launch                       *launchAttempt
	setup                        *setupPlan
	installNode, installServices setupInstaller
	notifyActivation             func(string, string, int64) error
	switching                    bool
	mu                           sync.Mutex
	s                            State
	home, exe                    string
	ctx                          context.Context
	close                        context.CancelFunc
	wg                           sync.WaitGroup
	stop                         context.CancelFunc
	stopAux, stopSigning         context.CancelFunc
	auxDone                      chan struct{}
	plan                         install.Plan
	guard                        power.Guard
	check                        chan struct{}
	clientCheck                  chan struct{}
	refreshStorage, refreshHead  chan struct{}
	samples                      measurements
	headTime                     time.Time
	snapshotAfterStop            bool
	fetchSnapshot                func(context.Context, install.Plan, string, func(int64)) error
	planSnapshot                 func(context.Context) (install.Plan, error)
	run                          func(context.Context, string, string, int, func(string)) error
	probe                        func(context.Context, int) (octez.Status, error)
	delays                       []time.Duration
	requirements                 func(bool) install.Requirements
	installLibraries             func(context.Context, bool, []string) error
	keyPrompt                    func(context.Context) (*os.File, error)
	managed                      managedProcess
	wallet                       walletSession
	inspectWallet                func(context.Context, int, string) (account.WalletInfo, error)
	verifyWalletRPC              func(context.Context) error
	prepareBind                  func(context.Context, int, string, account.LocalKey, account.WalletInfo) (account.BindPlan, error)
	injectBind                   func(context.Context, int, string, account.LocalKey, account.BindPlan, string, func() bool) (string, error)
}

func New(home string) (*Controller, error) {
	if err := platform.PrivateDir(home); err != nil {
		return nil, err
	}
	cfg, err := loadConfig(home, chain.Current().Name)
	if err != nil {
		return nil, err
	}
	cfg.Network = chain.Current().Name
	if err := platform.PrivateDir(cfg.Root); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Controller{home: home, ctx: ctx, close: cancel, check: make(chan struct{}, 1), clientCheck: make(chan struct{}, 1), run: octez.Run, probe: octez.Probe, delays: []time.Duration{3 * time.Second, 10 * time.Second, 30 * time.Second}}
	c.refreshStorage, c.refreshHead = make(chan struct{}, 1), make(chan struct{}, 1)
	c.installNode, c.installServices = install.InstallNode, install.InstallServices
	c.fetchSnapshot = install.FetchSnapshot
	c.planSnapshot = install.PlanSnapshot
	c.requirements = install.MacRequirements
	c.installLibraries = install.InstallMissing
	// Автозапуск принадлежит приложению, оба профиля используют одну запись ОС.
	cfg.Login = power.LoginEnabled()
	c.s = State{LaunchNonce: rand.Text(), Config: cfg, NetworkName: cfg.Network, Language: "ru", NetworkID: octez.ChainID, Port: rpcPort, Machine: platform.Local(cfg.Root), Battery: power.Read(), Phase: "idle", Protection: "off", DAL: "off", Baker: "off", Signer: "unknown"}
	c.initLedgerLocked()
	c.unlock.store = vault.System()
	c.initAlerts()
	c.keyPrompt = desktop.KeyPassword
	c.notifyActivation = desktop.NotifyActivation
	c.s.ManagedSigner = "off"
	c.inspectWallet = account.InspectWallet
	c.verifyWalletRPC = verifyTempleRPC
	c.prepareBind = account.PrepareBind
	c.injectBind = account.InjectBind
	c.s.Metrics.NodeBytes = -1
	c.detect()
	c.health.request = make(chan struct{}, 1)
	c.health.probe = probeHealth
	return c, nil
}
func (c *Controller) detect() {
	path, v, err := octez.Detect(filepath.Join(c.home, "bin"))
	c.s.NodeError = ""
	if err != nil {
		c.s.NodeError = err.Error()
		path = ""
		v = ""
	}
	c.exe = path
	c.s.Version = v
}
func (c *Controller) Start(background bool) { c.start(background, false) }
func (c *Controller) StartAtLogin()         { c.start(true, true) }
func (c *Controller) start(background, login bool) {
	c.spawn(func() { c.dashboard.history.Run(c.ctx) })
	c.mu.Lock()
	c.refreshParticipantsLocked()
	c.mu.Unlock()
	c.spawn(c.monitorPower)
	c.spawn(c.monitorDiagnostics)
	c.spawn(c.connection)
	c.spawn(c.monitorHead)
	c.spawn(c.monitorStorage)
	c.spawn(c.monitorCenter)
	if c.updates.view.Current != "" {
		c.spawn(c.monitorUpdates)
	}
	if login {
		c.mu.Lock()
		launched := c.startAtLoginLocked(c.launchServiceLocked)
		c.mu.Unlock()
		if launched {
			return
		}
	}
	if background && c.Read().Config.Resume {
		if err := c.Do("start", ""); err != nil {
			c.log(err.Error())
		}
	}
}
func (c *Controller) spawn(fn func()) {
	c.wg.Add(1)
	go func() { defer c.wg.Done(); fn() }()
}
func (c *Controller) Close() {
	c.close()
	c.wg.Wait()
	c.mu.Lock()
	c.clearCenterLocked()
	c.mu.Unlock()
	c.guard.Close()
}
func (c *Controller) Read() State { return c.ReadState(false) }

// История с адресами нужна только при открытой вкладке выплат.
func (c *Controller) ReadState(withPayouts bool) State { return c.ReadTabs(withPayouts, false) }
func (c *Controller) ReadTabs(withPayouts, withGovernance bool) State {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireSigningLocked()
	c.expireLedgerLocked()
	s := c.s
	if !c.switching {
		s.Center = c.centerViewLocked(time.Now())
	}
	if withGovernance {
		s.Governance = c.governanceViewLocked()
	}
	if withPayouts {
		s.Payouts = c.payoutViewLocked()
	}
	s.Config.Hardware = ledgerRef{}
	s.Ledger.Block = c.ledgerBlockLocked(false)
	s.Config.Payments = payoutProfile{}
	s.Config.Telegram = telegramRef{}
	s.Telegram = c.telegramStateLocked()
	s.Watchdog = c.watchStateLocked()
	s.Updates = c.updateViewLocked()
	s.Diagnostics = c.diagnosticViewLocked(time.Now())
	s.Unlock = c.unlockStateLocked()
	s.Config.Vault = vaultRef{}
	s.Config.RewardsAddress = ""
	s.Config.ParticipantsAddress = ""
	s.Delegators = c.participantStatusLocked(time.Now())
	s.Dashboard = c.dashboardLocked(time.Now())
	if s.Config.Address != "" {
		if a, e := c.attemptLocked(); e != nil {
			s.PendingAction = "error"
		} else if a != nil {
			s.PendingAction = a.Kind
		}
	}
	s.Fresh = c.fresh()
	s.Metrics = c.currentMetrics(time.Now())
	s.LocalNode = c.exe == filepath.Join(c.home, "bin", "octez-node")
	s.LocalServices = c.installedServices()
	s.Events = append([]Entry{}, c.s.Events...)
	if chain.Current().Name == "mainnet" {
		for _, p := range []*string{&s.NodeError, &s.Problem, &s.Step, &s.AccountError, &s.ProtectionInfo, &s.ManagedSignerInfo, &s.ServiceError, &s.DALInfo, &s.DALFailure, &s.Wallet.Message, &s.LocalKey.Message} {
			*p = networkText(*p)
		}
		for i := range s.Events {
			s.Events[i].Message = networkText(s.Events[i].Message)
		}
	}
	return s
}
func (c *Controller) log(msg string) { c.mu.Lock(); defer c.mu.Unlock(); c.event(msg) }
func (c *Controller) event(msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	msg = strings.ReplaceAll(msg, c.s.Config.Root, "[Shadownet]")
	msg = strings.ReplaceAll(msg, c.home, "[Профиль]")
	if len([]rune(msg)) > 350 {
		msg = string([]rune(msg)[:350]) + "…"
	}
	c.s.Events = append(c.s.Events, Entry{time.Now().Format("15:04:05"), msg})
	if len(c.s.Events) > 120 {
		c.s.Events = c.s.Events[1:]
	}
}
func (c *Controller) save(cfg Config) error {
	if (cfg.Address != c.s.Config.Address || cfg.WatchOnly != c.s.Config.WatchOnly) && c.hasUnlockLocked() {
		return errors.New("Сначала отключите сохранение пароля в настройках подписанта")
	}
	changed := cfg.Address != c.s.Config.Address || cfg.Network != c.s.Config.Network
	if cfg.WatchOnly || !cfg.Watchdog || cfg.Hardware != (ledgerRef{}) {
		cfg.Recovery = false
	}
	if changed {
		cfg.PayoutFee = ""
		cfg.Payments = payoutProfile{}
		cfg.ParticipantsAddress = ""
		cfg.RewardsAddress = ""
	}
	if err := platform.Store(c.home, "config.json", cfg); err != nil {
		return fmt.Errorf("Сохранение настроек: %w", err)
	}
	if changed || cfg.Payments != c.s.Config.Payments || cfg.PayoutFee != c.s.Config.PayoutFee || cfg.WatchOnly != c.s.Config.WatchOnly {
		c.clearPayoutsLocked()
	}
	if changed || cfg.Root != c.s.Config.Root || cfg.WatchOnly != c.s.Config.WatchOnly {
		c.clearGovernanceLocked()
	}
	if changed || cfg.ParticipantsAddress != c.s.Config.ParticipantsAddress {
		c.clearParticipantsLocked()
	}
	if changed || cfg.RewardsAddress != c.s.Config.RewardsAddress {
		c.clearRewardsLocked()
	}
	if changed {
		c.dashboard.totals = nil
		c.dashboard.pending = false
	}
	prev := c.s.Config
	if changed || cfg.Root != prev.Root || cfg.WatchOnly != prev.WatchOnly || cfg.NodeFolder != prev.NodeFolder {
		c.clearCenterLocked()
	} else if e := c.center; e != nil {
		revokeRewards := cfg.RewardsAddress == "" && prev.RewardsAddress != ""
		revokePeople := cfg.ParticipantsAddress == "" && prev.ParticipantsAddress != ""
		if revokeRewards || revokePeople {
			e.revoke(revokeRewards, revokePeople)
			c.flushCenterLocked(e, time.Now())
		}
	}
	c.s.Config = cfg
	if cfg.Hardware != prev.Hardware {
		c.s.Ledger.Selected = cfg.Hardware != (ledgerRef{})
		c.s.LocalKey = c.selectedKeyLocked()
		c.s.LaunchNonce, c.s.LaunchError = rand.Text(), ""
		c.s.Signer, c.s.ManagedSigner, c.s.ManagedSignerInfo = "unknown", "off", ""
		c.s.Notification, c.s.ServiceError, c.unlock.vote = "", "", ""
		c.watchResetLocked()
	}
	if changed || cfg.Hardware != prev.Hardware || cfg.WatchOnly != prev.WatchOnly {
		c.resetLedgerLocked("")
	}
	if prev.Watchdog && !cfg.Watchdog {
		c.stopAlertsLocked()
	}
	if changed || cfg.Root != prev.Root || cfg.WatchOnly != prev.WatchOnly || cfg.NodeFolder != prev.NodeFolder {
		c.stopAlertsLocked()
		c.resetDiagnosticsLocked()
		c.watchResetLocked()
	} else if c.watch.grant != nil && (cfg.Vault != prev.Vault || !cfg.Recovery) {
		c.watchDisarmLocked("disarmed")
	}
	return nil
}
func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
func (c *Controller) monitorPower() {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	last := time.Now()
	for {
		cfg := c.Read().Config
		b := power.Read()
		free := platform.Free(cfg.Root)
		c.mu.Lock()
		if cfg.Root != c.s.Config.Root {
			c.mu.Unlock()
			continue
		}
		if c.s.Battery.Source == "ac" && b.Source == "battery" {
			c.event("Отключено питание. Проверьте заряд батареи.")
		}
		c.s.Battery = b
		c.s.Machine.Disk = free
		if time.Now().Round(0).Sub(last.Round(0)).Abs() > 20*time.Second {
			c.wakeLocked()
		}
		last = time.Now()
		c.watchTickLocked(last)
		if c.stop != nil && c.s.Phase != "stopping" {
			if power.Critical(b) {
				c.stopLocked("Низкий заряд. Подключите питание.")
			}
			if free >= 0 && free < reserve {
				c.stopLocked("На диске осталось меньше 2 ГиБ. Освободите место.")
			}
		}
		active := c.stop != nil
		c.mu.Unlock()
		state, detail := c.guard.Update(active, cfg.Policy, b)
		c.mu.Lock()
		if state != c.s.Protection && state != "off" {
			c.event(detail)
		}
		c.s.Protection = state
		c.s.ProtectionInfo = detail
		c.mu.Unlock()
		select {
		case <-c.ctx.Done():
			return
		case <-t.C:
		case <-c.clientCheck:
		}
	}
}
func (c *Controller) connection() {
	for {
		n, t := platform.Connection(c.ctx, octez.ChainID)
		c.mu.Lock()
		c.s.Machine.Network = n
		c.s.Machine.Clock = t
		c.mu.Unlock()
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(60 * time.Second):
		case <-c.check:
		}
	}
}
func (c *Controller) stopLocked(reason string) {
	c.watchStopLocked(reason != "")
	c.cancelLaunchLocked("interrupted")
	c.stopManagedSignerLocked()
	c.clearWalletLocked()
	if c.stop == nil {
		return
	}
	c.s.Phase = "stopping"
	c.s.Problem = reason
	if reason != "" {
		c.event(reason)
	}
	if c.stopSigning != nil {
		c.stopSigning()
	}
	if c.stopAux != nil {
		c.stopAux()
	}
	c.stop()
	cfg := c.s.Config
	cfg.Resume = false
	if err := c.save(cfg); err != nil {
		c.event(err.Error())
	}
}

var busy = errors.New("Сначала остановите текущую задачу")

func (c *Controller) Do(cmd, value string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil || c.switching {
		return errors.New("Приложение завершает работу")
	}
	c.expireLedgerLocked()
	if strings.HasPrefix(cmd, "ledger") {
		return c.ledgerCommandLocked(cmd, value)
	}
	if c.ledgerActiveLocked() {
		switch cmd {
		case "stop", "stopSigner", "bakeStop", "dalStop", "cancelLaunch", "theme", "language", "check":
		default:
			return busy
		}
	}
	if c.s.Ledger.Selected && (cmd == "address" && strings.TrimSpace(value) != c.s.Config.Address || cmd == "wizard" && value == "existing") {
		return busy
	}
	if (cmd == "planServices" || cmd == "confirm" && value == "planServices" || cmd == "planSetup") && c.incompatibleServicesLocked() {
		return errServiceVersion
	}
	if strings.HasPrefix(cmd, "update") {
		return c.updateCommandLocked(cmd, value)
	}
	if c.updatingLocked() && cmd != "stop" && cmd != "theme" {
		return busy
	}
	cfg := c.s.Config
	if cfg.WatchOnly && (cmd == "startSigner" || cmd == "bake" || cmd == "createConsensusKey" || cmd == "dal") {
		return errors.New("В режиме наблюдения подпись отключена")
	}
	switch cmd {
	case "eventNative", "eventToggle", "eventPayout", "eventRead", "eventTest", "eventRefresh":
		return c.centerCommandLocked(cmd, value)
	case "diagnosticCheck", "diagnosticRepair":
		return c.diagnosticCommandLocked(cmd, value)
	case "watchdog", "watchRecovery", "watchArm":
		return c.watchCommandLocked(cmd, value)
	case "telegramSet", "telegramTest", "telegramToggle", "telegramForget":
		return c.telegramCommandLocked(cmd, value)
	case "stop", "bakeStop", "stopSigner", "dalStop", "cancelLaunch":
		if value != "" {
			return notReady
		}
		if (cmd != "cancelLaunch" || c.launch != nil) && (cmd != "stopSigner" || c.stopSigning == nil || c.launch != nil) {
			if c.stopSigning != nil {
				c.bakerStopRequested = true
			}
			c.diagnosticManualLocked(cmd)
			c.watchManualLocked(cmd)
			if c.unlock.busy {
				c.s.LaunchNonce = rand.Text()
			}
			if err := c.revokeLoginLocked(); err != nil {
				c.event(err.Error())
			}
		}
	case "unlockMode", "autoBake", "forgetUnlock":
		return c.unlockCommandLocked(cmd, value)
	case "startSigner", "bake", "launch", "launchCold":
		if c.unlock.busy {
			return busy
		}
	}
	if handled, err := c.launchCommandLocked(cmd, value); handled {
		return err
	}
	// До отмены или завершения общего плана не заменяем его отдельной задачей.
	if c.setup != nil {
		switch cmd {
		case "wizard", "start", "confirm", "planNode", "planSnapshot", "planServices", "createConsensusKey":
			return busy
		}
	}
	switch cmd {
	case "planSetup":
		return c.startSetupPlan(value)
	case "confirmSetup":
		return c.confirmSetup(value)
	case "wizard":
		return c.wizardLocked(value)
	case "remind":
		return c.remindLocked(value)
	case "startSigner", "stopSigner":
		return c.manageSigner(cmd, value)
	case "createConsensusKey":
		return c.startKey(value)
	case "switchSnapshot":
		if c.s.Task != "node" || c.stop == nil || c.s.Phase != "sync" || c.s.Node.ChainID != octez.ChainID || c.s.Node.Level != 0 || c.s.Node.Synced || c.stopAux != nil || c.stopSigning != nil {
			return errors.New("Состояние узла изменилось. Проверьте текущий уровень блока.")
		}
		c.snapshotAfterStop = true
		c.stopLocked("")
		return nil
	case "stop":
		c.snapshotAfterStop = false
		c.stopLocked("")
		return nil
	case "check":
		signal(c.check)
		signal(c.refreshHead)
		signal(c.refreshStorage)
		signal(c.clientCheck)
		if c.stop == nil {
			c.detect()
			c.s.Problem = ""
		}
		return nil
	case "payoutSetup", "payoutRefresh", "payoutVerify", "payoutDismiss":
		return c.payoutCommandLocked(cmd, value)
	case "payoutFee":
		return c.setPayoutFeeLocked(value)
	case "dashboardMode":
		if value != "advanced" && value != "simple" {
			return notReady
		}
		cfg.Advanced = value == "advanced"
		return c.save(cfg)
	case "governanceRefresh", "governanceReset":
		return c.governanceCommandLocked(cmd, value)
	case "delegators":
		return c.participantCommandLocked(value)
	case "rewards":
		// Согласие нельзя переносить на адрес, изменённый в другом окне.
		switch value {
		case "on:" + cfg.Network + ":" + cfg.Address:
			if !account.Valid(cfg.Address) {
				return notReady
			}
			cfg.RewardsAddress = cfg.Address
		case "off":
			cfg.RewardsAddress = ""
		default:
			return notReady
		}
		if err := c.save(cfg); err != nil {
			return err
		}
		c.refreshRewardsLocked()
		return nil
	case "theme":
		if value != "light" && value != "dark" {
			return errors.New("Выберите светлую или тёмную тему")
		}
		cfg.Theme = value
		return c.save(cfg)
	case "policy":
		if value != "ac" && value != "always" && value != "off" {
			return errors.New("Выберите режим питания")
		}
		cfg.Policy = value
		cfg.Consent = true
		defer signal(c.clientCheck)
		return c.save(cfg)
	case "login":
		if value != "on" && value != "off" || c.unlock.busy {
			return notReady
		}
		if value == "off" {
			if c.launch != nil && c.launch.login.Grant != "" {
				c.cancelLaunchLocked("cancelled")
			}
			if err := c.revokeLoginLocked(); err != nil {
				return err
			}
			cfg = c.s.Config
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		cfg.Login = value == "on"
		if err = power.SetLogin(cfg.Login, exe); err != nil {
			return err
		}
		return c.save(cfg)
	case "address":
		if c.stopAux != nil || c.managed.cancel != nil || c.s.Wallet.Busy {
			return busy
		}
		value = strings.TrimSpace(value)
		if value != "" && !account.Valid(value) {
			return errors.New("Укажите публичный адрес Tezos с корректной контрольной суммой")
		}
		if cfg.Address != value {
			if c.hasUnlockLocked() {
				return busy
			}
			c.s.LaunchNonce, c.s.LaunchError = rand.Text(), ""
			if !c.walletSettledLocked() {
				return attemptError
			}
			c.clearWalletLocked()
			cfg.FirstEvidence = ""
			cfg.RemindCycle = 0
			cfg.RemindKey = ""
			c.s.Notification = ""
		}
		cfg.Address = value
		c.s.Report = nil
		c.s.AccountError = ""
		c.s.ServiceError, c.s.DALFailure = "", ""
		c.s.Signer = "unknown"
		return c.save(cfg)
	case "dal", "dalStop", "bake", "bakeStop":
		return c.services(cmd, value)
	case "planNode", "planServices", "planSnapshot", "cancelOffer":
		if c.stop != nil {
			return busy
		}
		c.s.Offer = nil
		c.s.Problem = ""
		if cmd == "cancelOffer" {
			c.setup = nil
			return nil
		}
		if c.s.Phase == "planning" {
			return busy
		}
		if cmd == "planNode" && c.exe == filepath.Join(c.home, "bin", "octez-node") {
			return errors.New("Узел уже установлен в профиль")
		}
		if cmd == "planServices" && (c.exe != filepath.Join(c.home, "bin", "octez-node") || c.installedServices()) {
			return errors.New("Проверьте установку узла и служб в профиле")
		}
		if cmd == "planSnapshot" && c.exe == "" {
			return errors.New("Сначала установите Octez")
		}
		c.s.Phase = "planning"
		c.spawn(func() { c.offer(cmd) })
		return nil
	case "installLibraries":
		return c.startLibraries(value)
	case "start", "confirm":
		if c.stop != nil || c.s.Phase == "planning" {
			return busy
		}
		if cmd == "start" && c.exe == "" {
			return errors.New("Установите Octez и повторите проверку")
		}
		if cmd == "start" && !cfg.Consent {
			return errors.New("Сначала выберите режим питания")
		}
		if power.Critical(c.s.Battery) {
			return errors.New("Подключите питание")
		}
		required := reserve
		task := "node"
		if cmd == "confirm" {
			if value == "planSetup" || c.s.Offer == nil || c.s.Offer.Libraries != nil || c.s.Offer.Kind != value {
				return errors.New("Сначала проверьте объём загрузки")
			}
			if value == "planSnapshot" && (!cfg.Consent || c.exe == "") {
				return errors.New("Проверьте установку Octez и выберите режим питания")
			}
			required += c.plan.Size * 3
			task = value
		}
		if err := checkSpace(platform.Free(cfg.Root), required); err != nil {
			return err
		}
		if task != "node" {
			if err := checkSpace(platform.Free(c.home), required); err != nil && task != "planSnapshot" {
				return err
			}
		}
		return c.beginTaskLocked(task)
	}
	return errors.New("Неизвестная команда")
}

func (c *Controller) beginTaskLocked(task string) error {
	if c.updatingLocked() {
		return busy
	}
	c.s.LaunchNonce, c.s.LaunchError = rand.Text(), ""
	cfg := c.s.Config
	cfg.Resume = task == "node"
	if err := c.save(cfg); err != nil {
		return err
	}
	c.s.Offer = nil
	if task == "node" && c.s.Config.Watchdog {
		c.watchStopLocked(false)
	}
	if task == "node" {
		c.health.nodeFailure = ""
		c.invalidateProbeLocked()
		c.health.bakerFailure = false
		c.health.dalFailure = false
	}
	c.s.Try = 0
	c.s.Phase = "starting"
	c.s.Step = ""
	c.s.Problem = ""
	c.s.Task = task
	c.s.Bytes = 0
	c.s.Total = 0
	c.s.ServiceError, c.s.DALFailure = "", ""
	var ctx context.Context
	ctx, c.stop = context.WithCancel(c.ctx)
	c.spawn(func() { c.work(ctx, task, cfg.Root) })
	signal(c.clientCheck)
	return nil
}

func (c *Controller) fresh() bool {
	for _, name := range []string{"store", "context"} {
		if _, err := os.Lstat(filepath.Join(nodeDir(c.s.Config), name)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}
func (c *Controller) installedServices() bool {
	for _, name := range []string{"octez-dal-node", "octez-client", "octez-baker", "octez-accuser", "octez-signer"} {
		f, err := os.Lstat(filepath.Join(c.home, "bin", name))
		if err != nil || !f.Mode().IsRegular() || f.Mode()&0111 == 0 {
			return false
		}
	}
	return true
}
func (c *Controller) Choose(parent string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.updatingLocked() || c.switching || c.stop != nil || c.s.Phase == "planning" {
		return busy
	}
	root := filepath.Join(parent, "TezosBaker", chain.Current().Name)
	if root == c.s.Config.Root {
		return nil
	}
	if !filepath.IsAbs(parent) {
		return errors.New("Выберите локальную папку")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		return errors.New("Выберите пустое расположение для нового узла")
	}
	if err := platform.PrivateDir(root); err != nil {
		return err
	}
	cfg := c.s.Config
	cfg.Root = root
	cfg.NodeFolder = ""
	cfg.Resume = false
	if err := c.save(cfg); err != nil {
		return err
	}
	c.s.Machine = platform.Local(root)
	c.s.Metrics.NodeBytes = -1
	signal(c.refreshStorage)
	c.setup = nil
	c.s.Offer = nil
	c.s.Problem = ""
	signal(c.check)
	return nil
}
func (c *Controller) offer(kind string) {
	if c.offerLibraries(kind) {
		return
	}
	ctx, cancel := context.WithTimeout(c.ctx, 80*time.Second)
	defer cancel()
	var plan install.Plan
	var err error
	if kind == "planNode" {
		plan, err = install.PlanNode(ctx)
	} else if kind == "planServices" {
		plan, err = install.PlanServices(ctx)
	} else {
		plan, err = c.planSnapshot(ctx)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.s.Phase = "idle"
	if err != nil {
		c.s.Problem = err.Error()
		c.event(err.Error())
		return
	}
	if plan.Size <= 0 {
		c.s.Problem = "Размер загрузки не подтверждён"
		return
	}
	c.plan = plan
	c.s.Offer = &Offer{Kind: kind, Title: plan.Title, Hash: plan.Hash, Size: plan.Size}
}
func (c *Controller) work(ctx context.Context, task, root string) {
	var err error
	if task != "node" {
		if task == "planSetup" {
			err = c.runSetup(ctx, root)
		} else {
			err = c.fetch(ctx, task, root, c.plan)
		}
		if (task == "planSnapshot" || task == "planSetup") && err == nil {
			// Подтверждение загрузок разрешает запуск только узла в этой же задаче.
			c.mu.Lock()
			if ctx.Err() == nil {
				cfg := c.s.Config
				cfg.Resume = true
				c.setup = nil
				if err = c.save(cfg); err == nil {
					c.s.Task = "node"
					c.s.Phase = "starting"
					c.s.Bytes, c.s.Total = 0, 0
					task = "node"
				}
			}
			c.mu.Unlock()
		}
	}
	if task == "node" {
		err = c.runNode(ctx, root)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cancelled := ctx.Err() != nil
	if task == "node" && !cancelled && err != nil {
		c.invalidateProbeLocked()
		c.health.nodeFailure = "stopped"
		if errors.Is(err, octez.ErrWrongChain) {
			c.health.nodeFailure = "wrong"
		}
	}
	signal(c.health.request)
	if task == "node" && !cancelled && err != nil && c.s.Config.Watchdog {
		if errors.Is(err, octez.ErrWrongChain) {
			c.watchBlockedLocked(time.Now(), "changed")
		} else {
			c.watchBlockedLocked(time.Now(), "exhausted")
		}
	}
	c.stop()
	c.setup = nil
	c.stop = nil
	c.s.Task = ""
	c.s.Phase = "idle"
	c.s.Node = octez.Status{}
	c.samples.resetLocal()
	c.s.Report = nil
	c.s.Signer = "unknown"
	c.s.AccountError = ""
	if err != nil {
		c.s.Problem = err.Error()
		c.event(err.Error())
	} else if cancelled && !c.snapshotAfterStop {
		c.event("Задача завершена")
	}
	if c.ctx.Err() == nil && c.s.Config.Resume {
		cfg := c.s.Config
		cfg.Resume = false
		_ = c.save(cfg)
	}
	// Сначала показываем размер и хеш. До подтверждения загрузки нет.
	offer := c.snapshotAfterStop || ((task == "planNode" && (c.s.Config.Wizard != "new" || c.installedServices()) || task == "planServices" && c.s.Config.Wizard == "new") && !cancelled && c.fresh())
	c.snapshotAfterStop = false
	if offer && err == nil && c.s.Problem == "" && c.ctx.Err() == nil && c.exe != "" {
		c.s.Phase = "planning"
		c.spawn(func() { c.offer("planSnapshot") })
	}
	signal(c.refreshStorage)
	signal(c.clientCheck)
}
func (c *Controller) fetch(ctx context.Context, task, root string, plan install.Plan) error {
	c.mu.Lock()
	if ctx.Err() != nil {
		c.mu.Unlock()
		return nil
	}
	if task == "planServices" && c.incompatibleServicesLocked() {
		c.mu.Unlock()
		return errServiceVersion
	}
	c.s.Task = task
	c.s.Bytes = 0
	exe := c.exe
	c.s.Total = plan.Size
	c.s.Phase = "download"
	c.s.Step = plan.Title
	c.event("Загрузка • " + plan.Title)
	c.mu.Unlock()
	progress := func(count int64) { c.mu.Lock(); c.s.Bytes = count; c.mu.Unlock() }
	if task == "planNode" || task == "planServices" {
		installer := c.installNode
		if task == "planServices" {
			installer = c.installServices
		}
		err := installer(ctx, plan, filepath.Join(c.home, "bin"), progress)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		// Установленные до отмены файлы уже опубликованы. При повторной
		// попытке они не должны попасть в список загрузок.
		c.mu.Lock()
		c.detect()
		c.event("Установка Octez завершена")
		c.mu.Unlock()
		return nil
	}
	return c.importSnapshot(ctx, exe, root, plan, progress)
}
func freePort(port int) bool {
	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func checkSpace(free, required int64) error {
	if free < required {
		return errors.New("Проверьте свободное место на диске. Требуется дополнительный запас для данных узла.")
	}
	return nil
}

func (c *Controller) wakeLocked() {
	c.watchWakeLocked(time.Now())
	c.invalidateProbeLocked()
	c.s.LaunchNonce = rand.Text()
	c.cancelLaunchLocked("interrupted")
	c.stopManagedSignerLocked()
	c.clearWalletLocked()
	c.event("После паузы повторно проверяем сеть и службы")
	c.samples = measurements{}
	c.headTime = time.Time{}
	signal(c.refreshHead)
	signal(c.refreshStorage)
	if c.s.Phase == "ready" || c.s.Phase == "sync" {
		c.s.Phase = "reconnect"
	}
	if c.s.DAL == "ready" {
		c.s.DAL = "waiting"
		c.s.DALPeers = 0
	}
	c.s.Node = octez.Status{}
	c.s.Report = nil
	c.s.Signer = "unknown"
	if c.stopSigning != nil {
		c.stopSigning()
		if c.watch.grant == nil {
			c.s.ServiceError = "После пробуждения повторно подтвердите запуск бейкера."
		}
	}
	signal(c.check)

}

func (c *Controller) expireSigningLocked() {
	if c.s.Wallet.Busy && time.Now().After(c.wallet.signingUntil) {
		if c.wallet.intent == "governance" {
			c.clearWalletLocked()
			return
		}
		c.s.Wallet.Busy = false
		c.s.Wallet.Message = "Проверьте результат запроса в Temple перед повторной попыткой."
	}
}
