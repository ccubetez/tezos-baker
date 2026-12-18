package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/install"
	"baker/internal/octez"
)

// Включается только с проверенным ранее локальным файлом и его заголовком.
// Для повторного открытия профиля в приложении укажите BAKER_TEST_PROFILE_PARENT.
func TestRealSnapshotRestart(t *testing.T) {
	file := os.Getenv("BAKER_TEST_SNAPSHOT_FILE")
	if file == "" {
		t.Skip("Укажите BAKER_TEST_SNAPSHOT_FILE и BAKER_TEST_BIN")
	}
	if !freePort(rpcPort) {
		t.Fatal("Локальный RPC занят")
	}
	var meta struct {
		Header struct {
			Chain string `json:"chain_name"`
			Hash  string `json:"block_hash"`
			Level int64  `json:"level"`
			Mode  string `json:"mode"`
		} `json:"snapshot_header"`
	}
	data, err := os.ReadFile(file + ".json")
	h := &meta.Header
	if err != nil || json.Unmarshal(data, &meta) != nil || h.Level <= 0 || h.Hash == "" || h.Mode != "rolling" || h.Chain != "TEZOS_SHADOWNET_2025-08-07T20:00:00Z" {
		t.Fatal("Отсутствует проверенный заголовок Shadownet")
	}
	fi, err := os.Lstat(file)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 {
		t.Fatal("Снимок не найден")
	}
	if bin := os.Getenv("BAKER_TEST_BIN"); bin != "" {
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	base := t.TempDir()
	if parent := os.Getenv("BAKER_TEST_PROFILE_PARENT"); parent != "" {
		if !filepath.IsAbs(parent) {
			t.Fatal("Нужен абсолютный путь")
		}
		base, err = os.MkdirTemp(parent, "snapshot-profile-")
		if err != nil {
			t.Fatal(err)
		}
		t.Log("Сохранённый профиль, XDG_CONFIG_HOME =", base)
	}
	home := filepath.Join(base, "TezosBaker")
	open := func() *Controller {
		t.Helper()
		c, e := New(home)
		if e != nil {
			t.Fatal(e)
		}
		if c.exe == "" {
			c.Close()
			t.Fatal("Не найден настоящий Octez")
		}
		return c
	}
	c := open()
	defer func() { c.Close() }()
	if err := c.Do("policy", "off"); err != nil {
		t.Fatal(err)
	}
	plan := install.Plan{Title: "Проверенный локальный снимок Shadownet", Size: fi.Size(), Hash: h.Hash}
	c.plan = plan
	c.s.Offer = &Offer{Kind: "planSnapshot", Hash: plan.Hash, Size: plan.Size, Title: plan.Title}
	c.fetchSnapshot = func(ctx context.Context, p install.Plan, dst string, progress func(int64)) error {
		if p != plan {
			return errors.New("изменился план импорта")
		}
		if err := os.Link(file, dst); err != nil {
			src, err := os.Open(file)
			if err != nil {
				return err
			}
			defer src.Close()
			out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, src)
			if e := errors.Join(err, out.Close()); e != nil {
				return e
			}
		}
		progress(p.Size)
		return ctx.Err()
	}
	if err := c.Do("confirm", "planSnapshot"); err != nil {
		t.Fatal(err)
	}
	var selected string
	for attempt := 1; attempt <= 2; attempt++ {
		deadline := time.Now().Add(8 * time.Minute)
		last := ""
		for {
			s := c.Read()
			if s.Phase != last {
				t.Log(attempt, s.Phase, s.Step, s.Problem)
				last = s.Phase
			}
			if s.Problem != "" || s.Phase == "idle" || time.Now().After(deadline) {
				t.Fatalf("нет запуска после импорта: %+v", s.Events)
			}
			if s.Node.Level >= h.Level && s.Node.ChainID == octez.ChainID {
				if s.Config.NodeFolder == "" || s.Config.NodeFolder == "node" || s.Fresh || !octez.ValidNodeFolder(s.Config.NodeFolder) {
					t.Fatal("неверная папка")
				}
				if selected != "" && selected != s.Config.NodeFolder {
					t.Fatal("смена папки при повторном запуске")
				}
				selected = s.Config.NodeFolder
				t.Logf("RPC %s, уровень %d, пиров %d, каталог %s", s.Node.ChainID, s.Node.Level, s.Node.Peers, selected)
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if err := c.Do("stop", ""); err != nil {
			t.Fatal(err)
		}
		deadline = time.Now().Add(60 * time.Second)
		for c.Read().Phase != "idle" && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}
		if s := c.Read(); s.Phase != "idle" || s.Config.Resume || s.Problem != "" || !freePort(rpcPort) {
			t.Fatalf("ошибка остановки %+v", s.Events)
		}
		if attempt == 1 {
			c.Close()
			c = open()
			if c.Read().Config.NodeFolder != selected {
				t.Fatal("потеря сохранённой папки после перезапуска")
			}
			if err := c.Do("start", ""); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestNodeDir(t *testing.T) {
	for _, name := range []string{"", "node", "node-snapshot-23"} {
		cfg := Config{Root: t.TempDir(), NodeFolder: name}
		want := name
		if want == "" {
			want = "node"
		}
		if got := nodeDir(cfg); got != filepath.Join(cfg.Root, want) {
			t.Fatalf("неверная папка: %q", got)
		}
	}
	for _, name := range []string{"../node", "/", "other", "node-snapshot-7/.."} {
		if nodeDir(Config{Root: t.TempDir(), NodeFolder: name}) != "" {
			t.Fatal(name)
		}
	}
}

func TestSnapshotStageReplacement(t *testing.T) {
	root := t.TempDir()
	parent, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	s, err := stageFolder(parent, ".download-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(s.path, filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.path, 0700); err != nil {
		t.Fatal(err)
	}
	if s.current() {
		t.Fatal("не обнаружена подмена папки")
	}
	s.remove()
	if _, err := os.Lstat(s.path); err != nil {
		t.Fatal("удалена чужая папка")
	}
}

func TestSnapshotExistingProfile(t *testing.T) {
	for _, mode := range []string{"success", "repeat", "cancel-download", "cancel-import", "download-failed", "import-failed", "missing-store", "symlink", "save-failed"} {
		t.Run(mode, func(t *testing.T) {
			c := testController(t)
			root := c.s.Config.Root
			if mode == "repeat" {
				c.s.Config.NodeFolder = "node-snapshot-123"
			}
			old := nodeDir(c.s.Config)
			if err := os.MkdirAll(filepath.Join(old, "store"), 0700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(old, "store", "check")
			if err := os.WriteFile(marker, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			keep := filepath.Join(root, "rolling.snapshot")
			if err := os.WriteFile(keep, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := c.Do("policy", "off"); err != nil {
				t.Fatal(err)
			}
			script := `#!/bin/sh
set -eu
case "$1" in
config) printf '{"network":"shadownet","data-dir":"%s"}' "$PWD" >config.json ;;
snapshot)
 test "$2" = import
 test -s "$3"
 test "$4" = --block
 mkdir context
 case "$BAKER_SNAPSHOT_TEST" in
  cancel-import) : >importing; exec sleep 5 ;;
  import-failed) exit 3 ;;
  missing-store) exit 0 ;;
  symlink) ln -s ../node/store store ;;
  *) mkdir store ;;
 esac ;;
*) exit 12 ;;
esac
`
			t.Setenv("BAKER_SNAPSHOT_TEST", mode)
			if err := os.WriteFile(c.exe, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			plan := install.Plan{Hash: octez.Genesis, Size: 5}
			c.fetchSnapshot = func(_ context.Context, p install.Plan, path string, _ func(int64)) error {
				if p != plan || filepath.Dir(filepath.Dir(path)) != root || !strings.HasPrefix(filepath.Base(filepath.Dir(path)), ".download-") {
					t.Fatal("снимок вне временной папки")
				}
				if err := os.WriteFile(path, []byte("local"), 0600); err != nil {
					return err
				}
				if mode == "cancel-download" {
					cancel()
					return context.Canceled
				}
				if mode == "download-failed" {
					return errors.New("download failed")
				}
				return nil
			}
			if mode == "save-failed" {
				c.home = filepath.Join(c.home, "no-dir")
			}
			if mode == "cancel-import" {
				go func() {
					for ctx.Err() == nil {
						if found, _ := filepath.Glob(filepath.Join(root, "node-snapshot-*", "importing")); len(found) > 0 {
							cancel()
							return
						}
						time.Sleep(10 * time.Millisecond)
					}
				}()
			}
			c.s.Metrics.NodeBytes = 255
			err := c.importSnapshot(ctx, c.exe, root, plan, nil)
			success := mode == "success" || mode == "repeat"
			if (err == nil) != (success || mode == "cancel-download" || mode == "cancel-import") {
				t.Fatalf("неожиданный результат %v", err)
			}
			for _, path := range []string{marker, keep} {
				if b, err := os.ReadFile(path); err != nil || string(b) != "original" {
					t.Fatal("повреждены прежние данные")
				}
			}
			cfg := c.Read().Config
			if success {
				if nodeDir(cfg) == old || cfg.NodeFolder == "" || !octez.ValidNodeFolder(cfg.NodeFolder) || c.s.Metrics.NodeBytes != -1 {
					t.Fatal("смена папки не подтверждена")
				}
				if info, e := os.Lstat(nodeDir(cfg)); e != nil || !privateFolder(info) {
					t.Fatal("небезопасная папка")
				}
				var saved Config
				if b, err := os.ReadFile(filepath.Join(c.home, "config.json")); err != nil || json.Unmarshal(b, &saved) != nil || saved.NodeFolder != cfg.NodeFolder {
					t.Fatal("настройки не сохранены")
				}
			} else if nodeDir(cfg) != old || c.s.Metrics.NodeBytes != 255 {
				t.Fatal("преждевременная смена папки")
			}
			files, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range files {
				if entry.Name() != filepath.Base(old) && entry.Name() != "rolling.snapshot" && entry.Name() != cfg.NodeFolder {
					t.Errorf("после импорта осталась %q", entry.Name())
				}
			}
		})
	}
}
