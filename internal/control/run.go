package control

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
	"baker/internal/platform"
	"baker/internal/services"
)

// При отмене сначала завершаем подписание, затем DAL и в конце сам узел.
func (c *Controller) runNode(ctx context.Context, root string) error {
	for i := 0; ; i++ {
		if ctx.Err() != nil {
			return nil
		}
		if !freePort(rpcPort) {
			return fmt.Errorf("Порт %d уже занят. Чужой процесс оставлен без изменений.", rpcPort)
		}
		if platform.Free(root) < reserve {
			return errors.New("Освободите место на выбранном диске")
		}
		c.mu.Lock()
		c.s.Try = i
		c.s.Phase = "starting"
		c.s.Step = "Запускаем Octez"
		c.s.Node = octez.Status{}
		c.samples.resetLocal()
		exe := c.exe
		c.event("Запуск узла Shadownet")
		signal(c.refreshHead)
		c.mu.Unlock()
		err := c.session(ctx, exe, root)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, octez.ErrWrongChain) {
			return err
		}
		if err == nil {
			err = errors.New("Узел неожиданно остановился")
		}
		c.mu.Lock()
		if c.s.Config.Watchdog && c.s.Phase != "stopping" {
			c.watchInterruptLocked(time.Now(), "node")
			if c.watch.nodeStable {
				i = 0
				c.watch.nodeStable = false
			}
		}
		c.mu.Unlock()
		if i >= len(c.delays) {
			return fmt.Errorf("Автоповторы исчерпаны. %w", err)
		}
		c.mu.Lock()
		c.s.Phase = "retry"
		c.s.Node = octez.Status{}
		c.samples.resetLocal()
		c.s.Step = fmt.Sprintf("Повтор через %d с. %v", int(c.delays[i].Seconds()), err)
		c.event(c.s.Step)
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(c.delays[i]):
		}
	}
}
func (c *Controller) stopServices() {
	c.mu.Lock()
	c.cancelLaunchLocked("interrupted")
	c.stopManagedSignerLocked()
	c.clearWalletLocked()
	if c.stopSigning != nil {
		c.stopSigning()
	}
	if c.stopAux != nil {
		c.stopAux()
	}
	done := c.auxDone
	c.s.Node = octez.Status{}
	c.samples.resetLocal()
	c.s.Report = nil
	c.s.Signer = "unknown"
	c.mu.Unlock()
	if done != nil {
		<-done
	}
}
func (c *Controller) session(ctx context.Context, exe, root string) error {
	c.mu.Lock()
	dir := nodeDir(c.s.Config)
	c.mu.Unlock()
	child, stop := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- c.run(child, exe, dir, rpcPort, func(msg string) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.event(msg)
			if c.s.Phase == "starting" {
				c.s.Step = msg
			}
		})
	}()
	exited := false
	defer func() {
		c.stopServices()
		stop()
		if !exited {
			<-result
		}
	}()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var lost time.Time
	var nextCheck time.Time
	var checked string
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-result:
			exited = true
			return err
		case <-tick.C:
		}
		st, err := c.probe(ctx, rpcPort)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, octez.ErrWrongChain) || err == nil && st.ChainID != octez.ChainID {
			return octez.ErrWrongChain
		}
		c.mu.Lock()
		if ctx.Err() != nil {
			c.mu.Unlock()
			return nil
		}
		phase := c.s.Phase
		if err != nil {
			if phase != "starting" {
				c.s.Phase = "reconnect"
				c.s.Node = octez.Status{}
				c.samples.resetLocal()
				if lost.IsZero() {
					lost = time.Now()
					c.event("Нет ответа RPC. Проверяем локальный узел.")
				}
				if time.Since(lost) > 50*time.Second {
					c.mu.Unlock()
					return errors.New("Узел не отвечает")
				}
			}
		} else {
			lost = time.Time{}
			if c.s.Node.ChainID == "" {
				signal(c.refreshStorage)
			}
			c.s.Node = st
			c.samples.observeLocal(time.Now(), st.Level)
			if c.watchStalledLocked(time.Now()) {
				c.mu.Unlock()
				return errors.New("Узел не отвечает")
			}
			if st.Synced {
				c.s.Phase = "ready"
			} else {
				c.s.Phase = "sync"
			}
			if phase != c.s.Phase {
				if st.Synced {
					c.event("Узел синхронизирован")
				} else {
					c.event("Сеть Shadownet подтверждена. Ожидаем синхронизацию.")
				}
			}
		}
		address := c.s.Config.Address
		aux := c.stopAux != nil
		baking := c.stopSigning != nil
		if err != nil || !st.Synced {
			if c.watch.grant != nil || c.watch.hadNode {
				reason := "rpc"
				if err == nil {
					reason = "stalled"
					if st.Peers == 0 {
						reason = "offline"
					}
				}
				c.watchInterruptLocked(time.Now(), reason)
			}
			// При холодном старте дожидаемся первой синхронизации, но не
			// переносим разрешение через обрыв RPC или повторное подключение.
			if c.s.LaunchStage != "node" || phase == "ready" || (err != nil && phase != "starting") {
				c.cancelLaunchLocked("interrupted")
			}
			c.stopManagedSignerLocked()
			c.clearWalletLocked()
			c.s.Report = nil
			if c.s.DAL == "ready" {
				c.s.DAL = "waiting"
				c.s.DALPeers = 0
			}
			c.s.Signer = "unknown"
			checked = ""
			if baking {
				c.stopSigning()
				c.s.ServiceError = "Синхронизация потеряна. Подписание остановлено."
			}
			c.mu.Unlock()
			continue
		}
		c.mu.Unlock()
		if aux {
			c.checkDAL(ctx)
		}
		if address == "" {
			continue
		}
		if checked != address || time.Now().After(nextCheck) {
			checked = address
			c.review(ctx, address, root, exe)
			nextCheck = time.Now().Add(5 * time.Second)
		}
	}
}

