package install

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeBin(t *testing.T, dir, body string, full bool) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "share", "zcash-params"), 0700); err != nil {
		t.Fatal(err)
	}
	names := []string{"octez-node", "share/zcash-params/sapling-spend.params", "share/zcash-params/sapling-output.params"}
	if full {
		names = append(names, services...)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func upgradeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	fakeBin(t, filepath.Join(home, "bin"), "old", false)
	return home
}

func checkContents(t *testing.T, file, want string) {
	t.Helper()
	got, err := os.ReadFile(file)
	if err != nil || string(got) != want {
		t.Fatalf("%s: %q, %v", file, got, err)
	}
}

func noStage(t *testing.T, home string) {
	t.Helper()
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".octez-update-") {
			t.Fatal(e.Name())
		}
	}
}

func TestUpgradeAndRotate(t *testing.T) {
	for _, initial := range []string{"node", "partial", "all"} {
		t.Run(initial, func(t *testing.T) {
			home := upgradeHome(t)
			bin, backup := filepath.Join(home, "bin"), filepath.Join(home, "bin.previous")
			if initial == "partial" {
				if err := os.WriteFile(filepath.Join(bin, "octez-signer"), []byte("damaged"), 0600); err != nil {
					t.Fatal(err)
				}
			} else if initial == "all" {
				fakeBin(t, bin, "old", true)
			}
			full := initial != "node"
			if actual, err := ManagedBin(home); err != nil || actual != full {
				t.Fatalf("managed: %t, %v", actual, err)
			}
			before := "old"
			for _, after := range []string{"first", "second", "third"} {
				checked := 0
				err := upgrade(t.Context(), home, false, func(dir string, all bool) error {
					if all != full || filepath.Dir(dir) != home || dir == bin {
						t.Fatalf("stage %q, services %t", dir, all)
					}
					fakeBin(t, dir, after, all)
					checkContents(t, filepath.Join(bin, "octez-node"), before)
					return nil
				}, func(dir string, all bool) error {
					checked++
					checkContents(t, filepath.Join(dir, "octez-node"), after)
					return nil
				})
				if err != nil || checked != 2 {
					t.Fatalf("upgrade %s (%d): %v", after, checked, err)
				}
				checkContents(t, filepath.Join(bin, "octez-node"), after)
				if full {
					for _, name := range services {
						checkContents(t, filepath.Join(bin, name), after)
					}
				}
				checkContents(t, filepath.Join(backup, "octez-node"), before)
				if initial == "partial" && before == "old" {
					checkContents(t, filepath.Join(backup, "octez-signer"), "damaged")
				}
				noStage(t, home)
				before = after
			}
		})
	}
}

func TestUpgradeRollback(t *testing.T) {
	for _, test := range []string{"download", "incomplete", "corrupt", "cancel", "activate", "late-cancel", "changed"} {
		t.Run(test, func(t *testing.T) {
			home := upgradeHome(t)
			bin, backup := filepath.Join(home, "bin"), filepath.Join(home, "bin.previous")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if err := upgrade(ctx, home, true, func(dir string, all bool) error {
				fakeBin(t, dir, "current", all)
				return nil
			}, func(string, bool) error { return nil }); err != nil {
				t.Fatal(err)
			}
			failed := errors.New("test failure")
			err := upgrade(ctx, home, true, func(dir string, all bool) error {
				fakeBin(t, dir, "bad", all)
				switch test {
				case "download":
					return failed
				case "incomplete":
					return os.Remove(filepath.Join(dir, "octez-client"))
				case "changed":
					return os.WriteFile(filepath.Join(bin, "mine"), []byte("keep"), 0600)
				case "cancel":
					cancel()
				}
				return nil
			}, func(dir string, all bool) error {
				if test == "corrupt" || test == "activate" && dir == bin {
					return failed
				}
				if test == "late-cancel" && dir == bin {
					cancel()
				}
				return nil
			})
			if err == nil || strings.Contains(test, "cancel") && !errors.Is(err, context.Canceled) {
				t.Fatalf("wrong result: %v", err)
			}
			checkContents(t, filepath.Join(bin, "octez-node"), "current")
			checkContents(t, filepath.Join(bin, "octez-signer"), "current")
			checkContents(t, filepath.Join(backup, "octez-node"), "old")
			if test == "changed" {
				checkContents(t, filepath.Join(bin, "mine"), "keep")
			}
			noStage(t, home)
		})
	}
}

