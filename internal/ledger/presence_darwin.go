package ledger

import (
	"context"
	"sync"

	"github.com/ebitengine/purego"
)

// Only inspect the IORegistry. In particular, never open an IOHIDDevice
// or contend for the USB interface owned by the Octez signer.
type usbRegistry struct {
	matching func(string) uintptr
	services func(uint32, uintptr, *uint32) int32
	next     func(uint32) uint32
	valid    func(uint32) uint32
	release  func(uint32) int32
	entryID  func(uint32, *uint64) int32
	property func(uint32, uintptr, uintptr, uint32) uintptr

	cfString    func(uintptr, string, uint32) uintptr
	cfRelease   func(uintptr)
	cfType      func(uintptr) uintptr
	numberType  func() uintptr
	numberValue func(uintptr, int64, *int32) bool
}

var usbRegistryAPI = sync.OnceValue(func() *usbRegistry {
	api := new(usbRegistry)
	bind := func(framework string, symbols map[string]any) bool {
		path := "/System/Library/Frameworks/" + framework + ".framework/" + framework
		lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			return false
		}
		for name, fn := range symbols {
			addr, err := purego.Dlsym(lib, name)
			if err != nil || addr == 0 {
				return false
			}
			purego.RegisterFunc(fn, addr)
		}
		return true
	}
	if !bind("IOKit", map[string]any{
		"IOServiceMatching":                 &api.matching,
		"IOServiceGetMatchingServices":      &api.services,
		"IOIteratorNext":                    &api.next,
		"IOIteratorIsValid":                 &api.valid,
		"IOObjectRelease":                   &api.release,
		"IORegistryEntryGetRegistryEntryID": &api.entryID,
		"IORegistryEntryCreateCFProperty":   &api.property,
	}) || !bind("CoreFoundation", map[string]any{
		"CFStringCreateWithCString": &api.cfString,
		"CFRelease":                 &api.cfRelease,
		"CFGetTypeID":               &api.cfType,
		"CFNumberGetTypeID":         &api.numberType,
		"CFNumberGetValue":          &api.numberValue,
	}) {
		return nil
	}
	return api
})

func (usbProbe) read(ctx context.Context) (usbDevice, error) {
	api := usbRegistryAPI()
	if api == nil {
		return usbDevice{}, ErrUSBUnavailable
	}
	match := api.matching("IOUSBHostDevice")
	var iter uint32
	// IOServiceGetMatchingServices consumes the matching dictionary.
	if match == 0 || api.services(0, match, &iter) != 0 || iter == 0 {
		return usbDevice{}, ErrUSBUnavailable
	}
	defer api.release(iter)
	var selected usbSelection
	for {
		if err := ctx.Err(); err != nil {
			return usbDevice{}, err
		}
		entry := api.next(iter)
		if entry == 0 {
			break
		}
		err := api.inspect(entry, &selected)
		api.release(entry)
		if err != nil {
			return usbDevice{}, err
		}
	}
	if api.valid(iter) == 0 {
		return usbDevice{}, ErrUSBUnavailable
	}
	return selected.single()
}

func (api *usbRegistry) inspect(entry uint32, selected *usbSelection) error {
	vendor, ok := api.integer(entry, "idVendor")
	if !ok {
		return ErrUSBUnavailable
	}
	if vendor != ledgerVendor {
		return nil
	}
	product, ok := api.integer(entry, "idProduct")
	var session uint64
	// A new connection gets a fresh registry ID even on the same USB port.
	if !ok || api.entryID(entry, &session) != 0 || session == 0 {
		return ErrUSBUnavailable
	}
	selected.add(usbDevice{product: product, session: session})
	return nil
}

func (api *usbRegistry) integer(entry uint32, name string) (uint16, bool) {
	const utf8Encoding = 0x08000100
	const signed32 = 3
	key := api.cfString(0, name, utf8Encoding)
	if key == 0 {
		return 0, false
	}
	defer api.cfRelease(key)
	value := api.property(entry, key, 0, 0)
	if value == 0 {
		return 0, false
	}
	defer api.cfRelease(value)
	var number int32
	if api.cfType(value) != api.numberType() || !api.numberValue(value, signed32, &number) || number < 0 || number > 65535 {
		return 0, false
	}
	return uint16(number), true
}
