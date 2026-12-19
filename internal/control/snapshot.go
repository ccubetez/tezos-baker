package control

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/octez"
)

func nodeDir(cfg Config) string {
	name := cfg.NodeFolder
	if name == "" {
		name = "node"
	}
	if !octez.ValidNodeFolder(name) {
		return ""
	}
	return filepath.Join(cfg.Root, name)
}

var errSnapshotPath = errors.New("Папка профиля изменилась или недоступна. Прежний узел не изменён")

// Удерживаем дескриптор профиля. При подмене папки нельзя удалять её по одному имени.
type snapshotStage struct {
	parent *os.Root
	path   string
	info   os.FileInfo
}

func privateFolder(fi os.FileInfo) bool {
	return fi != nil && fi.IsDir() && fi.Mode().Perm()&0077 == 0 && fi.Sys().(*syscall.Stat_t).Uid == uint32(os.Getuid())
}
func stageFolder(parent *os.Root, prefix string) (snapshotStage, error) {
	path, err := os.MkdirTemp(parent.Name(), prefix)
	if err != nil {
		return snapshotStage{}, err
	}
	fi, err := parent.Lstat(filepath.Base(path))
	if err != nil || !privateFolder(fi) {
		return snapshotStage{}, errSnapshotPath
	}
	stage := snapshotStage{parent, path, fi}
	if !stage.current() {
		return snapshotStage{}, errSnapshotPath
	}
	return stage, nil
}
func (s snapshotStage) current() bool {
	fi, err := os.Lstat(s.path)
	return err == nil && privateFolder(fi) && os.SameFile(fi, s.info)
}
func (s snapshotStage) remove() {
	name := filepath.Base(s.path)
	if fi, err := s.parent.Lstat(name); err == nil && os.SameFile(fi, s.info) {
		_ = s.parent.RemoveAll(name)
	}
}

// Создаём узел сразу под постоянным именем. В config.json Octez записан абсолютный путь.
func (c *Controller) importSnapshot(ctx context.Context, exe, root string, plan install.Plan, progress func(int64)) error {
	if ctx.Err() != nil {
		return nil
	}
	c.mu.Lock()
	before := c.s.Config
	c.mu.Unlock()
	if before.Root != root || !filepath.IsAbs(root) || filepath.Clean(root) != root || filepath.Base(root) != chain.Current().Name {
		return errSnapshotPath
	}
	info, err := os.Lstat(root)
	if err != nil || !privateFolder(info) {
		return errSnapshotPath
	}
	parent, err := os.OpenRoot(root)
	if err != nil {
		return errSnapshotPath
	}
	defer parent.Close()
	if fi, e := parent.Stat("."); e != nil || !os.SameFile(fi, info) {
		return errSnapshotPath
	}
	download, err := stageFolder(parent, ".download-")
	if err != nil {
		return err
	}
	defer download.remove()
	file := filepath.Join(download.path, "rolling.snapshot")
	err = c.fetchSnapshot(ctx, plan, file, progress)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return err
	}
	if !download.current() {
		return errSnapshotPath
	}

	next, err := stageFolder(parent, "node-snapshot-")
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			next.remove()
		}
	}()
	name := filepath.Base(next.path)
	if !octez.ValidNodeFolder(name) || next.path == nodeDir(before) {
		return errSnapshotPath
	}
	c.mu.Lock()
	if ctx.Err() != nil {
		c.mu.Unlock()
		return nil
	}
	c.s.Phase = "import"
	c.mu.Unlock()

	err = octez.Import(ctx, exe, next.path, file, plan.Hash, c.log)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return err
	}
	if !next.current() {
		return errSnapshotPath
	}
	if err := octez.CheckImported(next.path); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	cfg := c.s.Config
	if cfg.Root != before.Root || cfg.NodeFolder != before.NodeFolder || !next.current() {
		return errSnapshotPath
	}
	if fi, e := os.Lstat(root); e != nil || !privateFolder(fi) || !os.SameFile(fi, info) {
		return errSnapshotPath
	}
	if ctx.Err() != nil {
		return nil
	}
	// Автонастройка не меняет выбор, если за время загрузки уже появился узел.
	if c.setup != nil && !c.fresh() {
		return errSnapshotPath
	}
	cfg.NodeFolder = name
	if err := c.save(cfg); err != nil {
		return err
	}
	committed = true
	c.s.Metrics.NodeBytes = -1
	signal(c.refreshStorage)
	c.event("Снимок проверен и импортирован в новую папку узла")
	return nil
}
