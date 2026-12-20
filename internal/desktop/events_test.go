package desktop

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"baker/internal/chain"
)

func TestEventNotificationText(t *testing.T) {
	n := chain.Current()
	kinds := []string{"baked", "rewards", "delegator", "vote", "missed", "stopped", "disk", "octez", "activation", "payout", "summary", "test"}
	if len(eventMessages) != len(kinds) {
		t.Fatal("перечень событий изменился")
	}
	for i, lang := range []string{"ru", "en", "es", "fr", "ja"} {
		t.Run(lang, func(t *testing.T) {
			seen := map[string]bool{}
			for _, kind := range kinds {
				title, message, err := eventNotificationText(lang, n.Title, kind)
				if err != nil || title != "Tezos Baker · "+n.Title || message != eventMessages[kind][i] {
					t.Fatalf("неверное уведомление %s", kind)
				}
				if !utf8.ValidString(message) || strings.TrimSpace(message) == "" || seen[message] ||
					strings.ContainsAny(message, "\n\r\x00<>%") {
					t.Fatalf("проверьте шаблон %s", kind)
				}
				seen[message] = true
			}
		})
	}
	title, message, err := eventNotificationText("--example", n.Name, "test")
	if err != nil || title != "Tezos Baker · "+n.Title || message != eventMessages["test"][0] {
		t.Error("неизвестный язык должен использовать стандартный перевод")
	}
}

func TestEventNotificationRejectsOtherData(t *testing.T) {
	current, other := chain.Current().Title, "Mainnet"
	if current == other {
		other = "Shadownet"
	}
	for _, req := range [][2]string{
		{"", "test"}, {other, "test"}, {"--hint", "vote"}, {current + "\nextra", "summary"},
		{current, ""}, {current, "baked\nextra"}, {current, "--expire-time=0"}, {current, "reward:100"},
	} {
		title, body, err := eventNotificationText("en", req[0], req[1])
		if err != notifyFailed || title != "" || body != "" {
			t.Fatal("приняты данные из другой сети или событие вне списка")
		}
	}
}

// Проверяем только аргументы, без запуска osascript и notify-send на компьютере.
func TestDesktopNotificationCommand(t *testing.T) {
	title, body := "Tezos Baker · Shadownet", "Test message"
	ctx := t.Context()
	linux := notificationCommand(ctx, "linux", title, body)
	if linux == nil || !slices.Equal(linux.Args, []string{"/usr/bin/notify-send", "--app-name=Tezos Baker", "--", title, body}) {
		t.Error("неверный вызов notify-send")
	}
	mac := notificationCommand(ctx, "darwin", title, body)
	if mac == nil || len(mac.Args) != 5 || mac.Args[0] != "/usr/bin/osascript" || mac.Args[1] != "-e" ||
		!strings.Contains(mac.Args[2], "display notification") || strings.Contains(mac.Args[2], title) ||
		strings.Contains(mac.Args[2], body) || !slices.Equal(mac.Args[3:], []string{title, body}) {
		t.Error("заголовок и текст должны передаваться отдельно от AppleScript")
	}
	if notificationCommand(ctx, "unsupported", title, body) != nil {
		t.Error("неподдерживаемая ОС")
	}
}
