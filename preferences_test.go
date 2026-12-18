package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/chain"
	"baker/internal/control"
	"baker/internal/desktop"
	"baker/internal/octez"
	"baker/internal/platform"
)

func TestPreferencesLocales(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct{ all, messages, lang, want string }{
		{"", "", "", "ru"},
		{"", "", "JA_JP.UTF-8", "ja"},
		{"", "es_MX.UTF-8", "ja_JP", "es"},
		{"fr_FR.UTF-8", "en_US", "ru_RU", "fr"},
		{"en_GB", "", "", "en"},
		{"ru_RU", "", "", "ru"},
		{"de_DE", "ja_JP", "", "ru"},
	} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.messages)
		t.Setenv("LANG", tc.lang)
		if p, err := loadPreferences(home); err != nil || p != (preferences{Network: "shadownet", Language: tc.want, fromLocale: true}) {
			t.Fatalf("locale %+v: %+v, %v", tc, p, err)
		}
	}
	for _, data := range []string{
		`{"Network":"../mainnet","Language":"en"}`,
		`{"Network":"mainnet","Language":"unknown"}`,
		`{"Network":"sandbox","Language":"ja"}`,
		`{"Network":"mainnet"`,
	} {
		if err := os.WriteFile(filepath.Join(home, "preferences.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadPreferences(home); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestPreferencesIsolatedProfiles(t *testing.T) {
	base := t.TempDir()
	if home, err := profileDir(base, "shadownet"); err != nil || home != base {
		t.Fatal("old profile moved", home, err)
	}
	if _, err := profileDir(base, "../mainnet"); err == nil {
		t.Fatal("unknown network accepted")
	}
	home, err := profileDir(base, "mainnet")
	if err != nil || home != filepath.Join(base, "profiles", "mainnet") {
		t.Fatal(home, err)
	}
	for _, dir := range []string{home, filepath.Dir(home)} {
		if s, err := os.Lstat(dir); err != nil || !s.IsDir() || s.Mode().Perm() != 0700 {
			t.Fatal("unsafe profile", dir, err)
		}
	}
	other := t.TempDir()
	if err := os.Symlink(home, filepath.Join(other, "profiles")); err != nil {
		t.Fatal(err)
	}
	if _, err := profileDir(other, "mainnet"); err == nil {
		t.Fatal("followed shared profile symlink")
	}
}

func TestFirstLanguageChoice(t *testing.T) {
	t.Setenv("LC_ALL", "es_MX.UTF-8")
	defer desktop.SetLanguage("ru")
	home := filepath.Join(t.TempDir(), "TezosBaker")
	start := func() *app {
		t.Helper()
		prefs, err := loadPreferences(home)
		if err != nil {
			t.Fatal(err)
		}
		c, err := control.New(home)
		if err != nil {
			t.Fatal(err)
		}
		a := &app{ctrl: c, home: home, origin: "http://127.0.0.1:18800", token: "fixture", reopen: func() {}}
		a.initLanguage(prefs)
		return a
	}
	check := func(a *app, choice string, code int, language string, required bool) {
		t.Helper()
		req := httptest.NewRequest("GET", a.origin+"/api/state", nil)
		if choice != "" {
			body := fmt.Sprintf(`{"Cmd":"language","Value":%q}`, choice)
			req = httptest.NewRequest("POST", a.origin+"/api/action", strings.NewReader(body))
		}
		req.Header.Set("Authorization", "Bearer "+a.token)
		req.Header.Set("Origin", a.origin)
		res := httptest.NewRecorder()
		a.handler().ServeHTTP(res, req)
		if res.Code != code {
			t.Fatalf("language %q: HTTP %d, want %d", choice, res.Code, code)
		}
		if code != 200 {
			return
		}
		var got struct {
			Language         string
			LanguageRequired *bool
		}
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || got.Language != language || got.LanguageRequired == nil || *got.LanguageRequired != required {
			t.Fatalf("language %q: expected %q, required=%v, got %+v, error %v", choice, language, required, got, err)
		}
	}
	a := start()
	check(a, "", 200, "es", true)
	check(a, "unknown", 409, "", false)
	check(a, "", 200, "es", true)
	// Каталог на месте файла воспроизводит отказ записи даже при запуске от root.
	path := filepath.Join(home, "preferences.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	check(a, "ja", 409, "", false)
	check(a, "", 200, "es", true)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(a, "es", 200, "es", false)
	check(a, "", 200, "es", false)
	check(a, "ja", 200, "ja", false)
	a.ctrl.Close()
	restarted := start()
	check(restarted, "", 200, "ja", false)
	if err := restarted.ctrl.Do("wizard", "new"); err != nil {
		t.Fatal(err)
	}
	restarted.ctrl.Close()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	legacy := start()
	defer legacy.ctrl.Close()
	check(legacy, "", 200, "es", false)
	if err := legacy.ctrl.Do("wizard", "welcome"); err != nil {
		t.Fatal(err)
	}
	check(legacy, "", 200, "es", false)
}

func TestPreferencesNetworkAndLanguage(t *testing.T) {
	home := filepath.Join(t.TempDir(), "TezosBaker")
	c, err := control.New(home)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	defer desktop.SetLanguage("ru")
	reopened := make(chan struct{}, 1)
	a := app{ctrl: c, home: home, origin: "http://127.0.0.1:18800", token: "fixture", reopen: func() { reopened <- struct{}{} }}
	handler := a.handler()
	action := func(cmd, value string, want int) {
		t.Helper()
		payload := fmt.Sprintf(`{"Cmd":%q,"Value":%q}`, cmd, value)
		req := httptest.NewRequest("POST", a.origin+"/api/action", strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+a.token)
		req.Header.Set("Origin", a.origin)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s: HTTP %d, want %d", payload, res.Code, want)
		}
	}
	for _, lang := range []string{"ru", "en", "es", "fr", "ja"} {
		action("language", lang, 200)
		p, err := loadPreferences(home)
		if err != nil || p != (preferences{Network: "shadownet", Language: lang}) || c.Read().Language != lang {
			t.Fatal(lang, p, err)
		}
	}
	action("language", "zh", 409)
	action("network", "Mainnet", 409)
	action("network", "shadownet", 200)
	target, err := profileDir(home, "mainnet")
	if err != nil {
		t.Fatal(err)
	}
	if err := platform.Store(target, "config.json", c.Read().Config); err != nil {
		t.Fatal(err)
	}
	action("network", "mainnet", 409)
	if p, err := loadPreferences(home); err != nil || p != (preferences{Network: "shadownet", Language: "ja"}) || a.switched.Load() {
		t.Fatal("invalid destination changed preferences", p, err)
	}
	if err := os.Remove(filepath.Join(target, "config.json")); err != nil {
		t.Fatal(err)
	}
	action("network", "mainnet", 200)
	if p, err := loadPreferences(home); err != nil || p != (preferences{Network: "mainnet", Language: "ja"}) {
		t.Fatal(p, err)
	}
	if stat, err := os.Stat(filepath.Join(home, "preferences.json")); err != nil || stat.Mode().Perm() != 0600 {
		t.Fatal("unsafe preferences", err)
	}
	if !a.switched.Load() || !a.wallet.closed || chain.Current().Name != "shadownet" || c.Read().NetworkName != "shadownet" {
		t.Fatal("network changed inside current process")
	}
	action("language", "ru", 409)
	action("network", "shadownet", 409)
	action("wizard", "new", 409)
	select {
	case <-reopened:
	case <-time.After(3 * time.Second):
		t.Fatal("restart not requested")
	}
}

// A second process consumes the saved Mainnet preference. No node is started.
func TestPreferencesReturnToShadownet(t *testing.T) {
	if os.Getenv("BAKER_TEST_PROFILE_MAINNET") != "1" {
		child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPreferencesReturnToShadownet$")
		child.Env = append(os.Environ(), "BAKER_TEST_PROFILE_MAINNET=1")
		if out, err := child.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	base := t.TempDir()
	legacy := map[string]any{"Address": "tz1burnburnburnburnburnburnburjAYjjX", "Root": filepath.Join(base, "shadownet"), "NodeFolder": "node-snapshot-23"}
	if err := platform.Store(base, "config.json", legacy); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(base, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := platform.Store(base, "preferences.json", preferences{Network: "mainnet", Language: "fr"}); err != nil {
		t.Fatal(err)
	}
	p, err := loadPreferences(base)
	if err != nil || octez.SelectNetwork(p.Network) != nil {
		t.Fatal(p, err)
	}
	profile, err := profileDir(base, p.Network)
	if err != nil {
		t.Fatal(err)
	}
	c, err := control.New(profile)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetLanguage(p.Language)
	state := c.Read()
	if state.NetworkID != "NetXdQprcVkpaWU" || state.Config.Network != "mainnet" || state.Config.Wizard != "welcome" || state.Config.Address != "" || state.Config.NodeFolder != "" || state.Config.Root != filepath.Join(profile, "mainnet") {
		t.Fatal("Mainnet used old node or delegate", state.Config)
	}
	if err := c.Do("wizard", "existing"); err != nil {
		t.Fatal(err)
	}
	reopen := make(chan struct{}, 1)
	a := app{ctrl: c, home: base, reopen: func() { reopen <- struct{}{} }}
	if err := a.preference("network", "shadownet"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-reopen:
	case <-time.After(3 * time.Second):
		t.Fatal("restart not requested")
	}
	after, err := os.ReadFile(filepath.Join(base, "config.json"))
	if err != nil || string(before) != string(after) {
		t.Fatal("0.1.7 profile overwritten", err)
	}
	if p, err := loadPreferences(base); err != nil || p != (preferences{Network: "shadownet", Language: "fr"}) {
		t.Fatal(p, err)
	}
	if err := control.ValidateProfile(profile, "mainnet"); err != nil {
		t.Fatal(err)
	}
}
