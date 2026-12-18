package desktop

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
)

//go:embed password.js
var macPassword string

//go:embed password.py
var linuxPassword string

// KeyPassword возвращает читающий конец анонимного канала для stdin Octez.
// Контроллер видит только результат диалога. При отмене канал не возвращается.
func KeyPassword(ctx context.Context) (*os.File, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", macPassword, dialogArgs())
	case "linux":
		cmd = exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", linuxPassword, dialogArgs())
	default:
		return nil, dialogFailed
	}
	// Не подключаем внешние модули или отладочные библиотеки из окружения.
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

var (
	ErrPasswordCancelled = errors.New("Ввод пароля отменён")
	ErrPasswordEmpty     = errors.New("Окно пароля завершилось без ответа")
	ErrPasswordProtocol  = errors.New("Неизвестный ответ окна пароля")
	dialogFailed         = errors.New("Ошибка системного окна пароля")
)

func passwordPipe(cmd *exec.Cmd) (*os.File, error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, dialogFailed
	}
	// До 1027 байт вместе с меткой и двумя строками UTF-8. Канал ОС
	// вмещает ответ до запуска подписанта, без файла или строки в Go.
	cmd.Stdout = write
	err = cmd.Run()
	write.Close()
	if err != nil {
		read.Close()
		return nil, dialogFailed
	}
	var flag [1]byte
	_, err = io.ReadFull(read, flag[:])
	if err == nil && flag[0] == 'K' {
		return read, nil
	}
	read.Close()
	switch {
	case err == io.EOF:
		return nil, ErrPasswordEmpty
	case err != nil || flag[0] == 'E':
		return nil, dialogFailed
	case flag[0] == 'C':
		return nil, ErrPasswordCancelled
	default:
		return nil, ErrPasswordProtocol
	}
}
