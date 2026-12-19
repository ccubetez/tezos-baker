package install

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"

	"baker/internal/platform"
)

var (
	ErrUnsafeBin   = errors.New("проверьте содержимое папок bin и bin.previous в профиле приложения")
	ErrUpgradeDisk = errors.New("недостаточно свободного места для обновления Octez")
)

const backupMarker = ".tezos-baker-backup"

type binState struct {
	node             bool
	services, params int
	stamp            string
}

func owned(info os.FileInfo) bool {
	return info.Sys().(*syscall.Stat_t).Uid == uint32(os.Geteuid()) &&
		info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky|0022) == 0
}

// Для старых версий нет квитанции установки. Разрешены только файлы, которые
// создаёт установщик. Заодно замечаем замену папки или файлов во время загрузки.
func scanBin(dir string, backup bool) (binState, error) {
	var state binState
	hash := sha256.New()
	var marker bool
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil || !owned(info) {
			return ErrUnsafeBin
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		stat := info.Sys().(*syscall.Stat_t)
		switch name {
		case ".", "share", "share/zcash-params":
			if !info.IsDir() {
				return ErrUnsafeBin
			}
		default:
			if !info.Mode().IsRegular() || stat.Nlink != 1 {
				return ErrUnsafeBin
			}
			switch {
			case name == node[0]:
				state.node = true
			case slices.Contains(services, name):
				state.services++
			case name == "share/zcash-params/sapling-spend.params", name == "share/zcash-params/sapling-output.params":
				state.params++
			case backup && name == backupMarker && info.Size() == 64:
				marker = true
				return nil
			default:
				return ErrUnsafeBin
			}
			fmt.Fprintf(hash, "%d %d ", info.Size(), info.ModTime().UnixNano())
		}
		fmt.Fprintf(hash, "%s %d %d %d\n", name, stat.Dev, stat.Ino, info.Mode())
		return nil
	})
	if err != nil || !state.node && state.services == 0 {
		return binState{}, ErrUnsafeBin
	}
	state.stamp = fmt.Sprintf("%x", hash.Sum(nil))
	if backup {
		if !marker {
			return binState{}, ErrUnsafeBin
		}
		data, err := os.ReadFile(filepath.Join(dir, backupMarker))
		if err != nil || string(data) != state.stamp {
			return binState{}, ErrUnsafeBin
		}
	}
	return state, nil
}

func currentBin(home string) (binState, error) {
	info, err := os.Lstat(home)
	if !filepath.IsAbs(home) || filepath.Clean(home) != home || err != nil || !info.IsDir() || !owned(info) || info.Mode().Perm()&0077 != 0 {
		return binState{}, ErrUnsafeBin
	}
	return scanBin(filepath.Join(home, "bin"), false)
}

// ManagedBin не запускает файлы и не ищет их в PATH. Даже один оставшийся
// компонент служб означает, что при обновлении нужен весь комплект.
func ManagedBin(home string) (withServices bool, err error) {
	current, err := currentBin(home)
	if err == nil {
		_, err = previousBin(filepath.Join(home, "bin.previous"))
	}
	return current.services > 0, err
}

func previousBin(path string) (binState, error) {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return binState{}, nil
	}
	return scanBin(path, true)
}

// Upgrade меняет только bin выбранного профиля. Вызывается после остановки служб.
func Upgrade(ctx context.Context, home string, withServices bool, progress func(done, total int64)) error {
	return upgrade(ctx, home, withServices, func(stage string, full bool) error {
		return prepareBin(ctx, stage, full, progress)
	}, func(dir string, full bool) error {
		names := node
		if full {
			names = slices.Concat(node, services)
		}
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !verifyExecutable(filepath.Join(dir, name), programPin(runtime.GOOS, runtime.GOARCH, name)) {
				return fmt.Errorf("не совпала контрольная сумма %s", name)
			}
		}
		return ctx.Err()
	})
}

func programPin(system, arch, name string) pin {
	target := system + "/" + arch
	if name == "octez-signer" {
		return signerPin(target)
	}
	if system == "darwin" {
		return macPrograms[target][name]
	}
	return binaries[target][name]
}

