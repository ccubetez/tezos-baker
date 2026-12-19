// Package telegram sends one-way, opt-in Watchdog notifications.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"baker/internal/vault"
)

// Ни URL из сетевых ошибок, ни описание ответа Telegram не попадают в журнал.
var (
	ErrInvalid     = errors.New("invalid Telegram input")
	ErrStorage     = errors.New("Telegram credentials unavailable")
	ErrRejected    = errors.New("Telegram rejected the request")
	ErrUnavailable = errors.New("Telegram unavailable")
	ErrLimited     = errors.New("Telegram rate limit")
)

type limitError struct{ after time.Duration }

func (e *limitError) Error() string { return ErrLimited.Error() }
func (e *limitError) Unwrap() error { return ErrLimited }

func RetryAfter(err error) time.Duration {
	var e *limitError
	if errors.As(err, &e) {
		return e.after
	}
	return 0
}

type Client struct {
	store vault.Store
	http  *http.Client
}

func New() *Client {
	return &Client{
		store: vault.Telegram(),
		http: &http.Client{
			Transport: &http.Transport{
				MaxResponseHeaderBytes: 32 << 10,
				IdleConnTimeout:        15 * time.Second,
				MaxIdleConnsPerHost:    1,
			},
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) Available() bool { return c.store.Capabilities().Automatic }

var (
	refPattern   = regexp.MustCompile(`^[a-f0-9]{64}$`)
	tokenPattern = regexp.MustCompile(`^[1-9][0-9]{0,15}:[A-Za-z0-9_-]{20,80}$`)
)

func parseChatID(chatID string) (int64, bool) {
	// Целое число с точным представлением. Отрицательные ID допустимы для групп.
	id, err := strconv.ParseInt(chatID, 10, 64)
	return id, err == nil && id != 0 && id > -(1<<52) && id < 1<<52 && strconv.FormatInt(id, 10) == chatID
}

// Save принимает новую случайную ссылку профиля. Токен и ID чата хранятся
// одной записью. При ошибке системного хранилища запасного файла нет.
func (c *Client) Save(ctx context.Context, id, token, chatID string) error {
	if _, ok := parseChatID(chatID); !ok || !refPattern.MatchString(id) || !tokenPattern.MatchString(token) {
		return ErrInvalid
	}
	secret := make([]byte, 0, len(token)+1+len(chatID))
	secret = append(secret, token...)
	secret = append(secret, '|')
	secret = append(secret, chatID...)
	defer clear(secret)
	if c.store.Save(ctx, id, "auto", secret) != nil {
		return ErrStorage
	}
	return nil
}

func (c *Client) Delete(ctx context.Context, id string) error {
	if !refPattern.MatchString(id) {
		return ErrInvalid
	}
	if err := c.store.Delete(ctx, id, "auto"); err != nil && !errors.Is(err, vault.ErrMissing) {
		return ErrStorage
	}
	return nil
}

func (c *Client) Send(ctx context.Context, id, text string) error {
	if !refPattern.MatchString(id) {
		return ErrInvalid
	}
	secret, err := c.store.Load(ctx, id, "auto")
	defer clear(secret)
	if err != nil {
		return ErrStorage
	}
	token, target, found := bytes.Cut(secret, []byte{'|'})
	chat, valid := parseChatID(string(target))
	if !found || !valid || !tokenPattern.Match(token) {
		return ErrStorage
	}
	return c.send(ctx, string(token), chat, text)
}

// Test отправляет одно сообщение по явному запросу, без сохранения реквизитов.
func (c *Client) Test(ctx context.Context, token, chatID, text string) error {
	chat, valid := parseChatID(chatID)
	if !valid || !tokenPattern.MatchString(token) {
		return ErrInvalid
	}
	return c.send(ctx, token, chat, text)
}

type reply struct {
	OK         bool `json:"ok"`
	ErrorCode  int  `json:"error_code"`
	Parameters struct {
		RetryAfter int64 `json:"retry_after"`
	} `json:"parameters"`
	Result struct {
		MessageID int64 `json:"message_id"`
		Chat      struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	} `json:"result"`
}

// https://core.telegram.org/bots/api#sendmessage
// Нет команд, входящих обновлений, разметки, превью ссылок и повторных POST.
func (c *Client) send(ctx context.Context, token string, chat int64, text string) error {
	if len(text) > 4096*utf8.UTFMax || !utf8.ValidString(text) || strings.TrimSpace(text) == "" ||
		utf8.RuneCountInString(text) > 4096 || strings.Contains(text, token) {
		return ErrInvalid
	}
	payload, _ := json.Marshal(map[string]any{
		"chat_id":              chat,
		"text":                 text,
		"link_preview_options": map[string]bool{"is_disabled": true},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+token+"/sendMessage", bytes.NewReader(payload))
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()

	const maxResponse = 64 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	defer clear(data)
	var result reply
	ok := err == nil && len(data) <= maxResponse && json.Unmarshal(data, &result) == nil
	if resp.StatusCode == http.StatusTooManyRequests || ok && result.ErrorCode == http.StatusTooManyRequests {
		seconds, _ := strconv.ParseInt(resp.Header.Get("Retry-After"), 10, 32)
		if ok {
			seconds = max(seconds, result.Parameters.RetryAfter)
		}
		if seconds < 1 || seconds > 1<<31-1 {
			seconds = 60
		}
		return &limitError{time.Duration(seconds) * time.Second}
	}
	if rejected(resp.StatusCode) || ok && rejected(result.ErrorCode) {
		return ErrRejected
	}
	if !ok || resp.StatusCode != http.StatusOK || !result.OK || result.ErrorCode != 0 || result.Result.MessageID <= 0 || result.Result.Chat.ID != chat {
		return ErrUnavailable
	}
	return nil
}

func rejected(code int) bool {
	return code >= 400 && code < 500 && code != http.StatusRequestTimeout
}
