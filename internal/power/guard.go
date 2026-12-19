package power

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"baker/internal/chain"
)

type Guard struct {
	mu         sync.Mutex
	lock       *inhibitor
	retryAfter time.Time
	acquire    func() (*inhibitor, error)
}

func (g *Guard) Update(active bool, policy string, b Battery) (status string, detail string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	switch {
	case !active || (policy != "ac" && policy != "always"):
		g.release()
		return "off", "Защита от сна выключена"
	case Critical(b):
		g.release()
		return "waiting", "Критический заряд. Подключите питание."
	case policy == "ac" && b.Source != "ac":
		g.release()
		if b.Source == "battery" {
			return "waiting", "Работа от батареи. Подключите питание для защиты от сна."
		}
		return "waiting", "Источник питания неизвестен. Для стационарного компьютера выберите «Всегда»."
	}

	if g.lock != nil && g.lock.exited() {
		g.release()
		g.retryAfter = time.Now().Add(10 * time.Second)
	}
	if g.lock == nil && !time.Now().Before(g.retryAfter) {
		acquire := g.acquire
		if acquire == nil {
			acquire = systemLock
		}
		lock, err := acquire()
		if err != nil {
			g.retryAfter = time.Now().Add(time.Minute)
		} else {
			g.lock = lock
		}
	}
	if g.lock == nil {
		return "failed", "Не удалось запретить автоматический сон. Проверьте настройки питания. Повторим попытку позже."
	}
	return "active", "Сон при бездействии отключён. Закрытие крышки может прервать работу."
}

// Retry разрешает следующую попытку без смены политики питания.
// Действующую защиту не снимаем.
func (g *Guard) Retry() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lock == nil {
		g.retryAfter = time.Time{}
	}
}

func (g *Guard) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.release()
}

func (g *Guard) release() {
	if g.lock != nil {
		g.lock.close()
		g.lock = nil
	}
	g.retryAfter = time.Time{}
}

type inhibitor struct {
	cmd     *exec.Cmd
	done    chan struct{}
	release func()
}

func watch(cmd *exec.Cmd, release func()) *inhibitor {
	lock := &inhibitor{cmd, make(chan struct{}), release}
	go func() {
		_ = cmd.Wait()
		close(lock.done)
	}()
	return lock
}

func (l *inhibitor) exited() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

func (l *inhibitor) close() {
	l.release()
	select {
	case <-l.done:
	case <-time.After(time.Second):
		_ = l.cmd.Process.Kill()
		<-l.done
	}
}

func systemLock() (*inhibitor, error) {
	switch runtime.GOOS {
	case "linux":
		return logindLock(exec.Command("/usr/bin/systemd-inhibit",
			"--what=idle", "--mode=block", "--no-ask-password",
			"--who=Tezos Baker", "--why="+chain.Current().Title, "--", "/bin/cat"))
	case "darwin":
		return macLock()
	default:
		return nil, errors.New("управление питанием не поддерживается")
	}
}

// logind запускает cat только после успешного запрета сна. Обмен байтом
// подтверждает запуск. При аварии контроллера ядро закрывает канал и cat получает EOF.
func logindLock(cmd *exec.Cmd) (*inhibitor, error) {
	input, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer input.Close()
	reader, output, err := os.Pipe()
	if err != nil {
		writer.Close()
		return nil, err
	}
	defer reader.Close()
	cmd.Stdin, cmd.Stdout = input, output
	if err := cmd.Start(); err != nil {
		writer.Close()
		output.Close()
		return nil, err
	}
	output.Close()
	lock := watch(cmd, func() { writer.Close() })
	if err := reader.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		lock.close()
		return nil, err
	}
	var check [1]byte
	if _, err := writer.Write([]byte{1}); err != nil {
		lock.close()
		return nil, err
	}
	if _, err := io.ReadFull(reader, check[:]); err != nil || check[0] != 1 || lock.exited() {
		lock.close()
		return nil, errors.New("logind не подтвердил блокировку")
	}
	return lock, nil
}

// caffeinate -i использует PreventUserIdleSystemSleep в IOKit.
// -w снимает запрос при завершении контроллера, в том числе при аварии.
func macLock() (*inhibitor, error) {
	cmd := exec.Command("/usr/bin/caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	lock := watch(cmd, func() { _ = cmd.Process.Kill() })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for ctx.Err() == nil && !lock.exited() {
		data, err := exec.CommandContext(ctx, "/usr/bin/pmset", "-g", "assertions").Output()
		if err != nil {
			break
		}
		if hasAssertion(string(data), cmd.Process.Pid) && !lock.exited() {
			return lock, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	lock.close()
	return nil, errors.New("macOS не подтвердила блокировку")
}

func hasAssertion(report string, pid int) bool {
	prefix := "pid " + strconv.Itoa(pid) + "(caffeinate)"
	for _, line := range strings.Split(report, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) && strings.Contains(line, "PreventUserIdleSystemSleep") {
			return true
		}
	}
	return false
}