// Проверяем именно ключ выбранного Ledger в свежем состоянии этой сети.
// До запуска подписанта эта проверка не требует открытого USB-соединения.
func ledgerActive(s *State, r *account.Report) bool {
	n := chain.Current()
	if !s.Ledger.Selected || s.Ledger.Busy || s.Config.WatchOnly ||
		s.Config.Network != n.Name || s.NetworkName != n.Name || s.NetworkID != n.ID ||
		s.Task != "node" || s.Phase != "ready" || !s.Node.Synced || s.Node.ChainID != n.ID || s.Node.Protocol != account.BindProtocol ||
		r == nil || !r.Ready || r.Forbidden || r.Delegate != "active" || r.Address != s.Config.Address ||
		!account.Valid(r.Address) || r.Consensus == r.Address || r.Companion != "" ||
		r.Pending != "" || r.PendingCount != 0 || r.PendingCycle != 0 ||
		s.LocalKey.State != "ready" || s.LocalKey.Address != r.Consensus {
		return false
	}
	for _, stamp := range []time.Time{r.HeadTime, s.Node.HeadTime} {
		if age := time.Since(stamp); age < -15*time.Second || age > time.Minute {
			return false
		}
	}
	_, _, ok := account.Ed25519Public(s.LocalKey.Address, s.LocalKey.PublicKey)
	return ok
}

func ledgerSignerExpected(s *State, r *account.Report) bool {
	d := s.Ledger
	return s.ManagedSigner == "ready" && d.Stage == "ready" && d.Verified && d.Authorized &&
		d.Address == s.LocalKey.Address && d.PublicKey == s.LocalKey.PublicKey && ledgerActive(s, r)
}

// Ответ от завершённой сессии устройства непригоден даже при повторном
// подключении Ledger с тем же адресом.
func (c *Controller) ledgerReadyLocked(r *account.Report, done <-chan struct{}) bool {
	if done == nil || done != c.managed.done || c.managed.cancel == nil ||
		c.stop == nil || !ledgerSignerExpected(&c.s, r) {
		return false
	}
	select {
	case <-done:
		return false
	default:
		return true
	}
}

