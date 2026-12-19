package control

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/platform"
	"baker/internal/power"
	"baker/internal/updates"
)

// Согласие на проверку релизов не даёт разрешения менять приложение.
type updatePreferences struct {
	Daily, Download, Previews, Automatic bool
}

type UpdateState struct {
	updatePreferences
	Current, Latest, Target, Installed, Octez string
	Task, Error, Block, Nonce                 string
	Preview, Ready, Restart, Manual, Updated  bool
	Size, Checked, Done, Total                int64
}

type updateSession struct {
	view      UpdateState
	cancel    context.CancelFunc
	next      time.Time
	attempted bool
	release   updates.Release
	path      string
	check     func(context.Context, string, bool) (updates.Release, error)
	download  func(context.Context, updates.Release, string, func(int64)) (string, error)
	apply     func(context.Context, string, updates.Release) error
	upgrade   func(context.Context, string, bool, func(int64, int64)) error
}

const settingsFile = "updates.json"

var errServiceVersion = errors.New("Узел и службы должны быть одной версии. Откройте раздел «Обновления»")

func (c *Controller) incompatibleServicesLocked() bool {
	return c.exe == filepath.Join(c.home, "bin", "octez-node") && !c.installedServices() && octezStatus(c.s.Version, install.OctezVersion) != "current"
}

// Вызывается до Start, версия берётся из того же package.json, что и в интерфейсе.
func (c *Controller) InitUpdates(version string) {
	v := UpdateState{Current: version, Target: install.OctezVersion, Nonce: rand.Text()}
	p := filepath.Join(c.home, settingsFile)
	if st, err := os.Lstat(p); err == nil {
		var cfg updatePreferences
		if st.Mode().IsRegular() && st.Size() <= 1024 && st.Mode().Perm()&0077 == 0 {
			data, e := os.ReadFile(p)
			if e == nil && json.Unmarshal(data, &cfg) == nil && (!cfg.Download || cfg.Daily) {
				v.updatePreferences = cfg
			} else {
				v.Error = "config"
			}
		} else {
			v.Error = "config"
		}
	} else if !os.IsNotExist(err) {
		v.Error = "config"
	}
	c.updates = updateSession{view: v, check: updates.Check, download: updates.Download, apply: updates.Apply, upgrade: install.Upgrade}
}

// Не предлагаем замену для произвольных копий из PATH, неизвестных и новых версий.
func octezStatus(installed, target string) string {
	parse := func(s string) (v [3]int, ok bool) {
		p := strings.Split(s, ".")
		if len(p) < 2 || len(p) > len(v) {
			return v, false
		}
		for i, t := range p {
			n, err := strconv.Atoi(t)
			if err != nil || n < 0 || strconv.Itoa(n) != t {
				return v, false
			}
			v[i] = n
		}
		return v, true
	}
	a, ok := parse(installed)
	b, valid := parse(target)
	if !ok || !valid {
		return "invalid"
	}
	switch slices.Compare(a[:], b[:]) {
	case 0:
		return "current"
	case 1:
		return "newer"
	}
	return "available"
}

func (c *Controller) octezUpdateLocked() string {
	if c.exe == "" {
		if _, err := os.Lstat(filepath.Join(c.home, "bin", "octez-node")); !os.IsNotExist(err) {
			return "invalid"
		}
		return "missing"
	}
	if c.exe != filepath.Join(c.home, "bin", "octez-node") {
		return "external"
	}
	if _, err := install.ManagedBin(c.home); err != nil {
		return "blocked"
	}
	return octezStatus(c.s.Version, install.OctezVersion)
}

func (c *Controller) updatingLocked() bool {
	v := &c.updates.view
	return v.Restart || v.Task == "apply" || v.Task == "octez"
}

func (c *Controller) updateBlockLocked() string {
	s := &c.s
	if c.updates.view.Restart {
		return "restart"
	}
	if c.switching || c.ctx.Err() != nil || s.Config.Network != chain.Current().Name || s.NetworkName != s.Config.Network || s.NetworkID != chain.Current().ID {
		return "busy"
	}
	if s.Wallet.Busy || s.Wallet.Pending != "" || c.wallet.id != "" {
		return "wallet"
	}
	if c.stopSigning != nil || c.stopAux != nil || c.managed.cancel != nil || c.launch != nil || s.Baker != "off" || s.DAL != "off" || s.Task == "node" || s.ManagedSigner == "ready" || s.ManagedSigner == "starting" {
		return "running"
	}
	if c.stop != nil || c.setup != nil || s.Phase != "idle" || s.Task != "" || s.Offer != nil || s.LocalKey.State == "creating" || c.unlock.busy || c.alerts.busy || power.Critical(s.Battery) {
		return "busy"
	}
	if s.Config.Address != "" {
		if !c.walletSettledLocked() {
			return "wallet"
		}
		p := c.paymentCacheLocked()
		if p.cancel != nil || p.problem == "ledger" || p.book != nil && p.book.Pending() != nil {
			return "wallet"
		}
	}
	if s.Config.WatchOnly {
		return "watch"
	}
	return ""
}

