//go:build linux

package vault

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Keep the real process/pipe boundary and the production Python actions, but
// replace the import with an in-memory service. Never open the user's keyring.
func fakeLinuxStore(state string) linuxStore {
	return linuxStore{"state = '" + state + "'\n" + fakeSecret + secretActions}
}

const fakeSecret = `
import os, sys
from types import SimpleNamespace as NS
assert sys.flags.isolated
assert "PYTHONPATH" not in os.environ and "G_DBUS_DEBUG" not in os.environ

class Service:
    def search_sync(self, schema, attrs, flags, cancel):
        assert schema == "org.tezosbaker.desktop.Signer"
        assert attrs == {"identity": "a" * 64}
        assert flags == 2  # ALL, without UNLOCK
        if state in ("empty", "no_default", "locked_default"):
            return []
        item = NS(get_locked=lambda: state == "locked",
                  load_secret_sync=lambda c: state != "failed_load",
                  get_secret=lambda: NS(get_text=lambda: " 日本語🔑 "),
                  set_secret_sync=lambda v,c: v,
                  delete_sync=lambda c: state != "failed_delete")
        return [item, item] if state == "duplicate" else [item]

def new_value(text, n, mime):
    assert text not in "".join(sys.argv) and text not in str(os.environ)
    assert len(text.encode()) == n == 512 and mime == "text/plain"
    return True

def collection_for_alias(service, alias, flags, cancel):
    assert alias == "default"
    return None if state == "no_default" else NS(get_locked=lambda: state == "locked_default")

Secret = NS(Schema=NS(new=lambda name,flags,attrs: name),
            SchemaFlags=NS(NONE=0), SchemaAttributeType=NS(STRING=0),
            Service=NS(get_sync=lambda flags,c: Service()),
            ServiceFlags=NS(OPEN_SESSION=2), SearchFlags=NS(ALL=2),
            Collection=NS(for_alias_sync=collection_for_alias),
            CollectionFlags=NS(NONE=0), COLLECTION_DEFAULT="default",
            Item=NS(create_sync=lambda col,s,a,label,v,flags,c: v and flags == 2),
            ItemCreateFlags=NS(REPLACE=2), Value=NS(new=new_value))
`

func TestLinuxSecretService(t *testing.T) {
	t.Setenv("G_DBUS_DEBUG", "all")
	t.Setenv("PYTHONPATH", "/unused")
	id, ctx := strings.Repeat("a", 64), t.Context()
	password := []byte(strings.Repeat("é", 256))
	for _, state := range []string{"empty", "available"} {
		store := fakeLinuxStore(state)
		if err := store.Save(ctx, id, "auto", password); err != nil {
			t.Fatalf("save (%s): %v", state, err)
		}
		if err := store.Delete(ctx, id, "auto"); err != nil {
			t.Fatalf("delete (%s): %v", state, err)
		}
	}
	if data, err := fakeLinuxStore("available").Load(ctx, id, "auto"); err != nil || !bytes.Equal(data, []byte(" 日本語🔑 ")) {
		t.Fatal("load must preserve UTF-8 bytes and whitespace")
	}
	if data, err := fakeLinuxStore("empty").Load(ctx, id, "auto"); err != ErrMissing || data != nil {
		t.Fatal("missing item must have a distinct status")
	}
}

func TestLinuxTelegram(t *testing.T) {
	helper := strings.Replace(fakeSecret, "org.tezosbaker.desktop.Signer", "org.tezosbaker.desktop.Telegram", 1)
	helper = strings.Replace(helper, "v and flags == 2", `v and flags == 2 and label == "Tezos Baker · Telegram · aaaaaaaaaaaa"`, 1)
	store := Telegram().(linuxStore)
	store.helper = strings.Replace(store.helper, secretImports, "state = 'empty'\n"+helper, 1)
	if err := store.Save(t.Context(), strings.Repeat("a", 64), "auto", bytes.Repeat([]byte("x"), 512)); err != nil {
		t.Fatal("wrong Telegram schema or label")
	}
}

