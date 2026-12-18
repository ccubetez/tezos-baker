package octez

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"baker/internal/chain"
)

// Версия 26 — нижняя граница адаптера (Ushuaia2).
var versionRE = regexp.MustCompile(`(?i)\bOctez\s+v?([0-9]+)\.([0-9]+)(\.[0-9]+)?([ )\r\n]|$)`)
var blockRE = regexp.MustCompile(`^B[1-9A-HJ-NP-Za-km-z]{50}$`)

func executable(exe string) bool {
	if !filepath.IsAbs(exe) || filepath.Base(exe) != "octez-node" {
		return false
	}
	info, err := os.Stat(exe)
	return err == nil && info.Mode().IsRegular() && info.Mode()&0111 != 0 && info.Mode()&0002 == 0
}

// Detect ищет сначала установленную приложением копию, затем системные.
func Detect(binDir string) (path, version string, err error) {
	candidates := []string{binDir, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	candidates = append(candidates, filepath.SplitList(os.Getenv("PATH"))...)
	seen := map[string]bool{}
	err = errors.New("Установите Octez через приложение или проверьте установку octez-node")
	for _, dir := range candidates {
		p := filepath.Join(dir, "octez-node")
		if seen[p] || !executable(p) {
			continue
		}
		seen[p] = true
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		cmd := exec.CommandContext(ctx, p, "--version")
		cmd.WaitDelay = time.Second
		var out limited
		cmd.Stdout = &out
		runerr := cmd.Run()
		cancel()
		match := versionRE.FindStringSubmatch(string(out))
		if runerr == nil && match != nil {
			major, e := strconv.Atoi(match[1])
			if e == nil && major >= 26 {
				return p, match[1] + "." + match[2] + match[3], nil
			}
		}
		err = errors.New("Проверьте версию Octez. Требуется стабильная версия 26.0 или новее")
	}
	return "", "", err
}

// Храним только ограниченный хвост ответа. Сырые сообщения не покидают адаптер.
type limited []byte

func (l *limited) Write(data []byte) (int, error) {
	const size = 8192
	n := len(data)
	if n >= size {
		*l = append((*l)[:0], data[n-size:]...)
	} else {
		if excess := len(*l) + n - size; excess > 0 {
			*l = (*l)[excess:]
		}
		*l = append(*l, data...)
	}
	return n, nil
}

func emit(log func(string), line string) {
	if log != nil {
		log(line)
	}
}

func reason(output limited, fallback string) error {
	s := strings.ToLower(string(output))
	switch {
	case strings.Contains(s, "zcash") || strings.Contains(s, "sapling"):
		return errors.New("Не найдены параметры Sapling. Установите полный комплект Octez")
	case strings.Contains(s, "address already in use"):
		return errors.New("Порт узла занят. Проверьте, запущен ли другой экземпляр")
	case strings.Contains(s, "no space left"):
		return errors.New("Недостаточно места для данных узла")
	case strings.Contains(s, "already locked") || strings.Contains(s, "locked by another"):
		return errors.New("Другой узел использует эту папку. Остановите его перед запуском")
	case strings.Contains(s, "permission denied"):
		return errors.New("Недостаточно прав для запуска узла. Проверьте доступ к папке данных")
	case strings.Contains(s, "incompatible network"):
		return ErrWrongChain
	}
	return errors.New(fallback)
}

func launch(ctx context.Context, exe, dir, fail string, args ...string) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	dirs := []string{filepath.Join(filepath.Dir(exe), "share"), "/opt/homebrew/share", "/usr/local/share", "/usr/share"}
	if more := os.Getenv("XDG_DATA_DIRS"); more != "" {
		dirs = append(dirs, more)
	}
	cmd.Env = append(cmd.Environ(), "XDG_DATA_DIRS="+strings.Join(dirs, ":"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Octez закрывает контекст и хранилище по SIGINT. Не ищем процессы по имени.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 25 * time.Second
	var log limited
	cmd.Stderr, cmd.Stdout = &log, &log
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return reason(log, fail)
	}
	return nil
}

func safeConfig(dir string) error {
	file := filepath.Join(dir, "config.json")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return ErrWrongChain
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return errors.New("Нет доступа к настройкам узла")
	}
	var cfg struct {
		Dir     string          `json:"data-dir"`
		Network string          `json:"network"`
		RPC     json.RawMessage `json:"rpc"`
	}
	// Сгенерированная конфигурация v26 использует встроенную сеть с известным генезисом.
	// Внешние конфигурации и дополнительные адреса RPC не принимаем.
	if json.Unmarshal(b, &cfg) != nil || cfg.Network != chain.Current().Name || cfg.Dir != dir || cfg.RPC != nil {
		return ErrWrongChain
	}
	return nil
}

