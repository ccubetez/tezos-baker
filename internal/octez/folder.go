package octez

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var snapshotFolder = regexp.MustCompile(`^node-snapshot-[0-9]+$`)

// ValidNodeFolder принимает только имена внутри профиля. Пустое имя — старый профиль.
func ValidNodeFolder(name string) bool {
	return name == "" || name == "node" || snapshotFolder.MatchString(name)
}

// CheckImported проверяет результат импорта перед переключением рабочего каталога.
// Действительность снимка проверяет сам Octez при импорте с ожидаемым хешем блока.
func CheckImported(dir string) error {
	if err := safeConfig(dir); err != nil {
		return err
	}
	for _, name := range []string{"store", "context"} {
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !fi.IsDir() {
			return errors.New("Octez не создал хранилище блоков и контекста. Прежняя папка узла сохранена")
		}
	}
	return nil
}
