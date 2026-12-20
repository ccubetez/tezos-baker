package ledger

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func (p usbProbe) read(ctx context.Context) (usbDevice, error) {
	dir := p.sysfs
	if dir == "" {
		dir = "/sys/bus/usb/devices"
	}
	devices, err := os.ReadDir(dir)
	if err != nil {
		return usbDevice{}, ErrUSBUnavailable
	}
	var selected usbSelection
	for _, entry := range devices {
		if err := ctx.Err(); err != nil {
			return usbDevice{}, err
		}
		// Physical device paths look like 1-3.2. Skip hubs named usb1
		// and interfaces such as 1-3.2:1.0, including multi-HID devices.
		port := entry.Name()
		if port[0] < '0' || port[0] > '9' || strings.Contains(port, ":") {
			continue
		}
		path := filepath.Join(dir, port)
		vendor, err := usbAttribute(path, "idVendor", 16)
		if err != nil {
			return usbDevice{}, err
		}
		if vendor != ledgerVendor {
			continue
		}
		product, err := usbAttribute(path, "idProduct", 16)
		if err != nil {
			return usbDevice{}, err
		}
		devnum, err := usbAttribute(path, "devnum", 10)
		if err != nil || devnum == 0 || devnum > 127 {
			return usbDevice{}, ErrUSBUnavailable
		}
		info, err := os.Stat(path)
		if err != nil {
			return usbDevice{}, ErrUSBUnavailable
		}
		selected.add(usbDevice{product: product, port: port, devnum: devnum, session: info.Sys().(*syscall.Stat_t).Ino})
	}
	return selected.single()
}

func usbAttribute(path, name string, base int) (uint16, error) {
	data, err := os.ReadFile(filepath.Join(path, name))
	if err != nil {
		return 0, ErrUSBUnavailable
	}
	value := strings.TrimSpace(string(data))
	n, err := strconv.ParseUint(value, base, 16)
	if err != nil || base == 16 && len(value) != 4 {
		return 0, ErrUSBUnavailable
	}
	return uint16(n), nil
}
