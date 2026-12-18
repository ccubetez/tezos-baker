package account

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"baker/internal/chain"
	"baker/internal/platform"
)

// DetectDAL ищет установленный Octez рядом с узлом или в системных каталогах.
func DetectDAL(nodeExe string) (string, error) {
	const name = "octez-dal-node"
	paths := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	if filepath.IsAbs(nodeExe) {
		paths = append([]string{filepath.Dir(nodeExe)}, paths...)
	}
	if p, err := exec.LookPath(name); err == nil && filepath.IsAbs(p) {
		paths = append(paths, filepath.Dir(p))
	}
	for _, base := range paths {
		p := filepath.Join(base, name)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 && st.Mode()&0022 == 0 {
			return p, nil
		}
	}
	return "", errors.New("Установите компонент octez-dal-node из той же версии Octez")
}

// RunDAL запускает один профиль наблюдения за доступностью данных.
// Команда run с явными параметрами создаёт config.json при первом запуске.
func RunDAL(ctx context.Context, exe, dir, address string, l1port, dalport int, update func(DALProgress)) error {
	if !Valid(address) || !filepath.IsAbs(exe) || filepath.Base(exe) != "octez-dal-node" || !filepath.IsAbs(dir) ||
		l1port < 1 || l1port > 65535 || dalport < 1024 || dalport > 65535 || dalport == l1port {
		return errors.New("Проверьте параметры локального узла DAL")
	}
	if err := endpoint(l1port).verify(ctx); err != nil {
		return err
	}
	rpc := fmt.Sprintf("127.0.0.1:%d", dalport)
	listener, err := net.Listen("tcp4", rpc)
	if err != nil {
		return fmt.Errorf("Не удалось открыть локальный порт RPC %d. Проверьте, не запущена ли другая копия DAL", dalport)
	}
	listener.Close()
	if err := platform.PrivateDir(dir); err != nil {
		return errors.New("Для DAL нужна доступная папка данных с правами только для владельца")
	}
	// Допускаем только новый каталог либо повторный запуск нашего же профиля.
	network := chain.Current()
	marker := filepath.Join(dir, ".baker-"+network.Name)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return errors.New("Не удалось открыть каталог DAL")
	}
	if len(entries) == 0 {
		f, e := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return errors.New("Не удалось подготовить профиль DAL")
		}
		_, e = f.WriteString(network.ID + "/" + address)
		if closeErr := f.Close(); e != nil || closeErr != nil {
			return errors.New("Не удалось сохранить профиль DAL")
		}
	}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			return errors.New("Ссылки на внешние данные в каталоге DAL не разрешены")
		}
	}
	if info, err := os.Lstat(marker); err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(network.ID)+1+len(address)) {
		return errors.New("Не удалось проверить профиль DAL")
	}
	data, e := os.ReadFile(marker)
	if e != nil || string(data) != network.ID+"/"+address {
		return errors.New("Этот каталог относится к другому профилю DAL")
	}
	err = runDALProcess(ctx, exe, dir, address, l1port, rpc, 11732, update)
	if !errors.Is(err, errDALPort) || ctx.Err() != nil {
		return err
	}
	// Повтор разрешён только после явного отказа привязать P2P.
	if err := endpoint(l1port).verify(ctx); err != nil {
		return err
	}
	return runDALProcess(ctx, exe, dir, address, l1port, rpc, 11734, update)
}

// Путь относительно рабочей папки не даёт Octez записать daily_logs
// в соседнюю Application%20Support. Конфигурацию и базу не перезаписываем.
func runDALProcess(ctx context.Context, exe, dir, address string, l1port int, rpc string, port int, update func(DALProgress)) error {
	cmd := exec.CommandContext(ctx, exe, "run", "--data-dir", ".",
		"--endpoint="+string(endpoint(l1port)), "--rpc-addr="+rpc,
		"--metrics-addr=127.0.0.1:0", "--attester-profiles="+address,
		fmt.Sprintf("--net-addr=0.0.0.0:%d", port), fmt.Sprintf("--public-addr=127.0.0.1:%d", port))
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin", "XDG_DATA_DIRS=" + filepath.Join(filepath.Dir(exe), "share") + ":/opt/homebrew/share:/usr/local/share:/usr/share"}
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 12 * time.Second
	output := &dalOutput{port: port, update: update}
	// Одна общая приёмная сторона. os/exec последовательно вызывает Write.
	cmd.Stdout, cmd.Stderr = output, output
	if port == 11734 {
		output.emit("Порт 11732 занят. Пробуем подключиться через 11734")
	} else {
		output.emit("Запускаем процесс DAL")
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return output.failure(err)
}

// ProbeDAL возвращает количество подключений, но не подтверждает аттестацию.
func ProbeDAL(ctx context.Context, dalport int) (int, error) {
	if dalport < 1 || dalport > 65535 {
		return -1, errors.New("Некорректный адрес DAL")
	}
	var connected []struct {
		Point string `json:"point"`
	}
	if err := endpoint(dalport).get(ctx, "/p2p/points/info?connected", &connected); err != nil {
		return -1, err
	}
	if connected == nil {
		return -1, errors.New("Узел DAL не вернул список подключений")
	}
	for _, c := range connected {
		if strings.TrimSpace(c.Point) == "" {
			return -1, errors.New("Неизвестный ответ узла DAL")
		}
	}
	return len(connected), nil
}
