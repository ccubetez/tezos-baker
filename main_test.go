package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baker/internal/control"
)

func TestLocalAPI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	ctrl, err := control.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Close()
	const host = "127.0.0.1:18800"
	const same = "http://" + host
	a := app{ctrl: ctrl, origin: same, token: "in-memory-test"}
	h := a.handler()
	for _, tc := range []struct {
		name, method, path, host, origin, body string
		authorized                             bool
		code                                   int
	}{
		{"interface", "GET", "/", host, "", "", false, 200},
		{"asset", "GET", "/main.js", host, "", "", false, 200},
		{"private state", "GET", "/api/state", host, "", "", false, 403},
		{"authorized read", "GET", "/api/state", host, "", "", true, 200},
		{"unauthorized write", "POST", "/api/action", host, same, `{"Cmd":"quit"}`, false, 403},
		{"foreign origin", "POST", "/api/action", host, "https://outside.invalid", `{"Cmd":"quit"}`, true, 403},
		{"foreign host", "GET", "/api/state", "outside.invalid", "", "", true, 403},
		{"read only endpoint", "POST", "/api/state", host, same, "", true, 405},
		{"reject key data", "POST", "/api/action", host, same, `{"Cmd":"createConsensusKey","Value":"unexpected"}`, true, 409},
		{"reject password", "POST", "/api/action", host, same, `{"Cmd":"createConsensusKey","Password":"unexpected"}`, true, 400},
		{"reject foreign key request", "POST", "/api/action", host, "https://outside.invalid", `{"Cmd":"createConsensusKey"}`, true, 403},
		{"reject temple parameter", "POST", "/api/action", host, same, `{"Cmd":"openTemple","Value":"unexpected"}`, true, 409},
		{"reject temple before ready", "POST", "/api/action", host, same, `{"Cmd":"openTemple"}`, true, 409},
		{"reject wallet script", "GET", "/wallet.js", host, same, "", true, 404},
		{"reject wallet action", "POST", "/api", host, same, `{"Cmd":"info"}`, true, 404},
		{"unknown action", "POST", "/api/action", host, same, `{"Cmd":"exec","Value":"unknown"}`, true, 409},
		{"no mainnet", "POST", "/api/action", host, same, `{"Cmd":"network","Value":"Mainnet"}`, true, 409},
		{"unknown url", "POST", "/api/action", host, same, `{"Cmd":"link","Value":"https://example.org"}`, true, 409},
		{"bad field", "POST", "/api/action", host, same, `{"Cmd":"theme","path":"/"}`, true, 400},
		{"double object", "POST", "/api/action", host, same, `{"Cmd":"theme","Value":"light"}{}`, true, 400},
		{"oversized request", "POST", "/api/action", host, same, `{"Cmd":"theme","Value":"dark"}` + strings.Repeat(" ", 2048), true, 400},
		{"valid preference", "POST", "/api/action", host, same, `{"Cmd":"theme","Value":"dark"}`, true, 200},
		{"valid address", "POST", "/api/action", host, same, `{"Cmd":"address","Value":"tz1burnburnburnburnburnburnburjAYjjX"}`, true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Host = tc.host
			req.Header.Set("Origin", tc.origin)
			if tc.authorized {
				req.Header.Set("Authorization", "Bearer "+a.token)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != tc.code {
				t.Fatalf("HTTP %d, ожидали %d", res.Code, tc.code)
			}
			if strings.Contains(res.Body.String(), a.token) || res.Header().Get("Cache-Control") != "no-store" || res.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("Нарушена изоляция интерфейса")
			}
		})
	}
	second, err := control.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	st := second.Read()
	if st.Config.Theme != "dark" || st.Config.Address != "tz1burnburnburnburnburnburnburjAYjjX" || st.Config.Consent {
		t.Fatal("Ошибка сохранения профиля")
	}
	f, err := os.Stat(filepath.Join(dir, "config.json"))
	if err != nil || f.Mode().Perm() != 0600 {
		t.Fatal("Нет изоляции настроек")
	}
}