func TestLinuxSecretServiceFailsClosed(t *testing.T) {
	id, ctx := strings.Repeat("a", 64), t.Context()
	for _, state := range []string{"locked", "duplicate", "no_default", "locked_default"} {
		store := fakeLinuxStore(state)
		if err := store.Save(ctx, id, "auto", bytes.Repeat([]byte("x"), 512)); err != ErrUnavailable {
			t.Errorf("save must reject %s", state)
		}
		if data, err := store.Load(ctx, id, "auto"); err != ErrUnavailable || data != nil {
			t.Errorf("load must reject %s", state)
		}
		if err := store.Delete(ctx, id, "auto"); err != ErrUnavailable {
			t.Errorf("delete must reject %s", state)
		}
	}
	if _, err := fakeLinuxStore("failed_load").Load(ctx, id, "auto"); err != ErrUnavailable {
		t.Fatal("load failed silently")
	}
	if err := fakeLinuxStore("failed_delete").Delete(ctx, id, "auto"); err != ErrUnavailable {
		t.Fatal("delete failed silently")
	}
	if _, err := fakeLinuxStore("available").Load(ctx, id, "biometric"); err != ErrUnavailable {
		t.Fatal("cannot downgrade biometric authorization")
	}
	broken := linuxStore{`print("partial output"); raise ValueError("private diagnostic")`}
	if data, err := broken.Load(ctx, id, "auto"); err != ErrUnavailable || data != nil {
		t.Fatal("a failing subprocess must not return any of its output")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := broken.Load(cancelled, id, "auto"); err != ErrCancelled {
		t.Fatal("cancelled process")
	}
}

// CI opt-in. The child gets a fresh home, runtime directory and session bus.
// Never use a bus address supplied by the caller, even when running locally.
func TestLinuxDisposableSecretService(t *testing.T) {
	if os.Getenv("TEZOS_BAKER_TEST_LIBSECRET") != "1" {
		t.Skip("set TEZOS_BAKER_TEST_LIBSECRET=1 to test with a disposable GNOME Keyring")
	}
	const startSession = `
import os, secrets, subprocess, sys, time
from gi.repository import Gio, GLib

bus = Gio.bus_get_sync(Gio.BusType.SESSION, None)
daemon = subprocess.Popen(
    ["/usr/bin/gnome-keyring-daemon", "--foreground", "--unlock", "--components=secrets"],
    stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
try:
    daemon.stdin.write(secrets.token_hex(32).encode())
    daemon.stdin.close()
    for _ in range(160):
        if daemon.poll() is not None:
            sys.exit(1)
        try:
            owner = bus.call_sync("org.freedesktop.DBus", "/org/freedesktop/DBus",
                "org.freedesktop.DBus", "GetConnectionUnixProcessID",
                GLib.Variant("(s)", ("org.freedesktop.secrets",)),
                None, Gio.DBusCallFlags.NONE, 1000, None)
            if owner.unpack()[0] == daemon.pid:
                break
        except GLib.Error:
            pass
        time.sleep(0.05)
    else:
        sys.exit(1)
    print(os.environ["DBUS_SESSION_BUS_ADDRESS"], flush=True)
    sys.stdin.buffer.read(1)
finally:
    daemon.terminate()
    daemon.wait(timeout=5)
`
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	home := t.TempDir()
	cmd := exec.CommandContext(ctx, "/usr/bin/dbus-run-session", "--", "/usr/bin/python3", "-I", "-c", startSession)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C.UTF-8", "HOME=" + home, "XDG_RUNTIME_DIR=" + home}
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		input.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("disposable session: %v", err)
		}
	}()
	address, err := bufio.NewReader(output).ReadString('\n')
	if err != nil || !strings.HasPrefix(address, "unix:") {
		t.Fatal("could not start private D-Bus session and GNOME Keyring")
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", home)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
	store := System()
	if !store.Capabilities().Automatic {
		t.Fatal("install gir1.2-secret-1 and python3-gi")
	}
	id := strings.Repeat("a", 64)
	for _, password := range [][]byte{[]byte(" 🔑" + rand.Text() + " "), bytes.Repeat([]byte("é"), 256)} {
		if err := store.Save(ctx, id, "auto", password); err != nil {
			t.Fatalf("save: %v", err)
		}
		got, err := store.Load(ctx, id, "auto")
		if err != nil || !bytes.Equal(got, password) {
			t.Fatalf("round trip failed: %v", err)
		}
		clear(got)
		clear(password)
	}
	if _, err := store.Load(ctx, strings.Repeat("b", 64), "auto"); err != ErrMissing {
		t.Fatal("another identity must not match")
	}
	// Один и тот же идентификатор не объединяет записи из разных схем.
	telegram := Telegram()
	if _, err := telegram.Load(ctx, id, "auto"); err != ErrMissing {
		t.Fatal("Telegram read the signer record")
	}
	if err := telegram.Save(ctx, id, "auto", []byte("synthetic")); err != nil {
		t.Fatal("Telegram save failed")
	}
	for range 2 {
		if err := store.Delete(ctx, id, "auto"); err != nil {
			t.Fatalf("delete: %v", err)
		}
	}
	if _, err := store.Load(ctx, id, "auto"); err != ErrMissing {
		t.Fatal("entry still present after delete")
	}
	if value, err := telegram.Load(ctx, id, "auto"); err != nil || string(value) != "synthetic" {
		t.Fatal("signer deletion affected Telegram")
	}
	if err := telegram.Delete(ctx, id, "auto"); err != nil {
		t.Fatal("Telegram delete failed")
	}
}