// Octez 26 при config init --network mainnet опускает поле network,
// поскольку это значение по умолчанию. Записываем его явно в новом
// конфиге. Чужой или неполный профиль не исправляем.
func pinMainnet(dir string) error {
	path := filepath.Join(dir, "config.json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return ErrWrongChain
	}
	b, err := os.ReadFile(path)
	var obj map[string]json.RawMessage
	var dataDir string
	var shell struct {
		Mode string `json:"history_mode"`
	}
	if err != nil || json.Unmarshal(b, &obj) != nil || obj == nil ||
		json.Unmarshal(obj["data-dir"], &dataDir) != nil || dataDir != dir || obj["rpc"] != nil {
		return ErrWrongChain
	}
	if _, exists := obj["network"]; exists {
		return safeConfig(dir)
	}
	if json.Unmarshal(obj["shell"], &shell) != nil || shell.Mode != "rolling" {
		return ErrWrongChain
	}
	obj["network"] = json.RawMessage(`"mainnet"`)
	tmp, err := os.CreateTemp(dir, ".network-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(obj)
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func prepare(ctx context.Context, exe, dir string, log func(string)) error {
	if !executable(exe) {
		return errors.New("Файл octez-node недоступен. Проверьте установку")
	}
	if !filepath.IsAbs(dir) || dir == "/" || filepath.Clean(dir) != dir || os.MkdirAll(dir, 0700) != nil {
		return errors.New("Выберите отдельную папку для данных узла")
	}
	entries, err := os.ReadDir(dir)
	info, e := os.Lstat(dir)
	if err != nil || e != nil || !info.IsDir() || info.Mode()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return errors.New("Проверьте права доступа к папке узла")
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("Папка узла содержит ссылку. Выберите новое расположение")
		}
	}
	if len(entries) == 0 {
		n := chain.Current()
		emit(log, "Настраиваем узел "+n.Title+" с сокращённой историей")
		if err := launch(ctx, exe, dir, "Не удалось настроить сеть "+n.Title, "config", "init", "--network", n.Name, "--history-mode", "rolling", "--data-dir", dir); err != nil {
			return err
		}
		if n.Name == "mainnet" {
			if err := pinMainnet(dir); err != nil {
				return err
			}
		}
	}
	return safeConfig(dir)
}

// Для окружений без локальных Unix-сокетов Octez поддерживает встроенную валидацию.
func singleProcess() bool {
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EACCES)
	}
	syscall.Close(fd)
	return false
}

// Run блокирует вызов до выхода узла. Отмена контекста инициирует штатную остановку.
func Run(ctx context.Context, exe, dir string, port int, log func(string)) error {
	if port < 1 || port > 65535 {
		return errors.New("Недопустимый порт RPC")
	}
	if err := prepare(ctx, exe, dir, log); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "identity.json")); os.IsNotExist(err) {
		emit(log, "Создаём сетевой идентификатор. При первом запуске это может занять несколько минут")
		if err := launch(ctx, exe, dir, "Не удалось создать сетевой идентификатор", "identity", "generate", "--data-dir", dir); err != nil {
			return err
		}
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	args := []string{"run", "--data-dir", dir, "--network", chain.Current().Name, "--rpc-addr", addr, "--net-addr", "[::]:19732"}
	if singleProcess() {
		emit(log, "Локальные Unix-сокеты недоступны. Octez будет проверять блоки в одном процессе")
		args = append(args, "--singleprocess")
	}
	if err := safeConfig(dir); err != nil {
		return err
	}
	emit(log, fmt.Sprintf("Запускаем %s. Локальный RPC на %s", chain.Current().Title, addr))
	return launch(ctx, exe, dir, "Octez завершил работу. Проверьте свободное место и доступность сети", args...)
}

// Import требует локальный файл и независимо проверенный хеш блока.
func Import(ctx context.Context, exe, dir, file, hash string, log func(string)) error {
	info, err := os.Lstat(file)
	if !filepath.IsAbs(file) || err != nil || !info.Mode().IsRegular() || info.Size() == 0 || !blockRE.MatchString(hash) {
		return errors.New("Проверьте файл снимка и хеш блока")
	}
	if err := prepare(ctx, exe, dir, log); err != nil {
		return err
	}
	for _, name := range []string{"context", "store"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return errors.New("Импорт доступен только для нового узла")
		}
	}
	emit(log, "Octez проверяет снимок и пересчитывает хеши блоков")
	return launch(ctx, exe, dir, "Ошибка импорта снимка. Проверьте его целостность и версию Octez", "snapshot", "import", file, "--block", hash, "--data-dir", dir)
}
