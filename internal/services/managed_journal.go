package services

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"baker/internal/octez"
	"baker/internal/platform"
)

var errManagedJournal = errors.New("Не удалось подтвердить целостность журнала подписанта. Не удаляйте файлы. Проверьте предыдущий сеанс и сохранность профиля.")

// Octez самостоятельно обновляет журнал -W. Контроллер никогда не сбрасывает
// его, а между сеансами проверяет файлы уровней. Кеш публичного ключа и
// ежедневные логи меняются при обычной работе и в контрольную сумму не входят.
func managedDigest(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return errManagedJournal
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return errManagedJournal
		}
		if filepath.Dir(path) != dir || !strings.Contains(d.Name(), "_high_watermark") {
			return nil
		}
		s, e := d.Info()
		if e != nil || s.Size() > 1<<20 || s.Size() == 0 {
			return errManagedJournal
		}
		data, e := os.ReadFile(path)
		if e != nil || int64(len(data)) != s.Size() || !json.Valid(data) {
			return errManagedJournal
		}
		fmt.Fprintf(h, "%q %d\n", d.Name(), len(data))
		h.Write(data)
		return nil
	})
	if err != nil {
		return "", errManagedJournal
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func beginManagedJournal(root, dir, addr string) error {
	sum, err := managedDigest(dir)
	if err != nil {
		return err
	}
	name := "signer-" + addr + ".json"
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		// На первом запуске принимаем только профиль без истории подписи.
		if sum != fmt.Sprintf("%x", sha256.Sum256(nil)) {
			return errManagedJournal
		}
	} else {
		if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
			return errManagedJournal
		}
		b, e := os.ReadFile(path)
		var rec checkpoint
		if e != nil || json.Unmarshal(b, &rec) != nil || rec.Running || rec.Directory != dir ||
			rec.Network != octez.ChainID || rec.Digest != sum {
			return errManagedJournal
		}
	}
	if platform.Store(root, name, checkpoint{Directory: dir, Network: octez.ChainID, Running: true}) != nil {
		return errManagedJournal
	}
	return nil
}

func finishManagedJournal(root, dir, addr string) error {
	sum, err := managedDigest(dir)
	if err != nil {
		return err
	}
	if platform.Store(root, "signer-"+addr+".json", checkpoint{Directory: dir, Network: octez.ChainID, Digest: sum}) != nil {
		return errManagedJournal
	}
	return nil
}
