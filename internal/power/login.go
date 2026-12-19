package power

import (
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

const loginMarker = "Tezos Baker Desktop managed login entry"

func loginTarget() (string, error) {
	var target string
	switch runtime.GOOS {
	case "linux":
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		target = filepath.Join(base, "autostart", "tezos-baker-desktop.desktop")
	case "darwin":
		base, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		target = filepath.Join(base, "Library", "LaunchAgents", "org.tezosbaker.desktop.plist")
	default:
		return "", errors.New("автозапуск недоступен")
	}
	if !filepath.IsAbs(target) {
		return "", errors.New("не удалось определить папку автозапуска")
	}

	return target, nil
}

func LoginEnabled() bool {
	target, err := loginTarget()
	if err != nil {
		return false
	}
	st, err := os.Lstat(target)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 32768 {
		return false
	}
	data, err := os.ReadFile(target)
	return err == nil && bytes.Contains(data, []byte(loginMarker))
}

// SetLogin обновляет только нашу запись при следующем входе пользователя.
func SetLogin(enabled bool, exe string) error {
	target, err := loginTarget()
	if err != nil {
		return err
	}
	info, err := os.Lstat(target)
	switch {
	case err == nil:
		if !info.Mode().IsRegular() || info.Size() > 32768 {
			return errors.New("неизвестный файл автозапуска")
		}
		data, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte(loginMarker)) {
			return errors.New("файл автозапуска создан другим приложением")
		}
		if !enabled {
			return os.Remove(target)
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	case !enabled:
		return nil
	}

	data, err := loginEntry(runtime.GOOS, exe)
	if err != nil {
		return err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".login-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), target)
}

func loginEntry(platform, exe string) (string, error) {
	if !filepath.IsAbs(exe) || !utf8.ValidString(exe) || strings.IndexFunc(exe, unicode.IsControl) != -1 {
		return "", errors.New("недопустимый путь к приложению")
	}
	if platform == "darwin" {
		var path bytes.Buffer
		if err := xml.EscapeText(&path, []byte(exe)); err != nil {
			return "", err
		}
		return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- ` + loginMarker + ` -->
<plist version="1.0"><dict>
<key>Label</key><string>org.tezosbaker.desktop</string>
<key>ProgramArguments</key><array><string>` + path.String() + `</string><string>--background</string><string>--login</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`, nil
	}
	if strings.Contains(exe, "=") {
		return "", errors.New("путь содержит знак равенства, недопустимый в записи автозапуска")
	}

	// В XDG сначала разбирается строка, затем аргументы команды.
	quoted := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "`", "\\`", "$", "\\$", "%", "%%").Replace(exe)
	quoted = strings.ReplaceAll(quoted, "\\", "\\\\")
	return `[Desktop Entry]
# ` + loginMarker + `
Type=Application
Name=Tezos Baker
Terminal=false
Exec="` + quoted + `" --background --login
`, nil
}
