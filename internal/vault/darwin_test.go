//go:build darwin

package vault

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"unsafe"
)

var macTestID = strings.Repeat("a0", 32)

// Resolve the native APIs without reading, adding or deleting any system item.
// The macOS CI runners need neither credentials nor a fingerprint reader.
func TestDarwinFrameworks(t *testing.T) {
	if !System().Capabilities().Automatic {
		t.Fatal("could not load Security.framework")
	}
	if framework("LocalAuthentication") == 0 {
		t.Fatal("could not load LocalAuthentication.framework")
	}
}

func fakeMac(t *testing.T) *keychainAPI {
	t.Helper()
	interactive := true
	refs := 0
	t.Cleanup(func() {
		if !interactive || refs != 0 {
			t.Error("keychain interaction or reference not restored")
		}
	})
	return &keychainAPI{
		getUI: func(out *bool) int32 { *out = interactive; return 0 },
		setUI: func(value bool) int32 { interactive = value; return 0 },
		current: func(k *uintptr) int32 {
			if interactive {
				t.Fatal("interactive system prompt enabled")
			}
			refs++
			*k = 123
			return 0
		},
		status: func(k uintptr, status *uint32) int32 {
			if k != 123 {
				t.Fatal("wrong keychain")
			}
			*status = secUnlocked
			return 0
		},
		release: func(k uintptr) {
			if k == 123 {
				refs--
			}
		},
	}
}

func TestDarwinTouchBeforeEveryRead(t *testing.T) {
	k := fakeMac(t)
	auth, reads, freed := 0, 0, 0
	s := macStore{keychain: k, touch: func(context.Context) error {
		auth++
		return nil
	}}
	var value []byte
	k.find = func(keychain uintptr, serviceLen uint32, service string, idLen uint32, id string, n *uint32, data **byte, item *uintptr) int32 {
		reads++
		if auth != reads || keychain != 123 || service != "org.tezosbaker.desktop.Signer.touch" ||
			serviceLen != uint32(len(service)) || idLen != 64 || id != macTestID || item != nil {
			t.Fatal("unauthorized or unscoped Keychain lookup")
		}
		value = []byte("synthetic 🗝️")
		*n, *data = uint32(len(value)), &value[0]
		return 0
	}
	k.free = func(_ uintptr, data *byte) int32 {
		freed++
		if data != &value[0] || !bytes.Equal(value, make([]byte, len(value))) {
			t.Fatal("native data not cleared before release")
		}
		return 0
	}
	for i := 1; i <= 2; i++ {
		p, err := s.Load(t.Context(), macTestID, "touch")
		if err != nil || !bytes.Equal(p, []byte("synthetic 🗝️")) || auth != i || reads != i || freed != i {
			t.Fatal("missing biometric check or native data cleanup")
		}
		clear(p)
	}
	s.touch = func(context.Context) error { return ErrCancelled }
	if p, err := s.Load(t.Context(), macTestID, "touch"); err != ErrCancelled || p != nil || reads != 2 {
		t.Fatal("biometric denial must block the read")
	}
	s.touch = nil
	if p, err := s.Load(t.Context(), macTestID, "touch"); err != ErrUnavailable || p != nil || reads != 2 {
		t.Fatal("unavailable biometrics must block the read")
	}
}

func TestDarwinFailurePaths(t *testing.T) {
	k := fakeMac(t)
	s := macStore{keychain: k}
	if s.Capabilities().Biometric {
		t.Fatal("biometrics advertised without an authenticator")
	}
	for _, value := range [][]byte{nil, {'a', 0}, {'x', '\n'}, {255}, bytes.Repeat([]byte{'a'}, 129)} {
		if s.Save(t.Context(), macTestID, "auto", value) != ErrUnavailable {
			t.Fatal("malformed value accepted")
		}
	}
	for _, id := range []string{"", strings.Repeat("z", 64), strings.Repeat("0", 65)} {
		if s.Delete(t.Context(), id, "auto") != ErrUnavailable {
			t.Fatal("malformed ID accepted")
		}
	}
	if s.Save(t.Context(), macTestID, "other", []byte("value")) != ErrUnavailable {
		t.Fatal("invalid mode accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	s.touch = func(context.Context) error { cancel(); return nil }
	if p, err := s.Load(ctx, macTestID, "touch"); err != ErrCancelled || p != nil {
		t.Fatal("late authorization accepted")
	}
	k.status = func(_ uintptr, status *uint32) int32 { *status = 6; return 0 }
	if p, err := s.Load(t.Context(), macTestID, "auto"); err != ErrUnavailable || p != nil {
		t.Fatal("locked keychain accepted")
	}
	if s.Delete(t.Context(), macTestID, "auto") != ErrUnavailable {
		t.Fatal("locked keychain reported deletion")
	}
}

func TestDarwinAutoAndForget(t *testing.T) {
	k := fakeMac(t)
	s := macStore{keychain: k}
	added, deleted := false, false
	k.add = func(keychain uintptr, n uint32, service string, m uint32, id string, size uint32, data *byte, item *uintptr) int32 {
		if keychain != 123 || service != "org.tezosbaker.desktop.Signer.auto" || n != uint32(len(service)) ||
			m != 64 || id != macTestID || item != nil || !bytes.Equal(unsafe.Slice(data, int(size)), []byte("synthetic")) {
			t.Fatal("unscoped write")
		}
		added = true
		return 0
	}
	if err := s.Save(t.Context(), macTestID, "auto", []byte("synthetic")); err != nil || !added {
		t.Fatal("creation failed")
	}
	k.find = func(keychain uintptr, n uint32, service string, m uint32, id string, length *uint32, data **byte, item *uintptr) int32 {
		if item == nil {
			return secMissing
		}
		if keychain != 123 || id != macTestID || !strings.HasSuffix(service, ".touch") || length != nil || data != nil {
			t.Fatal("forget requested the secret or used the wrong record")
		}
		if deleted {
			return secMissing
		}
		*item = 456
		return 0
	}
	k.remove = func(item uintptr) int32 {
		if item != 456 {
			t.Fatal("wrong record")
		}
		deleted = true
		return 0
	}
	if p, err := s.Load(t.Context(), macTestID, "auto"); err != ErrMissing || p != nil {
		t.Fatal("missing item not reported")
	}
	for range 2 {
		if err := s.Delete(t.Context(), macTestID, "touch"); err != nil || !deleted {
			t.Fatal("failed to forget credential after Touch ID became unavailable")
		}
	}
}

func TestDarwinTelegram(t *testing.T) {
	s := Telegram().(macStore)
	s.keychain = fakeMac(t)
	if s.Capabilities().Biometric || !s.Capabilities().Automatic {
		t.Fatal("unexpected Telegram Keychain capabilities")
	}
	if name, err := s.service(macTestID, "auto"); err != nil || name != "org.tezosbaker.desktop.Telegram" {
		t.Fatal("wrong Telegram service")
	}
	if _, err := s.service(macTestID, "touch"); err != ErrUnavailable {
		t.Fatal("unexpected biometric record")
	}
}