func prepareBin(ctx context.Context, stage string, full bool, progress func(done, total int64)) error {
	p, err := PlanNode(ctx)
	if err != nil {
		return err
	}
	var extra Plan
	if full {
		if extra, err = PlanServices(ctx); err != nil {
			return err
		}
	}
	total := p.Size + extra.Size
	// В Linux после проверки создаются жёсткие ссылки. На Mac нужно место
	// одновременно для архивов и распакованных программ.
	space := total
	if runtime.GOOS == "darwin" {
		space += programPin(runtime.GOOS, runtime.GOARCH, node[0]).size
		if full {
			for _, name := range services {
				space += programPin(runtime.GOOS, runtime.GOARCH, name).size
			}
		}
	}
	if platform.Free(stage) < space+(2<<30) {
		return ErrUpgradeDisk
	}
	report := func(n int64) {
		if progress != nil {
			progress(n, total)
		}
	}
	report(0)
	if err = InstallNode(ctx, p, stage, report); err != nil {
		return err
	}
	if full {
		if err = InstallServices(ctx, extra, stage, func(n int64) { report(p.Size + n) }); err != nil {
			return err
		}
	}
	if platform.Free(stage) < 2<<30 {
		return ErrUpgradeDisk
	}
	return ctx.Err()
}

func upgrade(ctx context.Context, home string, full bool, prepare, check func(string, bool) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bin, backup := filepath.Join(home, "bin"), filepath.Join(home, "bin.previous")
	old, err := currentBin(home)
	if err != nil {
		return err
	}
	prev, err := previousBin(backup)
	if err != nil {
		return err
	}
	full = full || old.services > 0
	stage, err := os.MkdirTemp(home, ".octez-update-")
	if err != nil {
		return err
	}
	// После перестановки здесь может оказаться резервная копия. Не удаляем
	// её при ошибке отката или если прежние файлы были изменены.
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(stage)
		}
	}()
	if err = prepare(stage, full); err != nil {
		return err
	}
	next, err := scanBin(stage, false)
	if err != nil || !next.node || next.params != 2 || full && next.services != len(services) || !full && next.services != 0 {
		return ErrUnsafeBin
	}
	if err = check(stage, full); err != nil {
		return err
	}
	if now, err := currentBin(home); err != nil || now != old {
		return ErrUnsafeBin
	}
	if now, err := previousBin(backup); err != nil || now != prev {
		return ErrUnsafeBin
	}
	if err = ctx.Err(); err != nil {
		return err
	}

	// Подготавливаем второй слот. При аварийном завершении процесса bin
	// всегда содержит старый или новый комплект целиком.
	rotate := moveBin
	if prev.stamp != "" {
		rotate = exchangeBins
	}
	if err = rotate(stage, backup); err != nil {
		return err
	}
	cleanup = false
	restore := func(reason error) error {
		if err := rotate(backup, stage); err != nil {
			return errors.Join(reason, err)
		}
		staged, err := scanBin(stage, false)
		cleanup = err == nil && staged == next
		return reason
	}
	if err = exchangeBins(bin, backup); err != nil {
		return restore(err)
	}
	rollback := func(reason error) error {
		if err := exchangeBins(bin, backup); err != nil {
			return errors.Join(reason, err)
		}
		return restore(reason)
	}
	if active, err := currentBin(home); err != nil || active != next {
		return rollback(ErrUnsafeBin)
	}
	if saved, err := scanBin(backup, false); err != nil || saved != old {
		return rollback(ErrUnsafeBin)
	}
	if err = check(bin, full); err != nil {
		return rollback(err)
	}
	if err = ctx.Err(); err != nil {
		return rollback(err)
	}
	// Метка нужна только для ротации нашей неизменённой копии. Подлинность
	// загруженных файлов отдельно проверяют InstallNode и InstallServices.
	marker := filepath.Join(backup, backupMarker)
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return rollback(err)
	}
	_, err = f.WriteString(old.stamp)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(marker)
		return rollback(err)
	}
	if prev.stamp != "" {
		displaced, err := scanBin(stage, true)
		cleanup = err == nil && displaced == prev
	}
	return nil
}
