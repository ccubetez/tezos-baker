//go:build darwin

package vault

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The distributed app has no provisioned keychain access group. Use the user's
// file-based Keychain directly, so the creator ACL belongs to this executable.
// Touch ID is an additional application check, not a Secure Enclave policy.
type macStore struct {
	keychain *keychainAPI
	touch    func(context.Context) error
	telegram bool
}

type keychainAPI struct {
	getUI   func(*bool) int32
	setUI   func(bool) int32
	current func(*uintptr) int32
	status  func(uintptr, *uint32) int32
	add     func(uintptr, uint32, string, uint32, string, uint32, *byte, *uintptr) int32
	find    func(uintptr, uint32, string, uint32, string, *uint32, **byte, *uintptr) int32
	free    func(uintptr, *byte) int32
	remove  func(uintptr) int32
	release func(uintptr)
}

const (
	secMissing  = -25300 // errSecItemNotFound
	secUnlocked = 1      // kSecUnlockStateStatus
)

func framework(name string) uintptr {
	path := "/System/Library/Frameworks/" + name + ".framework/" + name
	lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return 0
	}
	return lib // Used throughout the process lifetime.
}

func loadKeychain() *keychainAPI {
	lib := framework("Security")
	if lib == 0 {
		return nil
	}
	var k keychainAPI
	for name, fn := range map[string]any{
		"SecKeychainGetUserInteractionAllowed": &k.getUI,
		"SecKeychainSetUserInteractionAllowed": &k.setUI,
		"SecKeychainCopyDefault":               &k.current,
		"SecKeychainGetStatus":                 &k.status,
		"SecKeychainAddGenericPassword":        &k.add,
		"SecKeychainFindGenericPassword":       &k.find,
		"SecKeychainItemFreeContent":           &k.free,
		"SecKeychainItemDelete":                &k.remove,
		"CFRelease":                            &k.release,
	} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return nil
		}
		purego.RegisterFunc(fn, addr)
	}
	return &k
}

var systemMac = sync.OnceValue(func() macStore {
	s := macStore{keychain: loadKeychain()}
	if s.keychain != nil && framework("LocalAuthentication") != 0 && touchID(context.Background(), false) == nil {
		s.touch = func(ctx context.Context) error { return touchID(ctx, true) }
	}
	return s
})

func System() Store { return systemMac() }

// Фоновый канал уведомлений не получает доступ к записям подписанта.
func Telegram() Store { return macStore{keychain: systemMac().keychain, telegram: true} }

func (s macStore) Capabilities() Caps {
	return Caps{Automatic: s.keychain != nil, Biometric: s.keychain != nil && s.touch != nil}
}

// The Keychain UI setting applies to the whole process. Keep the affected
// interval short. Never show an unlock or ACL prompt during a background start.
var keychainLock sync.Mutex

func (k *keychainAPI) access(ctx context.Context, action func(uintptr) error) error {
	keychainLock.Lock()
	defer keychainLock.Unlock()
	if ctx.Err() != nil {
		return ErrCancelled
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var interactive bool
	if k.getUI(&interactive) != 0 {
		return ErrUnavailable
	}
	if interactive {
		if k.setUI(false) != 0 {
			return ErrUnavailable
		}
		defer k.setUI(true)
	}
	var keychain uintptr
	if k.current(&keychain) != 0 || keychain == 0 {
		return ErrUnavailable
	}
	defer k.release(keychain)
	var status uint32
	if k.status(keychain, &status) != 0 || status&secUnlocked == 0 {
		return ErrUnavailable
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	return action(keychain)
}

func (s macStore) service(id, mode string) (string, error) {
	if s.keychain == nil || len(id) != 64 || (mode != "auto" && mode != "touch") {
		return "", ErrUnavailable
	}
	for _, c := range id {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return "", ErrUnavailable
		}
	}
	if s.telegram {
		if mode != "auto" {
			return "", ErrUnavailable
		}
		return "org.tezosbaker.desktop.Telegram", nil
	}
	// A mode change alone must never expose an existing biometric record.
	return "org.tezosbaker.desktop.Signer." + mode, nil
}

func validMacValue(value []byte) bool {
	return len(value) > 0 && len(value) <= 512 && utf8.Valid(value) &&
		len(bytes.TrimSpace(value)) != 0 && utf8.RuneCount(value) <= 128 &&
		bytes.IndexFunc(value, unicode.IsControl) == -1
}

func (s macStore) Save(ctx context.Context, id, mode string, password []byte) error {
	service, err := s.service(id, mode)
	if err != nil || mode == "touch" && s.touch == nil || !validMacValue(password) {
		return ErrUnavailable
	}
	k := s.keychain
	return k.access(ctx, func(keychain uintptr) error {
		// Only create a new item. Never inherit another item's access list.
		if k.add(keychain, uint32(len(service)), service, uint32(len(id)), id, uint32(len(password)), &password[0], nil) != 0 {
			return ErrUnavailable
		}
		return nil
	})
}

func (s macStore) Load(ctx context.Context, id, mode string) ([]byte, error) {
	service, err := s.service(id, mode)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ErrCancelled
	}
	if mode == "touch" {
		if s.touch == nil {
			return nil, ErrUnavailable
		}
		if err := s.touch(ctx); err != nil {
			return nil, err
		}
	}
	var password []byte
	k := s.keychain
	err = k.access(ctx, func(keychain uintptr) error {
		var n uint32
		var p *byte
		status := k.find(keychain, uint32(len(service)), service, uint32(len(id)), id, &n, &p, nil)
		if status == secMissing {
			return ErrMissing
		}
		if status != 0 || p == nil {
			return ErrUnavailable
		}
		defer k.free(0, p)
		if n == 0 || n > 512 {
			return ErrUnavailable
		}
		data := unsafe.Slice(p, int(n))
		defer clear(data)
		if !validMacValue(data) {
			return ErrUnavailable
		}
		password = bytes.Clone(data)
		return nil
	})
	if ctx.Err() != nil {
		clear(password)
		return nil, ErrCancelled
	}
	return password, err
}

