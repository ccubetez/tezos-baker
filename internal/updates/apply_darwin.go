package updates

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/sys/unix"
)

// Устанавливаем метку карантина через NSURL и Launch Services. Не снимаем
// существующие метки ни с архива, ни с приложения при ручной установке.
var quarantineKeys = sync.OnceValue(func() [3]objc.ID {
	var keys [3]objc.ID
	for _, fw := range []string{"Foundation", "CoreServices"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+fw+".framework/"+fw, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return [3]objc.ID{}
		}
	}
	var readID func(*objc.ID, uintptr, uintptr)
	copier, err := purego.Dlsym(purego.RTLD_DEFAULT, "memcpy")
	if err != nil || copier == 0 {
		return [3]objc.ID{}
	}
	purego.RegisterFunc(&readID, copier)
	for i, name := range []string{"NSURLQuarantinePropertiesKey", "kLSQuarantineTypeKey", "kLSQuarantineTypeWebDownload"} {
		addr, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil || addr == 0 {
			return [3]objc.ID{}
		}
		readID(&keys[i], addr, 8) // оба поддерживаемых ABI используют 64-битные указатели
		if keys[i] == 0 {
			return [3]objc.ID{}
		}
	}
	return keys
})

func markDownloaded(path string) error {
	const attr = "com.apple.quarantine"
	if n, err := unix.Lgetxattr(path, attr, nil); err == nil && n > 0 {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	keys := quarantineKeys()
	if keys[0] == 0 {
		return ErrDisk
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	s := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), path)
	if s == 0 {
		return ErrDisk
	}
	url := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:"), s)
	props := objc.ID(objc.GetClass("NSDictionary")).Send(objc.RegisterName("dictionaryWithObject:forKey:"), keys[2], keys[1])
	if props == 0 || url == 0 || !objc.Send[bool](url, objc.RegisterName("setResourceValue:forKey:error:"), props, keys[0], uintptr(0)) {
		return ErrDisk
	}
	if n, err := unix.Lgetxattr(path, attr, nil); err != nil || n < 1 {
		return ErrDisk
	}
	return nil
}

func applySystem(ctx context.Context, exe string, data []byte, r Release) error {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ErrManual
	}
	return applyBundle(ctx, exe, []string{"/Applications", filepath.Join(home, "Applications")}, data, r, markDownloaded, exchangeBundles)
}

func exchangeBundles(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_SWAP|unix.RENAME_NOFOLLOW_ANY)
}
