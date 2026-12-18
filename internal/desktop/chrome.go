package desktop

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// OpenChrome открывает отдельную вкладку, даже когда браузер по умолчанию другой.
// Командная строка содержит только одноразовую ссылку, действующую 45 секунд.
func OpenChrome(raw string) (func(), error) {
	if !validLocal(raw) {
		return nil, errors.New("Недопустимый адрес подключения Temple")
	}
	target, stop, err := handoff(raw)
	if err != nil {
		return nil, errors.New("Не удалось создать локальную ссылку для Chrome")
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("/usr/bin/open", "-b", "com.google.Chrome", target)
	} else {
		for _, path := range []string{"/usr/bin/google-chrome-stable", "/usr/bin/google-chrome", "/opt/google/chrome/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"} {
			if st, e := os.Stat(path); e == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 {
				cmd = exec.Command(path, target)
				break
			}
		}
	}
	failed := errors.New("Не удалось открыть Chrome. Проверьте установку браузера и расширения Temple")
	if cmd == nil || cmd.Start() != nil {
		stop()
		return nil, failed
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			stop()
			return nil, failed
		}
	case <-time.After(750 * time.Millisecond):
	}
	return stop, nil
}
