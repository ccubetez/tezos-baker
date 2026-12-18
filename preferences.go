package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"baker/internal/chain"
	"baker/internal/control"
	"baker/internal/platform"
)

type preferences struct {
	Network, Language string
	fromLocale        bool // Пока язык только предложен системой. В JSON этот флаг не записывается.
}

var restart = errors.New("profile changed")

func loadPreferences(home string) (preferences, error) {
	lang := "ru"
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		locale := strings.ToLower(os.Getenv(key))
		if locale != "" {
			if len(locale) >= 2 && control.ValidLanguage(locale[:2]) {
				lang = locale[:2]
			}
			break
		}
	}
	p := preferences{Network: "shadownet", Language: lang, fromLocale: true}
	data, e := os.ReadFile(filepath.Join(home, "preferences.json"))
	if os.IsNotExist(e) {
		return p, nil
	}
	p = preferences{}
	if e != nil || json.Unmarshal(data, &p) != nil || !control.ValidLanguage(p.Language) {
		return p, errors.New("Invalid Tezos Baker preferences")
	}
	_, e = chain.Lookup(p.Network)
	return p, e
}

// Не прерываем настройку при обновлении профиля без preferences.json.
func (a *app) initLanguage(p preferences) {
	a.ctrl.SetLanguage(p.Language)
	a.languageRequired = p.fromLocale && a.ctrl.Read().Config.Wizard == "welcome"
}

// Совместимость с 0.1.7. Данные и журнал подписи для Mainnet в отдельном профиле.
func profileDir(base, name string) (string, error) {
	if _, err := chain.Lookup(name); err != nil {
		return "", err
	}
	if name == "shadownet" {
		return base, nil
	}
	parent := filepath.Join(base, "profiles")
	if err := platform.PrivateDir(parent); err != nil {
		return "", err
	}
	home := filepath.Join(parent, name)
	return home, platform.PrivateDir(home)
}

func (a *app) preference(cmd, value string) error {
	a.settings.Lock()
	defer a.settings.Unlock()
	if a.home == "" || a.reopen == nil || a.switched.Load() {
		return errors.New("Проверьте выбранный профиль сети")
	}
	p := preferences{Network: chain.Current().Name, Language: a.ctrl.Read().Language}
	if cmd == "language" {
		if !control.ValidLanguage(value) {
			return errors.New("Неизвестный язык")
		}
		p.Language = value
		if err := platform.Store(a.home, "preferences.json", p); err != nil {
			return err
		}
		a.ctrl.SetLanguage(value)
		a.languageRequired = false
		a.window.UpdateLanguage(value)
		return nil
	}
	if p.Network == value {
		return nil
	}
	if _, err := chain.Lookup(value); err != nil {
		return err
	}
	p.Network = value
	if err := a.ctrl.SwitchProfile(func() error {
		target, e := profileDir(a.home, value)
		if e != nil {
			return e
		}
		// До фиксации выбора отклоняем несовместимый или повреждённый профиль.
		if e = control.ValidateProfile(target, value); e != nil {
			return e
		}
		return platform.Store(a.home, "preferences.json", p)
	}); err != nil {
		return err
	}
	a.switched.Store(true)
	a.wallet.close()
	time.AfterFunc(300*time.Millisecond, a.reopen)
	return nil
}
