package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"baker/internal/vault"
)

// Изолированные тесты. Проверка запроса завершается внутри RoundTrip.
const (
	testChat    = "-1001234567890"
	testToken   = "1234:" + "Test_Bot-" + "not-a-live-credential"
	testMessage = "Тест · 監視 \n<&>"
	validReply  = `{"ok":true,"result":{"message_id":19,"chat":{"id":` + testChat + `}}}`
)

var testID = strings.Repeat("a", 64)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type memoryStore struct {
	id          string
	value, last []byte
	err         error
}

func (m *memoryStore) Capabilities() vault.Caps { return vault.Caps{Automatic: true} }
func (m *memoryStore) Save(_ context.Context, id, mode string, value []byte) error {
	if m.err != nil {
		return m.err
	}
	if mode != "auto" {
		return vault.ErrUnavailable
	}
	m.id = id
	m.last = value
	m.value = bytes.Clone(value)
	return nil
}
func (m *memoryStore) Load(_ context.Context, id, mode string) ([]byte, error) {
	if m.err != nil {
		return nil, m.err
	}
	if id != m.id || mode != "auto" {
		return nil, vault.ErrMissing
	}
	m.last = bytes.Clone(m.value)
	return m.last, nil
}
func (m *memoryStore) Delete(_ context.Context, id, mode string) error {
	if m.err != nil {
		return m.err
	}
	if id != m.id || mode != "auto" {
		return vault.ErrMissing
	}
	m.id = ""
	m.value = nil
	return nil
}

func mockClient(f transport) (*Client, *memoryStore) {
	c := New()
	store := new(memoryStore)
	c.store = store
	c.http.Transport = f
	return c, store
}

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestSendMessage(t *testing.T) {
	calls := 0
	c, store := mockClient(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" || r.URL.String() != "https://api.telegram.org/bot"+testToken+"/sendMessage" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected destination or content type")
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal("invalid request body")
		}
		options, ok := payload["link_preview_options"].(map[string]any)
		if !ok || options["is_disabled"] != true || len(payload) != 3 || payload["text"] != testMessage || payload["chat_id"] != float64(-1001234567890) {
			t.Fatal("unexpected Telegram message")
		}
		return response(200, validReply), nil
	})
	ctx := t.Context()
	if !c.Available() || c.http.Timeout <= 0 || c.http.Timeout > 15*time.Second {
		t.Fatal("unsupported client settings")
	}
	if err := c.Test(ctx, testToken, testChat, testMessage); err != nil || store.id != "" || calls != 1 {
		t.Fatal("test must send once without persisting")
	}
	if err := c.Save(ctx, testID, testToken, testChat); err != nil || calls != 1 || string(store.value) != testToken+"|"+testChat || len(store.value) > 128 {
		t.Fatal("secret must be saved as one item")
	}
	if !bytes.Equal(store.last, make([]byte, len(store.last))) {
		t.Error("uncleared saved secret")
	}
	if err := c.Send(ctx, strings.Repeat("b", 64), testMessage); err != ErrStorage || calls != 1 {
		t.Error("other profile matched")
	}
	if err := c.Send(ctx, testID, testMessage); err != nil || calls != 2 {
		t.Fatal("unexpected send failure")
	}
	if !bytes.Equal(store.last, make([]byte, len(store.last))) {
		t.Error("uncleared loaded secret")
	}
	for range 2 {
		if c.Delete(ctx, testID) != nil {
			t.Fatal("delete must be idempotent")
		}
	}
	if c.Send(ctx, testID, testMessage) != ErrStorage || calls != 2 {
		t.Error("deleted credentials were reused")
	}
}