func (c *Controller) review(parent context.Context, addr, root, exe string) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	c.mu.Lock()
	var verified *launchAttempt
	if c.s.LaunchStage == "verify" && c.s.ManagedSigner == "ready" {
		verified = c.launch
	}
	c.mu.Unlock()
	rep, err := account.Inspect(ctx, rpcPort, addr)
	signer := "unknown"
	var warning string
	c.mu.Lock()
	ledger, session := c.s.Ledger.Selected, c.managed.done
	allowed := chain.Current().Name != "mainnet" || c.s.ManagedSigner == "ready" && c.s.LocalKey.Address == rep.Consensus
	if ledger {
		allowed = c.ledgerReadyLocked(&rep, session)
		ctx = services.WithLedger(ctx)
	}
	allowed = allowed && !c.ledgerActiveLocked() && !c.s.Config.WatchOnly
	c.mu.Unlock()
	if err == nil && rep.Ready && allowed {
		signer = "unavailable"
		if rep.Consensus == addr || rep.Companion == addr || !account.Valid(rep.Consensus) {
			warning = "Нужен отдельный активный ключ консенсуса."
		} else if e := services.Check(ctx, exe, filepath.Join(root, "baker"), rep.Consensus, rep.Companion, rpcPort); e != nil {
			warning = e.Error()
		} else {
			signer = "ready"
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.s.Config.Address != addr || !c.s.Node.Synced || c.s.Phase != "ready" {
		return
	}
	if ledger != c.s.Ledger.Selected || c.ledgerActiveLocked() || c.s.Config.WatchOnly || ledger && !c.ledgerReadyLocked(&rep, session) {
		signer, warning = "unknown", ""
	}
	prev := c.s.Report
	c.s.Report = nil
	c.s.AccountError = warning
	c.s.Signer = signer
	if err != nil {
		c.s.AccountError = err.Error()
	} else {
		if rep.Evidence != "" && (prev == nil || rep.Evidence != prev.Evidence) {
			c.event(rep.Evidence)
		}
		if rep.Evidence != "" && c.s.Config.FirstEvidence == "" {
			cfg := c.s.Config
			cfg.FirstEvidence = rep.Evidence
			if err := c.save(cfg); err != nil {
				c.event(err.Error())
			}
		}
		if rep.Evidence == "" && prev != nil && prev.Address == rep.Address {
			rep.Evidence = prev.Evidence
			rep.EvidenceLevel = prev.EvidenceLevel
		}
		c.s.Report = &rep
		c.observeMissesLocked(time.Now())
		c.onDelegateLocked(rep)
		c.refreshTotalsLocked(parent)
		c.refreshRewardsLocked()
		c.refreshParticipantsLocked()
		c.refreshPayoutsLocked()
		c.s.Wallet.Pending, c.s.Wallet.PendingCycle = rep.Pending, rep.PendingCycle
	}
	c.advanceLaunchLocked(verified)
	if c.stopSigning != nil && (signer != "ready" || prev == nil || rep.Consensus != prev.Consensus || rep.Companion != prev.Companion) {
		if c.watch.grant != nil {
			if err != nil {
				c.watchInterruptLocked(time.Now(), "rpc")
			} else {
				c.watchBlockedLocked(time.Now(), "changed")
			}
		}
		c.stopSigning()
		c.s.ServiceError = "Ключ или подписант изменился. Подписание остановлено."
	}
}
func (c *Controller) checkDAL(ctx context.Context) {
	c.mu.Lock()
	run := c.auxDone
	c.mu.Unlock()
	if run == nil {
		return
	}
	n, err := account.ProbeDAL(ctx, dalPort)
	c.mu.Lock()
	defer c.mu.Unlock()
	if run != c.auxDone || c.s.DAL == "off" || !c.s.Node.Synced || ctx.Err() != nil {
		return
	}
	c.s.DALPeers = max(0, n)
	defer c.advanceLaunchLocked(nil)
	if err != nil || n <= 0 {
		if c.s.DAL == "ready" {
			if c.watch.wantDAL && !c.watch.stoppingDAL {
				c.watchInterruptLocked(time.Now(), "dal")
			}
			c.s.DALInfo = "Связь с сетью DAL потеряна. Ждём подключения"
			c.event(c.s.DALInfo)
		}
		c.s.DAL = "waiting"
		if c.stopSigning != nil {
			c.stopSigning()
			c.s.ServiceError = "Связь с DAL потеряна. Подписание остановлено."
		}
	} else {
		if c.s.DAL != "ready" {
			c.event(fmt.Sprintf("DAL подключён к сети. Соединений: %d. Порт P2P %d", n, c.s.DALPort))
		}
		c.s.DAL = "ready"
		if c.s.Config.Watchdog && !c.watch.stoppingDAL && c.s.Phase == "ready" {
			c.watch.wantDAL = true
		}
	}
}

func (c *Controller) dalFailed(err error) {
	c.health.dalFailure = true
	c.invalidateProbeLocked()
	c.s.DALFailure = err.Error()
	c.s.ServiceError = c.s.DALFailure
	c.event(c.s.DALFailure)
}

func (c *Controller) services(cmd, value string) error {
	if cmd == "bakeStop" || cmd == "dalStop" {
		if c.stopSigning != nil {
			c.stopSigning()
		}
		if cmd == "dalStop" && c.stopAux != nil {
			c.stopAux()
		}
		return nil
	}
	st := c.s
	rep := st.Report
	if st.Task != "node" || st.Phase != "ready" || !st.Node.Synced || st.Node.ChainID != octez.ChainID || rep == nil || rep.Delegate != "active" || rep.Address != st.Config.Address || time.Since(st.Node.HeadTime) > time.Minute {
		return errors.New("Нужен синхронизированный узел и проверенный активный адрес")
	}
	root := st.Config.Root
	exe := c.exe
	if cmd == "dal" {
		if c.stopAux != nil {
			return busy
		}
		if !freePort(dalPort) {
			err := fmt.Errorf("Локальный порт RPC %d занят. Проверьте, не запущена ли другая копия DAL", dalPort)
			c.dalFailed(err)
			return err
		}
		path, err := account.DetectDAL(exe)
		if err != nil {
			c.dalFailed(err)
			return err
		}
		// Службы завершаются в обратной последовательности.
		ctx, cancel := context.WithCancel(c.ctx)
		c.stopAux = cancel
		c.watch.stoppingDAL = false
		done := make(chan struct{})
		c.auxDone = done
		c.s.DAL = "waiting"
		c.health.dalFailure = false
		c.invalidateProbeLocked()
		c.s.ServiceError, c.s.DALFailure = "", ""
		c.s.DALInfo = "Проверяем профиль DAL"
		c.s.DALPort, c.s.DALPeers = 0, 0
		c.spawn(func() {
			err := account.RunDAL(ctx, path, filepath.Join(root, "dal", rep.Address), rep.Address, rpcPort, dalPort, func(progress account.DALProgress) {
				c.mu.Lock()
				defer c.mu.Unlock()
				if ctx.Err() != nil || c.auxDone != done {
					return
				}
				c.s.DALInfo, c.s.DALPort = progress.Info, progress.Port
				c.event("DAL · " + progress.Info)
			})
			c.mu.Lock()
			if err != nil && ctx.Err() == nil {
				c.dalFailed(err)
			}
			c.cancelLaunchLocked("dal")
			cancel()
			c.s.DAL = "off"
			c.s.DALPort, c.s.DALPeers, c.s.DALInfo = 0, 0, ""
			c.s.DALPeers = 0
			if c.stopSigning != nil {
				c.stopSigning()
			}
			c.mu.Unlock()
			for {
				c.mu.Lock()
				if c.stopSigning == nil {
					break
				}
				c.mu.Unlock()
				time.Sleep(50 * time.Millisecond)
			}
			c.stopAux = nil
			c.watch.stoppingDAL = false
			c.auxDone = nil
			close(done)
			c.mu.Unlock()
		})
		return nil
	}
	if c.ledgerActiveLocked() || st.Ledger.Selected && !c.ledgerReadyLocked(rep, c.managed.done) {
		return notReady
	}
	if chain.Current().Name == "mainnet" && (time.Since(rep.HeadTime) > time.Minute || time.Since(rep.HeadTime) < -15*time.Second || rep.Forbidden || c.managed.cancel == nil || st.ManagedSigner != "ready" || st.LocalKey.Address != rep.Consensus || st.LocalKey.State != "ready" || rep.Pending != "" || rep.PendingCount != 0 || st.Node.Protocol != account.BindProtocol || time.Since(st.Node.HeadTime) < -15*time.Second) {
		return errors.New("Mainnet требует отдельного активного локального подписанта и актуальной проверки сети")
	}
	if c.managed.cancel != nil && (st.ManagedSigner != "ready" || st.LocalKey.Address != rep.Consensus) {
		return errors.New("Дождитесь активации локального ключа в Shadownet и готовности подписанта")
	}
	if c.stopSigning != nil || c.stopAux == nil || st.DAL != "ready" || !rep.Ready || st.Signer != "ready" || rep.Consensus == rep.Address || rep.Companion == rep.Address || !account.Valid(rep.Consensus) {
		return errors.New("Проверьте доступность подписанта, DAL и права адреса")
	}
	if value != "confirmed:on" && value != "confirmed:off" && value != "confirmed:pass" {
		return errors.New("Подтвердите условия подписи и выбор голоса")
	}
	vote := value[len("confirmed:"):]
	ctx, cancel := context.WithCancel(c.ctx)
	if st.Ledger.Selected {
		ctx = services.WithLedger(ctx)
	}
	if c.launch == nil {
		c.watchDisarmLocked("disarmed")
	}
	c.bakerStopRequested = false
	c.stopSigning = cancel
	c.watch.stoppingBaker = false
	c.health.bakerFailure = false
	c.s.Baker = "starting"
	c.s.BakerStartLevel = st.Node.Level
	c.s.ServiceError = ""
	c.spawn(func() {
		err := services.Run(ctx, exe, filepath.Join(root, "baker"), nodeDir(st.Config), rep.Consensus, rep.Companion, vote, rpcPort, dalPort, func(message string) {
			c.mu.Lock()
			defer c.mu.Unlock()
			if ctx.Err() == nil {
				if c.launch != nil && c.launch.ownBaker {
					c.advanceLaunchLocked(nil)
					if c.launch == nil {
						return
					}
					c.finishLaunchLocked("")
				}
				if c.s.Baker != "running" {
					c.s.LaunchNonce = rand.Text()
					c.watchStartedLocked(time.Now())
					c.dashboard.started = time.Now().Unix()
					if cfg := c.s.Config; cfg.Wizard == "new" {
						cfg.Wizard = "dashboard"
						if err := c.save(cfg); err != nil {
							c.event(err.Error())
						}
					}
				}
				c.s.Baker = "running"
				c.unlock.vote = vote
				c.event(message)
			}
		})
		c.mu.Lock()
		defer c.mu.Unlock()
		if err != nil && ctx.Err() == nil {
			c.s.ServiceError = err.Error()
			c.event(err.Error())
		}
		if ctx.Err() == nil {
			c.health.bakerFailure = true
			signal(c.health.request)
		}
		if ctx.Err() == nil && c.s.Config.Watchdog && c.watch.wantBaker {
			if services.Recoverable(err) {
				c.watchInterruptLocked(time.Now(), "baker")
			} else {
				c.watchBlockedLocked(time.Now(), "baker")
			}
		}
		c.cancelLaunchLocked("failed")
		cancel()
		c.bakerExitEventLocked()
		c.stopSigning = nil
		c.watch.stoppingBaker = false
		c.s.Baker = "off"
		c.dashboard.started = 0
		c.unlock.vote = ""
	})
	return nil
}
