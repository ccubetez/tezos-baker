package account

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Дополнительная проверка в изолированном окружении с собственным
// локальным узлом Shadownet. Требует свободных 11732, 11734 и 18733.
// Компоненты подписи и кошелёк в этом тесте не используются.
func TestDALWithShadownetNode(t *testing.T) {
	if os.Getenv("BAKER_TEST_DAL_SHADOWNET") != "1" {
		t.Skip("Нужен изолированный узел на 18732")
	}
	exe, err := DetectDAL(filepath.Join(os.Getenv("BAKER_TEST_BIN"), "octez-node"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Library", "Application Support", "TezosBaker", "shadownet", "dal", testAddr)
	check := func(expected int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
		defer cancel()
		done := make(chan error, 1)
		started := make(chan int, 1)
		go func() {
			done <- RunDAL(ctx, exe, dir, testAddr, 18732, 18733, func(p DALProgress) {
				t.Log(p.Port, p.Info)
				if strings.HasPrefix(p.Info, "Ожидаем подключения") || strings.HasPrefix(p.Info, "Ждём адреса") {
					select {
					case started <- p.Port:
					default:
					}
				}
			})
		}()
		select {
		case e := <-done:
			t.Fatalf("DAL не запустился: %v", e)
		case port := <-started:
			if port != expected {
				t.Errorf("Порт %d, ожидали %d", port, expected)
			}
			if n, e := ProbeDAL(ctx, 18733); e != nil || n < 0 {
				t.Errorf("RPC DAL: %d %v", n, e)
			}
			var profiles struct {
				Controller struct {
					Attesters []string `json:"attesters"`
				} `json:"controller_profiles"`
			}
			if e := endpoint(18733).get(ctx, "/profiles", &profiles); e != nil || len(profiles.Controller.Attesters) != 1 || profiles.Controller.Attesters[0] != testAddr {
				t.Errorf("Активный профиль DAL не совпал: %v", e)
			}
			cancel()
			if e := <-done; !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		}
	}
	// Сначала проверяем повтор при конфликте, затем возврат на основной порт.
	held, err := net.Listen("tcp4", "127.0.0.1:11732")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	check(11734)
	held.Close()
	check(11732)
	if files, err := os.ReadDir(filepath.Join(dir, "daily_logs")); err != nil || len(files) == 0 {
		t.Fatal("Не появился журнал DAL в профиле с пробелами", err)
	}
	if _, err := os.Stat(strings.Replace(dir, "Application Support", "Application%20Support", 1)); !os.IsNotExist(err) {
		t.Fatal("Неверная папка журналов DAL")
	}
}
