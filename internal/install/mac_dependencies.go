package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Requirements описывает зависимости сборок Tzinit на этой машине.
type Requirements struct {
	Brew    bool
	Missing []string
}

type formula struct {
	name      string
	libraries []string
}

var dependencies = []formula{
	{"gmp", []string{"libgmp.10.dylib", "libgmpxx.4.dylib"}},
	{"libev", []string{"libev.4.dylib"}},
	{"openssl@3", []string{"libssl.3.dylib", "libcrypto.3.dylib"}},
	{"zstd", []string{"libzstd.1.dylib"}},
	{"hidapi", []string{"libhidapi.0.dylib"}},
}

func brewPrefix(system, arch string) string {
	switch system + "/" + arch {
	case "darwin/arm64":
		return "/opt/homebrew"
	case "darwin/amd64":
		return "/usr/local"
	default:
		return ""
	}
}

// Не ищем brew через PATH. На Intel bin/brew обычно является символьной ссылкой.
func brewExecutable(prefix string) string {
	if !filepath.IsAbs(prefix) {
		return ""
	}
	direct := filepath.Join(prefix, "bin", "brew")
	real, err := filepath.EvalSymlinks(direct)
	if err != nil || (real != direct && real != filepath.Join(prefix, "Homebrew", "bin", "brew")) {
		return ""
	}
	st, err := os.Stat(real)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 || st.Mode().Perm()&0022 != 0 {
		return ""
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !ok || (stat.Uid != 0 && int(stat.Uid) != os.Geteuid()) {
		return ""
	}
	return real
}

func missingLibraries(prefix string, services bool) []string {
	missing := []string{}
	for _, dep := range dependencies {
		if dep.name == "hidapi" && !services {
			continue
		}
		for _, lib := range dep.libraries {
			fi, err := os.Stat(filepath.Join(prefix, "opt", dep.name, "lib", lib))
			if err != nil || !fi.Mode().IsRegular() {
				missing = append(missing, dep.name)
				break
			}
		}
	}
	return missing
}

func MacRequirements(services bool) Requirements {
	prefix := brewPrefix(runtime.GOOS, runtime.GOARCH)
	if prefix == "" {
		return Requirements{}
	}
	return Requirements{Brew: brewExecutable(prefix) != "", Missing: missingLibraries(prefix, services)}
}

func missingError(missing []string) error {
	return fmt.Errorf("Для Octez нужны библиотеки Homebrew %s. Установите их и повторите проверку", strings.Join(missing, ", "))
}

// InstallMissing получает только список, ранее подтверждённый владельцем.
func InstallMissing(ctx context.Context, services bool, approved []string) error {
	prefix := brewPrefix(runtime.GOOS, runtime.GOARCH)
	if prefix == "" {
		return errors.New("Установка библиотек Homebrew доступна только на Mac")
	}
	return installMissing(ctx, prefix, services, approved)
}

func installMissing(ctx context.Context, prefix string, services bool, approved []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := brewExecutable(prefix)
	if path == "" {
		return errors.New("Не удалось проверить Homebrew в стандартной папке. Проверьте установку Homebrew")
	}
	missing := missingLibraries(prefix, services)
	if len(missing) == 0 || !slices.Equal(missing, approved) {
		return errors.New("Список библиотек изменился. Повторите проверку и подтвердите новый список")
	}
	// Одноразовый профиль не содержит пользовательских настроек, токенов и ключей.
	home, err := os.MkdirTemp("", "tezos-brew-")
	if err != nil {
		return errors.New("Не удалось создать временную папку для установки")
	}
	defer os.RemoveAll(home)
	// Аргументы берём из перечня приложения, не из запроса интерфейса.
	cmd := exec.CommandContext(ctx, path, append([]string{"install", "--formula"}, missing...)...)
	cmd.Env = []string{
		"HOME=" + home, "XDG_CONFIG_HOME=" + home, "LANG=en_US.UTF-8", "PATH=/usr/bin:/bin:/usr/sbin:/sbin:" + filepath.Join(prefix, "bin"),
		"HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_INSTALL_CLEANUP=1", "HOMEBREW_NO_AUTOREMOVE=1",
		"HOMEBREW_NO_INSTALLED_DEPENDENTS_CHECK=1", "HOMEBREW_NO_INSTALL_UPGRADE=1",
		"HOMEBREW_NO_ANALYTICS=1", "HOMEBREW_NO_ASK=1", "HOMEBREW_NO_SUDO=1", "GIT_TERMINAL_PROMPT=0",
	}
	cmd.Dir = home
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return interruptGroup(cmd.Process.Pid) }
	// Не сохраняем stdout/stderr Homebrew и не передаём их интерфейсу.
	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return fmt.Errorf("Homebrew завершил установку с ошибкой (код %d). Проверьте подключение и доступ к папке Homebrew", exit.ExitCode())
		}
		return errors.New("Не удалось выполнить установку. Проверьте доступность Homebrew")
	}
	if remaining := missingLibraries(prefix, services); len(remaining) > 0 {
		return missingError(remaining)
	}
	return nil
}

// Прерываем только созданную нами группу. Даём Homebrew время снять блокировки.
func interruptGroup(pid int) error {
	if pid <= 1 {
		return os.ErrProcessDone
	}
	if err := syscall.Kill(-pid, syscall.SIGINT); err != nil {
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	end := time.Now().Add(2 * time.Second)
	for time.Now().Before(end) {
		if syscall.Kill(-pid, 0) == syscall.ESRCH {
			return nil
		}
		time.Sleep(40 * time.Millisecond)
	}
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != syscall.ESRCH {
		return err
	}
	return nil
}