func TestUpgradeRejectsForeignFiles(t *testing.T) {
	replaceTransport(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("неожиданный сетевой запрос")
		return nil, errors.New("network")
	})
	for _, test := range []string{"bin", "params", "symlink", "hardlink", "unknown", "backup", "backup-dir", "changed-backup", "writable"} {
		t.Run(test, func(t *testing.T) {
			home := upgradeHome(t)
			bin := filepath.Join(home, "bin")
			foreign := filepath.Join(home, "personal")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(os.WriteFile(foreign, []byte("keep"), 0600))
			switch test {
			case "bin", "params":
				target := bin
				if test == "params" {
					target = filepath.Join(bin, "share", "zcash-params")
				}
				must(os.Rename(target, target+".orig"))
				must(os.Symlink(target+".orig", target))
			case "symlink":
				must(os.Symlink(foreign, filepath.Join(bin, "octez-client")))
			case "hardlink":
				must(os.Link(foreign, filepath.Join(bin, "octez-signer")))
			case "unknown":
				must(os.WriteFile(filepath.Join(bin, "notes.txt"), []byte("private"), 0600))
			case "writable":
				must(os.Chmod(bin, 0777))
			case "backup":
				must(os.Symlink(foreign, filepath.Join(home, "bin.previous")))
			case "backup-dir":
				fakeBin(t, filepath.Join(home, "bin.previous"), "third-party", true)
			case "changed-backup":
				must(upgrade(t.Context(), home, false, func(dir string, _ bool) error {
					fakeBin(t, dir, "new", false)
					return nil
				}, func(string, bool) error { return nil }))
				must(os.WriteFile(filepath.Join(home, "bin.previous", "octez-node"), []byte("third-party"), 0700))
			}
			if _, err := ManagedBin(home); !errors.Is(err, ErrUnsafeBin) {
				t.Fatalf("unsafe bin: %v", err)
			}
			if err := Upgrade(t.Context(), home, false, nil); !errors.Is(err, ErrUnsafeBin) {
				t.Fatalf("unsafe tree: %v", err)
			}
			checkContents(t, foreign, "keep")
			if test == "backup-dir" || test == "changed-backup" {
				checkContents(t, filepath.Join(home, "bin.previous", "octez-node"), "third-party")
			}
			noStage(t, home)
		})
	}
}

func TestUpgradeExactVersion(t *testing.T) {
	for _, bad := range []string{"-rc1", ".1", "1", "dev"} {
		if pinnedVersion.MatchString("(Octez " + OctezVersion + bad + ")") {
			t.Fatal(bad)
		}
	}
	if !pinnedVersion.MatchString("39d08eee (Octez " + OctezVersion + " (build: 0))") {
		t.Fatal("version rejected")
	}
}

func TestUpgradeFirstActivationFailure(t *testing.T) {
	home := upgradeHome(t)
	failed := errors.New("post-check")
	bin := filepath.Join(home, "bin")
	err := upgrade(t.Context(), home, false, func(stage string, full bool) error {
		fakeBin(t, stage, "new", full)
		return nil
	}, func(dir string, full bool) error {
		if dir == bin {
			return failed
		}
		return nil
	})
	if !errors.Is(err, failed) {
		t.Fatalf("post-check: %v", err)
	}
	checkContents(t, filepath.Join(bin, "octez-node"), "old")
	if _, err := os.Lstat(filepath.Join(home, "bin.previous")); !os.IsNotExist(err) {
		t.Fatal("осталась неверная резервная копия")
	}
	noStage(t, home)
}

func TestUpgradeProgramPins(t *testing.T) {
	for _, system := range []string{"darwin", "linux"} {
		for _, arch := range []string{"arm64", "amd64"} {
			for _, name := range append([]string{"octez-node"}, services...) {
				p := programPin(system, arch, name)
				if p.size == 0 || len(p.sha) != 64 || system == "darwin" && p.sha == binaries[system+"/"+arch][name].sha {
					t.Fatalf("нет данных для %s/%s/%s", system, arch, name)
				}
			}
		}
	}
	if programPin("linux", "other", "octez-node") != (pin{}) || programPin("other", "arm64", "octez-client") != (pin{}) {
		t.Fatal("неизвестная платформа")
	}
}
