// Package desktop opens one reusable system WebKit window per controller.
package desktop

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"baker/internal/chain"
)

//go:embed linux.py
var linuxWindow string

//go:embed mac.js
var macWindow string

//go:embed choose.py
var linuxChooser string

type Window struct {
	mu          sync.Mutex
	child       *helper
	stopHandoff func()
}

type helper struct {
	cmd   *exec.Cmd
	input io.WriteCloser
	done  chan struct{}
}

func (h *helper) close() {
	// EOF завершает только нашу оболочку, включая случай падения контроллера.
	h.input.Close()
	select {
	case <-h.done:
	case <-time.After(1500 * time.Millisecond):
		_ = h.cmd.Process.Kill()
		<-h.done
	}
}

func windowCommand() *exec.Cmd {
	if runtime.GOOS == "darwin" {
		return exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", macWindow, menuText(), strconv.Itoa(int(language.Load())), chain.Current().Title)
	}
	return exec.Command("/usr/bin/python3", "-I", "-c", linuxWindow, chain.Current().Title)
}

func startWindow(raw string, cmd *exec.Cmd) (*helper, error) {
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		input.Close()
		out.Close()
		return nil, err
	}
	h := &helper{cmd: cmd, input: input, done: make(chan struct{})}
	ready := make(chan bool, 1)
	go func() {
		lines := bufio.NewScanner(out)
		ready <- lines.Scan() && lines.Text() == "ready"
		_, _ = io.Copy(io.Discard, out)
		_ = cmd.Wait()
		close(h.done)
	}()
	// Фрагмент с токеном передаётся по закрытому каналу, а не в argv.
	if _, err = io.WriteString(input, raw+"\n"); err == nil {
		select {
		case ok := <-ready:
			if ok {
				return h, nil
			}
		case <-time.After(8 * time.Second):
		}
	}
	h.close()
	return nil, errors.New("не удалось открыть встроенное окно WebKit")
}

func validLocal(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "http" || u.User != nil || u.Hostname() != "127.0.0.1" {
		return false
	}
	port, err := strconv.Atoi(u.Port())
	return err == nil && port >= 1 && port <= 65535
}

// Open повторно показывает скрытое окно, не создавая второй контроллер.
func (w *Window) Open(raw string) error {
	if !validLocal(raw) {
		return errors.New("окно принимает только локальный адрес приложения")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.child != nil {
		select {
		case <-w.child.done:
		default:
			if _, err := io.WriteString(w.child.input, "show\n"); err == nil {
				return nil
			}
		}
		w.child.close()
		w.child = nil
	}
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New("графический сеанс недоступен. Откройте приложение после входа в систему")
	}
	if w.stopHandoff != nil {
		w.stopHandoff()
		w.stopHandoff = nil
	}
	h, err := startWindow(raw, windowCommand())
	if err != nil {
		target, stop, err := handoff(raw)
		if err != nil {
			return err
		}
		if err = openBrowser(target); err != nil {
			stop()
			return err
		}
		w.stopHandoff = stop
		return nil
	}
	w.child = h
	return nil
}

func (w *Window) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopHandoff != nil {
		w.stopHandoff()
		w.stopHandoff = nil
	}
	if w.child != nil {
		w.child.close()
		w.child = nil
	}
}

// OpenExternal получает адрес только из перечня ссылок контроллера.
func OpenExternal(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return errors.New("недопустимый адрес сайта")
	}
	return openBrowser(raw)
}

func openBrowser(raw string) error {
	opener := "/usr/bin/xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "/usr/bin/open"
	}
	// Браузер пользователя существует независимо от жизненного цикла приложения.
	cmd := exec.Command(opener, raw)
	if err := cmd.Start(); err != nil {
		return errors.New("не удалось запустить системный браузер")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return errors.New("не удалось открыть ссылку. Проверьте браузер по умолчанию")
		}
	case <-time.After(800 * time.Millisecond):
	}
	return nil
}

// ChooseFolder возвращает пустую строку при отмене диалога.
func ChooseFolder() (string, error) {
	return ChooseFolderContext(context.Background())
}

// ChooseFolderContext закрывает диалог, если окно больше не ждёт ответа.
func ChooseFolderContext(parent context.Context) (string, error) {
	return chooseLocalFolder(parent, dialogText(chain.Current(), language.Load()))
}
func ChooseDiagnosticFolder(parent context.Context) (string, error) {
	i := language.Load()
	labels := dialogText(chain.Current(), i)
	labels["folder"] = translation{"Выберите папку для отчёта диагностики (JSON)", "Choose a folder for the diagnostics report (JSON)", "Elige la carpeta para el informe de diagnóstico (JSON)", "Choisissez un dossier pour le rapport de diagnostic (JSON)", "診断レポート（JSON）の保存先を選択"}[i] + " · " + chain.Current().Title
	return chooseLocalFolder(parent, labels)
}

func ChoosePayoutFolder(parent context.Context) (string, error) {
	i := language.Load()
	labels := dialogText(chain.Current(), i)
	labels["folder"] = translation{"Выберите папку для отчёта о выплатах (CSV)", "Choose a folder for the payout report (CSV)", "Elige la carpeta para el informe de pagos (CSV)", "Choisissez un dossier pour le rapport de paiements (CSV)", "支払いレポート（CSV）の保存先を選択"}[i] + " · " + chain.Current().Title
	return chooseLocalFolder(parent, labels)
}

func ChooseParticipantsFolder(parent context.Context) (string, error) {
	i := language.Load()
	labels := dialogText(chain.Current(), i)
	labels["folder"] = translation{"Выберите папку для списка участников (CSV)", "Choose a folder for the participant list (CSV)", "Elige la carpeta para la lista de participantes (CSV)", "Choisissez un dossier pour la liste des participants (CSV)", "参加者リスト（CSV）の保存先を選択"}[i] + " · " + chain.Current().Title
	return chooseLocalFolder(parent, labels)
}

func ChooseRewardsFolder(parent context.Context) (string, error) {
	i := language.Load()
	labels := dialogText(chain.Current(), i)
	labels["folder"] = translation{"Выберите папку для истории наград (CSV)", "Choose a folder for reward history (CSV)", "Elige una carpeta para el historial de recompensas (CSV)", "Choisissez un dossier pour l’historique des récompenses (CSV)", "報酬履歴（CSV）の保存先を選択"}[i] + " · " + chain.Current().Title
	return chooseLocalFolder(parent, labels)
}

func chooseLocalFolder(parent context.Context, labels map[string]string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "/usr/bin/osascript", "-e", `on run argv
try
return POSIX path of (choose folder with prompt (item 1 of argv))
on error number -128
return ""
end try
end run`, labels["folder"])
	} else {
		data, _ := json.Marshal(labels)
		cmd = exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", linuxChooser, string(data))
	}
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("не удалось открыть выбор папки. Проверьте доступность графического сеанса")
	}
	path := strings.TrimSuffix(string(out), "\n")
	if path == "" {
		return "", nil
	}
	st, err := os.Stat(path)
	if err != nil || !filepath.IsAbs(path) || !st.IsDir() {
		return "", errors.New("выбранная папка недоступна")
	}
	return filepath.Clean(path), nil
}
