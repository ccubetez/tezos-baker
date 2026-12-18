package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func fakePrefix(t *testing.T, script string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(root, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	body := "#!/bin/sh\nroot=$(dirname \"$(dirname \"$0\")\")\n" + script + "\n"
	if err = os.WriteFile(filepath.Join(root, "bin", "brew"), []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
	return root
}

func setupLibraries(t *testing.T, root string, skip ...string) {
	t.Helper()
	for _, dep := range dependencies {
		dir := filepath.Join(root, "opt", dep.name, "lib")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for _, lib := range dep.libraries {
			if slices.Contains(skip, lib) {
				continue
			}
			if err := os.WriteFile(filepath.Join(dir, lib), []byte("test"), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestMacLibraries(t *testing.T) {
	if brewPrefix("darwin", "arm64") != "/opt/homebrew" || brewPrefix("darwin", "amd64") != "/usr/local" || brewPrefix("linux", "arm64") != "" || brewPrefix("darwin", "386") != "" {
		t.Fatal("incorrect Homebrew prefix")
	}
	if runtime.GOOS == "linux" {
		if req := MacRequirements(true); req.Brew || req.Missing != nil {
			t.Fatal(req)
		}
		if InstallMissing(context.Background(), false, []string{"gmp"}) == nil {
			t.Fatal("unsupported OS")
		}
	}
	prefix := fakePrefix(t, "exit 1")
	if got := missingLibraries(prefix, true); !slices.Equal(got, []string{"gmp", "libev", "openssl@3", "zstd", "hidapi"}) {
		t.Fatal(got)
	}
	setupLibraries(t, prefix, "libgmpxx.4.dylib", "libcrypto.3.dylib", "libhidapi.0.dylib")
	if got := missingLibraries(prefix, false); !slices.Equal(got, []string{"gmp", "openssl@3"}) {
		t.Fatal(got)
	}
	if got := missingLibraries(prefix, true); !slices.Equal(got, []string{"gmp", "openssl@3", "hidapi"}) {
		t.Fatal(got)
	}
}

func TestHomebrewPath(t *testing.T) {
	prefix := fakePrefix(t, "exit 1")
	if brewExecutable(prefix) == "" {
		t.Fatal("missing fake brew")
	}
	exe := filepath.Join(prefix, "bin", "brew")
	if err := os.Chmod(exe, 0777); err != nil {
		t.Fatal(err)
	}
	if brewExecutable(prefix) != "" {
		t.Fatal("world-writable binary accepted")
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/bin/sh", exe); err != nil {
		t.Fatal(err)
	}
	if brewExecutable(prefix) != "" {
		t.Fatal("arbitrary symlink accepted")
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prefix, "Homebrew", "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prefix, "Homebrew", "bin", "brew"), []byte("test"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../Homebrew/bin/brew", exe); err != nil {
		t.Fatal(err)
	}
	if brewExecutable(prefix) == "" {
		t.Fatal("standard Intel symlink rejected")
	}
}

func TestBrewApproval(t *testing.T) {
	prefix := fakePrefix(t, `echo ran > "$root/called"`)
	setupLibraries(t, prefix, "libgmp.10.dylib", "libssl.3.dylib", "libhidapi.0.dylib")
	for _, bad := range [][]string{nil, {"gmp"}, {"openssl@3", "gmp"}, {"gmp", "openssl@3", "hidapi"}, {"gmp", "gmp", "openssl@3"}, {"gmp; echo x", "openssl@3"}, {"gmp", "--verbose"}} {
		if installMissing(context.Background(), prefix, false, bad) == nil {
			t.Fatalf("invalid consent %q", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(prefix, "called")); !os.IsNotExist(err) {
		t.Fatal("executed brew with changed or unapproved list")
	}
}

func TestBrewIsolatedInstall(t *testing.T) {
	t.Setenv("HOMEBREW_BREW_GIT_REMOTE", "https://invalid.invalid")
	t.Setenv("BASH_ENV", "ignored")
	t.Setenv("SECRET_TOKEN", "unused")
	t.Setenv("HOMEBREW_API_DOMAIN", "ignored")
	prefix := fakePrefix(t, `set -eu
[ "$#" = 4 ] && [ "$1" = install ] && [ "$2" = --formula ] && [ "$3" = gmp ] && [ "$4" = openssl@3 ] || exit 91
[ -z "${HOMEBREW_BREW_GIT_REMOTE-}${HOMEBREW_API_DOMAIN-}${SECRET_TOKEN-}${BASH_ENV-}" ] || exit 92
[ "$HOMEBREW_NO_SUDO$HOMEBREW_NO_INSTALL_CLEANUP$HOMEBREW_NO_AUTO_UPDATE$HOMEBREW_NO_ANALYTICS" = 1111 ] || exit 93
echo "$HOME" > "$root/home"
touch "$root/opt/gmp/lib/libgmpxx.4.dylib" "$root/opt/openssl@3/lib/libssl.3.dylib"`)
	setupLibraries(t, prefix, "libgmpxx.4.dylib", "libssl.3.dylib", "libhidapi.0.dylib")
	if err := installMissing(context.Background(), prefix, false, []string{"gmp", "openssl@3"}); err != nil {
		t.Fatal(err)
	}
	home, err := os.ReadFile(filepath.Join(prefix, "home"))
	if err != nil {
		t.Fatal(err)
	}
	tmp := strings.TrimSpace(string(home))
	if tmp == "" || tmp == os.Getenv("HOME") {
		t.Fatal("unexpected home")
	}
	if _, err = os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("temporary profile left on disk")
	}
	if !slices.Equal(missingLibraries(prefix, true), []string{"hidapi"}) {
		t.Fatal("wrong libraries")
	}
}

func TestBrewErrors(t *testing.T) {
	for _, tc := range []struct{ script, want string }{
		{"echo private-data >&2; exit 42", "42"},
		{"echo private-data; exit 0", "gmp"},
	} {
		prefix := fakePrefix(t, tc.script)
		setupLibraries(t, prefix, "libgmpxx.4.dylib")
		err := installMissing(context.Background(), prefix, false, []string{"gmp"})
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-data") {
			t.Fatalf("unexpected error %v", err)
		}
	}
}

func TestBrewCancelGroup(t *testing.T) {
	prefix := fakePrefix(t, `trap 'exit 0' INT
/bin/sh -c 'trap "echo stopped > \"$1/stopped\"; exit 0" INT; echo ready > "$1/ready"; while :; do sleep 0.1; done' child "$root"`)
	setupLibraries(t, prefix, "libgmp.10.dylib")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- installMissing(ctx, prefix, false, []string{"gmp"}) }()
	for i := 0; i < 200; i++ {
		if _, err := os.Stat(filepath.Join(prefix, "ready")); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected cancellation %v", err)
	}
	if _, err := os.Stat(filepath.Join(prefix, "stopped")); err != nil {
		t.Fatal("child did not receive group interrupt")
	}
}
