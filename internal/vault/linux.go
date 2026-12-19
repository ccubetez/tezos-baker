//go:build linux

package vault

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Keep the helper in the executable, like the desktop password dialog. Never
// search PATH for an interpreter or inherit module paths or D-Bus debug flags.
type linuxStore struct{ helper string }

func System() Store { return linuxStore{secretImports + secretActions} }

func Telegram() Store { return linuxStore{secretImports + telegramActions} }

func linuxCommand(ctx context.Context, helper string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", append([]string{"-I", "-B", "-c", helper}, args...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C.UTF-8"}
	for _, k := range []string{"HOME", "USER", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"} {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	return cmd
}

// Probe the binding once without opening a session or inspecting any items.
var hasLibsecret = sync.OnceValue(func() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return linuxCommand(ctx, secretImports).Run() == nil
})

func (linuxStore) Capabilities() Caps { return Caps{Automatic: hasLibsecret()} }

func (s linuxStore) Save(ctx context.Context, id, mode string, password []byte) error {
	_, err := s.run(ctx, id, mode, "save", password)
	return err
}

func (s linuxStore) Load(ctx context.Context, id, mode string) ([]byte, error) {
	return s.run(ctx, id, mode, "load", nil)
}

func (s linuxStore) Delete(ctx context.Context, id, mode string) error {
	_, err := s.run(ctx, id, mode, "delete", nil)
	return err
}

func (s linuxStore) run(ctx context.Context, id, mode, action string, password []byte) ([]byte, error) {
	if mode != "auto" || len(id) != 64 {
		return nil, ErrUnavailable
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return nil, ErrUnavailable
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := linuxCommand(ctx, s.helper, action, id)
	var out bytes.Buffer
	if action == "save" {
		cmd.Stdin = bytes.NewReader(password)
	} else if action == "load" {
		// Avoid reallocating the result buffer while reading up to 512 bytes.
		out.Grow(1024)
		cmd.Stdout = &out
	}
	// No Stderr or CombinedOutput. A service failure must not leak diagnostics
	// containing a secret to the UI, logs or the Go error chain.
	if err := cmd.Run(); err != nil {
		clear(out.Bytes())
		var exit *exec.ExitError
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return nil, ErrCancelled
		case action == "load" && errors.As(err, &exit) && exit.ExitCode() == 44:
			return nil, ErrMissing
		default:
			return nil, ErrUnavailable
		}
	}
	return out.Bytes(), nil
}

const secretImports = `
import gi, resource, sys
resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
gi.require_version("Secret", "1")
from gi.repository import Secret
`

const secretActions = `
schema_name, item_name = "org.tezosbaker.desktop.Signer", "Octez Signer"
` + secretOperations

const telegramActions = `
schema_name, item_name = "org.tezosbaker.desktop.Telegram", "Telegram"
` + secretOperations

// A libsecret schema and a scoped, opaque identifier are both required.
// The convenience password_lookup API may unlock a locked collection. Use
// search without UNLOCK, then load only the unambiguous, unlocked item.
const secretOperations = `
action, identity = sys.argv[1:]
schema = Secret.Schema.new(schema_name, Secret.SchemaFlags.NONE,
                           {"identity": Secret.SchemaAttributeType.STRING})
attrs = {"identity": identity}
service = Secret.Service.get_sync(Secret.ServiceFlags.OPEN_SESSION, None)
items = service.search_sync(schema, attrs, Secret.SearchFlags.ALL, None)
if len(items) > 1 or (items and items[0].get_locked()):
    sys.exit(1)
if not items:
    collection = Secret.Collection.for_alias_sync(service, Secret.COLLECTION_DEFAULT,
                                                   Secret.CollectionFlags.NONE, None)
    if collection is None or collection.get_locked():
        sys.exit(1)
    if action != "save":
        sys.exit(44 if action == "load" else 0)

if action == "save":
    data = sys.stdin.buffer.read(513)
    if not 1 <= len(data) <= 512 or b"\0" in data:
        sys.exit(1)
    value = Secret.Value.new(data.decode("utf-8"), len(data), "text/plain")
    if items:
        ok = items[0].set_secret_sync(value, None)
    else:
        label = "Tezos Baker · " + item_name + " · " + identity[:12]
        ok = Secret.Item.create_sync(collection, schema, attrs, label, value,
                                     Secret.ItemCreateFlags.REPLACE, None)
    if not ok:
        sys.exit(1)
elif action == "load":
    if not items[0].load_secret_sync(None):
        sys.exit(1)
    data = items[0].get_secret().get_text().encode("utf-8")
    if not 1 <= len(data) <= 512:
        sys.exit(1)
    sys.stdout.buffer.write(data)
elif action == "delete":
    if not items[0].delete_sync(None):
        sys.exit(1)
else:
    sys.exit(1)
`
