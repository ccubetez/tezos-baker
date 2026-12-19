package power

import (
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEntryEscaping(t *testing.T) {
	exe := "/Applications/A & B <test> \"%U\" $0"
	mac, err := loginEntry("darwin", exe)
	if err != nil {
		t.Fatal(err)
	}
	var plist struct {
		Args []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal([]byte(mac), &plist); err != nil || len(plist.Args) != 3 || plist.Args[0] != exe || plist.Args[1] != "--background" || plist.Args[2] != "--login" {
		t.Fatalf("bad plist %v %q", err, plist.Args)
	}
	entry, err := loginEntry("linux", exe)
	if err != nil || !strings.Contains(entry, `Exec="/Applications/A & B <test> \\"%%U\\" \\$0" --background --login`) {
		t.Fatalf("bad XDG entry %v %q", err, entry)
	}
	for _, bad := range []string{"relative", "/tmp/baker\nExec=unexpected", "/tmp/\x00"} {
		if _, err := loginEntry("linux", bad); err == nil {
			t.Fatal("accepted invalid path")
		}
	}
}

func TestLoginFileOwnership(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	target := filepath.Join(home, "autostart", "tezos-baker-desktop.desktop")
	if runtime.GOOS == "darwin" {
		target = filepath.Join(home, "Library", "LaunchAgents", "org.tezosbaker.desktop.plist")
	}
	if err := SetLogin(false, ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := SetLogin(true, "/Applications/Baker Test"); err != nil {
			t.Fatal(err)
		}
	}
	if !LoginEnabled() {
		t.Fatal("missing global login setting")
	}
	if data, err := os.ReadFile(target); err != nil || !strings.Contains(string(data), "--background") {
		t.Fatalf("no login entry: %v", err)
	}
	if runtime.GOOS == "linux" {
		if validator, err := exec.LookPath("desktop-file-validate"); err == nil {
			if out, err := exec.Command(validator, target).CombinedOutput(); err != nil {
				t.Fatalf("XDG: %v %s", err, out)
			}
		}
	}
	if err := SetLogin(false, ""); err != nil {
		t.Fatal(err)
	}
	if LoginEnabled() {
		t.Fatal("removed login entry still enabled")
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("entry not removed: %v", err)
	}
	if err := os.WriteFile(target, []byte("unmanaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if SetLogin(false, "") == nil || SetLogin(true, "/Applications/Baker") == nil {
		t.Fatal("modified an unmanaged entry")
	}
}
