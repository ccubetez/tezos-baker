package desktop

import (
	"context"
	_ "embed"
	"os"
	"os/exec"
	"runtime"
)

//go:embed unlock.js
var macUnlock string

//go:embed unlock.py
var linuxUnlock string

// UnlockPassword возвращает одну строку для stdin подписанта через анонимный
// канал. Контроллер получает только дескриптор, без содержимого поля.
func UnlockPassword(ctx context.Context) (*os.File, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", macUnlock, dialogArgs())
	case "linux":
		cmd = exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", linuxUnlock, dialogArgs())
	default:
		return nil, dialogFailed
	}
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	if runtime.GOOS == "linux" {
		cmd.Env = append(cmd.Env, "LC_ALL=C.UTF-8")
	}
	for _, key := range []string{"HOME", "USER", "TMPDIR", "DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	return passwordPipe(cmd)
}