func (c *Controller) updateViewLocked() UpdateState {
	v := c.updates.view
	if v.Current == "" {
		return v
	}
	v.Installed = c.s.Version
	v.Octez = c.octezUpdateLocked()
	v.Block = c.updateBlockLocked()
	return v
}

func (c *Controller) updateCommandLocked(cmd, value string) error {
	u := &c.updates
	v := &u.view
	if v.Current == "" || v.Restart {
		return notReady
	}
	if cmd == "updateCancel" && value == "" && u.cancel != nil && v.Task != "apply" {
		u.cancel()
		return nil
	}
	if v.Task != "" {
		return busy
	}
	switch cmd {
	case "updateDaily", "updateDownload", "updatePreviews", "updateAutomatic":
		if value != "on" && value != "off" {
			return notReady
		}
		on := value == "on"
		p := v.updatePreferences
		switch cmd {
		case "updateDaily":
			p.Daily = on
			p.Download = p.Download && on
		case "updateDownload":
			if on && !p.Daily {
				return notReady
			}
			p.Download = on
		case "updatePreviews":
			p.Previews = on
		case "updateAutomatic":
			if on && c.s.Config.WatchOnly {
				return notReady
			}
			p.Automatic = on
		}
		if err := platform.Store(c.home, settingsFile, p); err != nil {
			v.Error = "config"
			return err
		}
		if p.Previews != v.Previews {
			u.setRelease(updates.Release{})
			v.Checked = 0
		}
		if p.Automatic != v.Automatic {
			u.attempted = false
		}
		if p.Previews != v.Previews || p.Daily != v.Daily || p.Download != v.Download {
			u.next = time.Time{}
		}
		v.updatePreferences = p
		v.Error = ""
		v.Nonce = rand.Text()
		c.scheduleUpdateLocked(time.Now())
		return nil
	case "updateCheck":
		if value != "" {
			return notReady
		}
		c.beginUpdateLocked("check")
	case "updateFetch", "updateApply", "updateOctez", "updateReveal":
		if cmd == "updateReveal" {
			if value != "" || !v.Ready {
				return notReady
			}
			path, r := u.path, u.release
			c.spawn(func() {
				err := updates.Verify(path, r)
				if err == nil {
					err = updates.Reveal(path)
				}
				c.mu.Lock()
				defer c.mu.Unlock()
				if err != nil && u.path == path && v.Task == "" && !v.Restart {
					if errors.Is(err, updates.ErrIntegrity) {
						u.setRelease(updates.Release{})
						v.Nonce = rand.Text()
						v.Checked = 0
					}
					v.Error = updateIssue(err, "apply")
				}
			})
			return nil
		}
		if value == "" || value != v.Nonce {
			return notReady
		}
		if cmd == "updateFetch" {
			if u.release.Version == "" || v.Ready {
				return notReady
			}
			c.beginUpdateLocked("download")
			return nil
		}
		block := c.updateBlockLocked()
		if block != "" && !(cmd == "updateApply" && block == "watch") {
			return busy
		}
		if cmd == "updateOctez" {
			if c.octezUpdateLocked() != "available" {
				return notReady
			}
			c.beginUpdateLocked("octez")
		} else {
			if !v.Ready || u.path == "" || u.release.Version == "" {
				return notReady
			}
			c.beginUpdateLocked("apply")
		}
	default:
		return notReady
	}
	return nil
}

func (u *updateSession) setRelease(r updates.Release) {
	v := &u.view
	if u.release != r || r.Version == "" {
		u.path = ""
		v.Ready = false
		v.Manual = false
	}
	u.release = r
	v.Latest, v.Preview, v.Size = r.Version, r.Preview, r.Size
}

func (c *Controller) monitorUpdates() {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case now := <-t.C:
			c.mu.Lock()
			c.scheduleUpdateLocked(now)
			c.mu.Unlock()
		}
	}
}

// Не останавливаем службы ради обновления и не пытаемся ставить одну сборку
// в цикле после отказа, отмены или ошибки диска.
func (c *Controller) scheduleUpdateLocked(now time.Time) {
	u := &c.updates
	v := &u.view
	if v.Current == "" || v.Restart || v.Task != "" || c.switching || c.ctx.Err() != nil {
		return
	}
	if v.Automatic && !u.attempted && c.s.Config.Wizard == "dashboard" && c.updateBlockLocked() == "" && c.octezUpdateLocked() == "available" {
		c.beginUpdateLocked("octez")
		return
	}
	if v.Daily && !now.Before(u.next) {
		c.beginUpdateLocked("check")
	}
}