func TestInvalidInput(t *testing.T) {
	c, store := mockClient(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })
	ctx := t.Context()
	for _, token := range []string{"", "1:short", "word:" + strings.Repeat("X", 30), "0:" + strings.Repeat("X", 30), testToken + "/", "\r" + testToken, testToken + "?x", testToken + "#etc", testToken + "@host", testToken + "|123", testToken + "\n", testToken + "%3a", testToken + strings.Repeat("x", 77)} {
		if c.Save(ctx, testID, token, testChat) != ErrInvalid || c.Test(ctx, token, testChat, "test") != ErrInvalid {
			t.Error("bad token accepted")
		}
	}
	for _, chat := range []string{"", "001", "0", "+123", "-0", "@user", "2.11", "123|456", "123\n", "4503599627370496", "-4503599627370496", "9223372036854775807999"} {
		if c.Save(ctx, testID, testToken, chat) != ErrInvalid || c.Test(ctx, testToken, chat, "test") != ErrInvalid {
			t.Error("bad chat accepted")
		}
	}
	for _, id := range []string{"", "unknown", strings.Repeat("X", 64), testID + "a"} {
		if c.Save(ctx, id, testToken, testChat) != ErrInvalid || c.Send(ctx, id, "test") != ErrInvalid || c.Delete(ctx, id) != ErrInvalid {
			t.Error("bad id accepted")
		}
	}
	if store.id != "" {
		t.Fatal("bad data saved")
	}
	for _, text := range []string{"", " \n ", testToken, "\xff", strings.Repeat("🟢", 4097), strings.Repeat("a", 20000)} {
		if c.Test(ctx, testToken, "123", text) != ErrInvalid {
			t.Error("bad text accepted")
		}
	}
	store.id = testID
	for _, bad := range []string{"", testToken, "|" + testChat, testToken + "|" + testChat + "|0", testToken + "|0"} {
		store.value = []byte(bad)
		if c.Send(ctx, testID, testMessage) != ErrStorage {
			t.Error("corrupt record accepted")
		}
	}
	store.err = errors.New(testToken + " " + testChat)
	if c.Send(ctx, testID, testMessage) != ErrStorage || c.Save(ctx, testID, testToken, testChat) != ErrStorage || c.Delete(ctx, testID) != ErrStorage {
		t.Fatal("vault failure not redacted")
	}
}

func TestHTTPBoundary(t *testing.T) {
	for _, test := range []struct {
		name         string
		code         int
		body, header string
		want         error
		delay        time.Duration
	}{
		{"network", 0, "", "", ErrUnavailable, 0},
		{"redirect", 307, "", "", ErrUnavailable, 0},
		{"forbidden", 403, `{"ok":false,"error_code":403,"description":"` + testToken + " " + testChat + `"}`, "", ErrRejected, 0},
		{"unauthorized", 401, "", "", ErrRejected, 0},
		{"bad chat", 200, `{"ok":false,"error_code":400}`, "", ErrRejected, 0},
		{"retry", 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":33}}`, "", ErrLimited, 33 * time.Second},
		{"retry without JSON", 429, "", "87", ErrLimited, 87 * time.Second},
		{"retry default", 429, "", "", ErrLimited, time.Minute},
		{"limit code", 200, `{"ok":false,"error_code":429,"parameters":{"retry_after":42}}`, "43", ErrLimited, 43 * time.Second},
		{"failed", 503, validReply, "", ErrUnavailable, 0},
		{"missing message", 200, `{"ok":true}`, "", ErrUnavailable, 0},
		{"wrong chat", 200, strings.Replace(validReply, testChat, "123", 1), "", ErrUnavailable, 0},
		{"malformed", 200, validReply + "{}", "", ErrUnavailable, 0},
		{"oversize", 200, validReply + strings.Repeat(" ", 1<<17), "", ErrUnavailable, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			c, _ := mockClient(func(r *http.Request) (*http.Response, error) {
				calls++
				if test.code == 0 {
					return nil, errors.New(r.URL.String() + " " + testChat)
				}
				res := response(test.code, test.body)
				if test.code == 307 {
					res.Header.Set("Location", "https://example.invalid/insecure")
				}
				if test.header != "" {
					res.Header.Set("Retry-After", test.header)
				}
				return res, nil
			})
			err := c.Test(t.Context(), testToken, testChat, testMessage)
			if !errors.Is(err, test.want) || RetryAfter(fmt.Errorf("wrapped: %w", err)) != test.delay || calls != 1 {
				t.Error("unexpected status, wait or repeated delivery")
			}
			for e := err; e != nil; e = errors.Unwrap(e) {
				if strings.Contains(e.Error(), testToken) || strings.Contains(e.Error(), testChat) {
					t.Fatal("sensitive diagnostic")
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	c, _ := mockClient(func(r *http.Request) (*http.Response, error) {
		cancel()
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	if err := c.Test(parent, testToken, testChat, "test"); err != ErrUnavailable {
		t.Fatal("cancellation error exposed")
	}
}
