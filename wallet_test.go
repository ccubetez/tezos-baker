package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"baker/internal/control"
	"baker/internal/desktop"
)

func TestWalletAPI(t *testing.T) {
	const host = "127.0.0.1:38765"
	const origin = "http://" + host
	const token = "test-session-secret-1"
	const info = `{"Cmd":"info"}`
	const media = "application/json"
	calls := 0
	h := walletHandler(origin, token, "tab", func(ctx context.Context, id string, d control.WalletAction) (control.WalletView, error) {
		calls++
		if id != "tab" || d.Cmd != "info" || ctx == nil {
			t.Fatal("неверный вызов")
		}
		return control.WalletView{Chain: "NetXsqzbfFenSTS"}, nil
	})
	for _, test := range []struct {
		name, method, path, host, origin, secret, media, body string
		code                                                  int
	}{
		{"index", "GET", "/", host, "", "", "", "", 200},
		{"asset", "GET", "/wallet.js", host, "", "", "", "", 200},
		{"style", "GET", "/wallet.css", host, "", "", "", "", 200},
		{"logo", "GET", "/logo.svg", host, "", "", "", "", 200},
		{"desktop", "GET", "/main.js", host, origin, token, "", "", 404},
		{"private API", "POST", "/api/action", host, origin, token, media, `{"Cmd":"startSigner"}`, 404},
		{"desktop state", "GET", "/api/state", host, origin, token, "", "", 404},
		{"cross-origin", "POST", "/api", host, "http://127.0.0.1:38766", token, media, info, 403},
		{"host", "POST", "/api", "test.invalid", origin, token, media, info, 403},
		{"missing origin", "POST", "/api", host, "", token, media, info, 403},
		{"missing token", "POST", "/api", host, origin, "", media, info, 403},
		{"old token", "POST", "/api", host, origin, "test-session-secret-2", media, info, 403},
		{"no query", "POST", "/api?x=3", host, origin, token, media, info, 403},
		{"no CORS", "OPTIONS", "/api", host, "https://outside.invalid", token, media, info, 403},
		{"no get", "GET", "/api", host, origin, token, media, info, 405},
		{"no forms", "POST", "/api", host, origin, token, "text/plain", info, 415},
		{"unknown field", "POST", "/api", host, origin, token, media, `{"Cmd":"info","password":"unwanted"}`, 400},
		{"long", "POST", "/api", host, origin, token, media, info + strings.Repeat(" ", 2048), 400},
		{"duplicate", "POST", "/api", host, origin, token, media, info + info, 400},
		{"read", "POST", "/api", host, origin, token, media, info, 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			req.Host = test.host
			req.Header.Set("Origin", test.origin)
			req.Header.Set("Content-Type", test.media)
			req.Header.Set("Authorization", "Bearer "+test.secret)
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != test.code {
				t.Fatalf("HTTP %d, ожидали %d", res.Code, test.code)
			}
			if strings.Contains(res.Body.String(), token) || res.Header().Get("Access-Control-Allow-Origin") != "" || res.Header().Get("Cache-Control") != "no-store" || !strings.Contains(res.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || res.Header().Get("Referrer-Policy") != "no-referrer" {
				t.Fatal("нарушена изоляция запроса")
			}
			if test.name == "read" {
				var data map[string]any
				if json.Unmarshal(res.Body.Bytes(), &data) != nil || data["Chain"] != "NetXsqzbfFenSTS" || data["Config"] != nil || data["Events"] != nil {
					t.Fatal("проверьте видимость данных")
				}
			}
		})
	}
	if calls != 1 {
		t.Fatal("лишние обращения к контроллеру", calls)
	}
}

func TestChromeRejectsExternal(t *testing.T) {
	for _, bad := range []string{"https://example.org", "file:///tmp/x", "http://127.0.0.1:1@outside.invalid", "http://0.0.0.0:3414", "-x"} {
		if stop, err := desktop.OpenChrome(bad); err == nil || stop != nil {
			t.Fatal("недопустимый адрес")
		}
	}
	w := app{}
	w.wallet.close()
	if w.openTemple() == nil {
		t.Fatal("открытие после закрытия")
	}
}
