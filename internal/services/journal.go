package services

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"baker/internal/octez"
	"baker/internal/platform"
)

// Журнал принадлежит профилю ОС, чтобы смена диска не обходила блокировку.
// Контрольные суммы выявляют случайную потерю состояния между сеансами.
// Защиту от двойной подписи обеспечивает независимый журнал подписанта.
type checkpoint struct {
	Network   string
	Directory string
	Digest    string
	Running   bool
}

func guards() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(cfg) {
		return "", errState
	}
	home := filepath.Join(cfg, "TezosBaker")
	dir := filepath.Join(home, "guards")
	if platform.PrivateDir(home) != nil || platform.PrivateDir(dir) != nil {
		return "", errState
	}
	return dir, nil
}

// Проверка выполняется только при остановленных процессах. Octez может
// менять nonces и уровни подписи во время активной сессии.
func digest(wallet string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(wallet, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return errState
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() {
			return errState
		}
		rel, e := filepath.Rel(wallet, path)
		if e != nil {
			return errState
		}
		f, e := os.Open(path)
		if e != nil {
			return errState
		}
		fmt.Fprintf(h, "%q %d\n", rel, info.Size())
		n, e := io.Copy(h, f)
		f.Close()
		if e != nil || n != info.Size() {
			return errState
		}
		return nil
	})
	if err != nil {
		return "", errState
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func validateJournal(root, wallet string) error {
	marker := filepath.Join(root, filepath.Base(wallet)+".json")
	info, e := os.Lstat(marker)
	if os.IsNotExist(e) {
		if _, e = os.Lstat(wallet); os.IsNotExist(e) {
			return nil
		}
		return errState
	}
	if e != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
		return errState
	}
	buf, e := os.ReadFile(marker)
	var saved checkpoint
	if e != nil || json.Unmarshal(buf, &saved) != nil || saved.Network != octez.ChainID || saved.Running || saved.Directory != wallet {
		return errState
	}
	if sum, e := digest(wallet); e != nil || sum != saved.Digest {
		return errState
	}
	return nil
}

func saveJournal(root, wallet string, running bool) error {
	rec := checkpoint{Network: octez.ChainID, Directory: wallet, Running: running}
	if !running {
		sum, e := digest(wallet)
		if e != nil {
			return e
		}
		rec.Digest = sum
	}
	if platform.Store(root, filepath.Base(wallet)+".json", rec) != nil {
		return errState
	}
	return nil
}