func (s macStore) Delete(ctx context.Context, id, mode string) error {
	service, err := s.service(id, mode)
	if err != nil {
		return err
	}
	k := s.keychain
	return k.access(ctx, func(keychain uintptr) error {
		// Deletion must also work if the user disabled biometrics. Request
		// only the item reference, never its secret contents.
		var item uintptr
		status := k.find(keychain, uint32(len(service)), service, uint32(len(id)), id, nil, nil, &item)
		if status == secMissing {
			return nil
		}
		if status != 0 || item == 0 {
			return ErrUnavailable
		}
		defer k.release(item)
		if k.remove(item) != 0 {
			return ErrUnavailable
		}
		return nil
	})
}

func touchReason() string {
	langs := objc.ID(objc.GetClass("NSLocale")).Send(objc.RegisterName("preferredLanguages"))
	first := langs.Send(objc.RegisterName("firstObject"))
	lang, _, _ := strings.Cut(objc.Send[string](first, objc.RegisterName("UTF8String")), "-")
	switch lang {
	case "ru":
		return "Разблокируйте локальный ключ консенсуса Tezos Baker."
	case "es":
		return "Desbloquea la clave de consenso local de Tezos Baker."
	case "fr":
		return "Déverrouillez la clé de consensus locale de Tezos Baker."
	case "ja":
		return "Tezos Baker のローカルコンセンサス鍵のロックを解除します。"
	}
	return "Unlock the local Tezos Baker consensus key."
}

func touchID(ctx context.Context, prompt bool) error {
	// Always create a fresh context. Never permit a password fallback, an
	// Apple Watch policy, or a previous Touch ID session to authorize a load.
	const biometricsOnly = 1 // LAPolicyDeviceOwnerAuthenticationWithBiometrics
	const touchIDType = 1    // LABiometryTypeTouchID
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	auth := objc.ID(objc.GetClass("LAContext")).Send(objc.RegisterName("new"))
	if auth == 0 {
		return ErrUnavailable
	}
	defer auth.Send(objc.RegisterName("release"))
	defer auth.Send(objc.RegisterName("invalidate"))
	if !objc.Send[bool](auth, objc.RegisterName("canEvaluatePolicy:error:"), int64(biometricsOnly), uintptr(0)) ||
		objc.Send[int64](auth, objc.RegisterName("biometryType")) != touchIDType {
		return ErrUnavailable
	}
	if !prompt {
		return nil
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	ns := objc.ID(objc.GetClass("NSString"))
	str := objc.RegisterName("stringWithUTF8String:")
	auth.Send(objc.RegisterName("setLocalizedFallbackTitle:"), ns.Send(str, ""))
	auth.Send(objc.RegisterName("setTouchIDAuthenticationAllowableReuseDuration:"), float64(0))
	reason := ns.Send(str, touchReason())
	done := make(chan bool, 1)
	reply := objc.NewBlock(func(_ objc.Block, success bool, failure objc.ID) {
		done <- success && failure == 0
	})
	defer reply.Release()
	auth.Send(objc.RegisterName("evaluatePolicy:localizedReason:reply:"), int64(biometricsOnly), reason, reply)
	select {
	case ok := <-done:
		if ok && ctx.Err() == nil {
			return nil
		}
	case <-ctx.Done():
	case <-time.After(60 * time.Second):
	}
	return ErrCancelled
}