func updateIssue(err error, task string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, updates.ErrNetwork), errors.Is(err, context.DeadlineExceeded):
		return "network"
	case errors.Is(err, updates.ErrDisk), errors.Is(err, install.ErrUpgradeDisk):
		return "disk"
	case errors.Is(err, updates.ErrIntegrity):
		return "integrity"
	case errors.Is(err, updates.ErrManual):
		return "manual"
	case task == "octez":
		return "octez"
	default:
		return "install"
	}
}

// В интерфейс не передаются пути, токены или URL. Номер версии, архитектуру
// и контрольные суммы определяет серверная часть приложения.
func (c *Controller) beginUpdateLocked(task string) {
	u := &c.updates
	v := &u.view
	ctx, cancel := context.WithCancel(c.ctx)
	u.cancel = cancel
	v.Task, v.Error, v.Nonce = task, "", rand.Text()
	v.Done, v.Total = 0, 0
	if task == "download" {
		v.Total = v.Size
	}
	if task == "check" {
		u.next = time.Now().Add(24 * time.Hour)
	}
	if task == "octez" {
		u.attempted = true
		v.Updated = false
	}
	if task == "apply" || task == "octez" {
		c.watchDisarmLocked("")
		c.s.LaunchNonce = rand.Text()
	}
	r, path, current, preview, auto := u.release, u.path, v.Current, v.Previews, v.Download
	c.spawn(func() {
		defer cancel()
		var err error
		progress := func(n, total int64) {
			c.mu.Lock()
			v.Done, v.Total = n, total
			c.mu.Unlock()
		}
		if task == "check" {
			r, err = u.check(ctx, current, preview)
			c.mu.Lock()
			if err == nil && ctx.Err() == nil {
				u.setRelease(r)
				v.Checked = time.Now().Unix()
				v.Manual = false
				if auto && r.Version != "" && !v.Ready {
					task = "download"
					v.Task, v.Total = task, r.Size
				}
			} else if err == nil {
				err = ctx.Err()
			}
			c.mu.Unlock()
		}
		switch task {
		case "download":
			if platform.Free(c.home) < r.Size+reserve {
				err = updates.ErrDisk
				break
			}
			dir, e := updateFolder(c.home, r)
			if e != nil {
				err = e
				break
			}
			path, err = u.download(ctx, r, dir, func(done int64) { progress(done, r.Size) })
		case "apply":
			// Отозванную, заменённую или устаревшую публикацию не устанавливаем.
			var live updates.Release
			live, err = u.check(ctx, current, preview)
			if err == nil && live != r {
				err = errReleaseChanged
			}
			if err == nil {
				err = u.apply(ctx, path, r)
			}
		case "octez":
			var full bool
			full, err = install.ManagedBin(c.home)
			if err == nil {
				err = u.upgrade(ctx, c.home, full, progress)
			}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		v.Nonce = rand.Text()
		v.Task = ""
		u.cancel = nil
		v.Error = updateIssue(err, task)
		if err != nil {
			if errors.Is(err, errReleaseChanged) || task == "check" || task == "apply" && errors.Is(err, updates.ErrIntegrity) {
				u.setRelease(updates.Release{})
				v.Checked = 0
				if errors.Is(err, errReleaseChanged) {
					v.Error = "stale"
				}
			}
			if task == "apply" {
				v.Manual = errors.Is(err, updates.ErrManual)
			}
			return
		}
		switch task {
		case "download":
			u.path = path
			v.Ready = true
		case "apply":
			v.Restart = true
			v.Manual = false
		case "octez":
			c.detect()
			v.Updated = c.octezUpdateLocked() == "current"
			if !v.Updated {
				v.Error = "octez"
			}
		}
	})
}

// Порча ранее загруженного архива не блокирует повторную загрузку.
// Не перезаписываем неизвестный файл, готовим новый в отдельной папке.
func updateFolder(home string, r updates.Release) (string, error) {
	dir := filepath.Join(home, "updates")
	if err := platform.PrivateDir(dir); err != nil {
		return "", updates.ErrDisk
	}
	path := filepath.Join(dir, r.Name)
	if _, err := os.Lstat(path); os.IsNotExist(err) || updates.Verify(path, r) == nil {
		return dir, nil
	}
	replacement, err := os.MkdirTemp(dir, "package-")
	if err != nil {
		return "", updates.ErrDisk
	}
	return replacement, nil
}

var errReleaseChanged = errors.New("release changed")
