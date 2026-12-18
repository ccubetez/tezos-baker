package desktop

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"testing"
)

func TestPasswordPipe(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		want        error
	}{
		{"empty", "", ErrPasswordEmpty},
		{"explicit cancel", "C", ErrPasswordCancelled},
		{"dialog error", "E", dialogFailed},
		{"invalid protocol", "not-a-response", ErrPasswordProtocol},
		{"max unicode", "K" + strings.Repeat(strings.Repeat("🧪", 128)+"\n", 2), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("/bin/cat")
			cmd.Stdin = strings.NewReader(tc.reply)
			result, err := passwordPipe(cmd)
			if err != tc.want || (result == nil) != (err != nil) {
				t.Fatal("неверный результат диалога")
			}
			if result != nil {
				output, err := io.ReadAll(result)
				result.Close()
				if err != nil || string(output) != tc.reply[1:] {
					t.Fatal("искажён ответ диалога")
				}
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r, e := KeyPassword(ctx); r != nil || e != dialogFailed {
		t.Fatal("отмена при закрытии приложения")
	}
	if r, e := passwordPipe(exec.Command("/usr/bin/false")); r != nil || e != dialogFailed {
		t.Fatal("ненулевой код выхода принят за отмену")
	}
}
