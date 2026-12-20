package ledger

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLedgerUSBModels(t *testing.T) {
	for _, pid := range []uint16{0x0004, 0x0005, 0x0006, 0x0007, 0x4001, 0x5011, 0x6015, 0x7011} {
		var devices usbSelection
		devices.add(usbDevice{product: pid, session: 1})
		if got, err := devices.single(); err != nil || got.product != pid {
			t.Errorf("product %04x got %v, %v", pid, got, err)
		}
	}
	for _, pid := range []uint16{0, 0x0001, 0x1011, 0x4010, 0x5002, 0x6004, 0x7008, 0x8011, 0xffff} {
		var devices usbSelection
		devices.add(usbDevice{product: pid, session: 1})
		if _, err := devices.single(); !errors.Is(err, ErrUSBUnsupported) {
			t.Errorf("unsupported product %04x got %v", pid, err)
		}
	}
}

func TestLedgerUSBWatcher(t *testing.T) {
	first := usbDevice{product: 0x5011, port: "1-3.1", devnum: 4, session: 25}
	type sample struct {
		dev usbDevice
		err error
	}
	for name, next := range map[string]sample{
		"removed":         {err: ErrUSBMissing},
		"second":          {err: ErrUSBMultiple},
		"read failure":    {err: ErrUSBUnavailable},
		"reconnected":     {dev: usbDevice{product: first.product, port: first.port, devnum: first.devnum, session: 26}},
		"changed product": {dev: usbDevice{product: 0x4011, port: first.port, devnum: first.devnum, session: first.session}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			reads := 0
			done, err := watchUSB(ctx, time.Millisecond, func(context.Context) (usbDevice, error) {
				reads++
				if reads <= 3 {
					return first, nil
				}
				return next.dev, next.err
			})
			if err != nil {
				t.Fatal(err)
			}
			select {
			case _, open := <-done:
				if open || reads != 4 {
					t.Fatalf("watcher open %v after %d reads", open, reads)
				}
			case <-time.After(time.Second):
				t.Fatal("watcher did not stop")
			}
		})
	}
}

func TestLedgerUSBStartupAndCancellation(t *testing.T) {
	for _, failure := range []error{ErrUSBMissing, ErrUSBUnsupported, ErrUSBMultiple, ErrUSBUnavailable} {
		done, err := watchUSB(t.Context(), time.Hour, func(context.Context) (usbDevice, error) {
			return usbDevice{}, failure
		})
		if done != nil || !errors.Is(err, failure) {
			t.Fatalf("expected synchronous failure %v, got %v", failure, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done, err := watchUSB(ctx, time.Hour, func(context.Context) (usbDevice, error) {
		return usbDevice{product: 0x4011, session: 10}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancellation did not stop watcher")
	}
	if done, err := WatchUSB(ctx); done != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("watcher started after cancellation, got %v", err)
	}
}

func TestLedgerUSBSysfs(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux sysfs fixture")
	}
	probe := usbProbe{sysfs: t.TempDir()}
	set := func(port, attr, value string) {
		t.Helper()
		dir := filepath.Join(probe.sysfs, port)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, attr), []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(failure error) usbDevice {
		t.Helper()
		dev, err := probe.read(t.Context())
		if !errors.Is(err, failure) {
			t.Fatalf("expected %v, got %v", failure, err)
		}
		return dev
	}
	set("usb1", "idVendor", "2c97")
	set("1-2", "idVendor", "abcd")
	set("1-3.1:1.0", "idVendor", "2c97")
	set("1-3.1:1.1", "idVendor", "2c97")
	check(ErrUSBMissing)
	set("1-3.1", "idVendor", "2c97")
	check(ErrUSBUnavailable)
	set("1-3.1", "idProduct", "5011")
	set("1-3.1", "devnum", "4")
	first := check(nil)
	if first.product != 0x5011 || first.devnum != 4 || first.port != "1-3.1" || first.session == 0 || first != check(nil) {
		t.Fatalf("unexpected identity %v", first)
	}
	set("1-3.1", "devnum", "5")
	if first == check(nil) {
		t.Fatal("same port reattachment was missed")
	}
	set("1-4", "idVendor", "2c97")
	set("1-4", "idProduct", "7011")
	set("1-4", "devnum", "6")
	check(ErrUSBMultiple)
	set("1-4", "idVendor", "n/a")
	check(ErrUSBUnavailable)
}
