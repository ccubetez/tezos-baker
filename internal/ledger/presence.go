package ledger

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUSBMissing     = errors.New("no Ledger connected by USB")
	ErrUSBMultiple    = errors.New("multiple Ledger devices connected by USB")
	ErrUSBUnsupported = errors.New("unsupported Ledger USB device")
	ErrUSBUnavailable = errors.New("cannot read USB device information")
)

const ledgerVendor = 0x2c97

// This describes a USB attachment, not a persistent device identifier.
// A reconnect on the same port must invalidate the signer's session.
type usbDevice struct {
	product uint16
	session uint64
	port    string
	devnum  uint16
}

type usbProbe struct {
	sysfs string // Optional root for Linux device enumeration.
}

type usbSelection struct {
	device usbDevice
	count  int
}

func (s *usbSelection) add(device usbDevice) {
	s.count++
	s.device = device
}

func (s usbSelection) single() (usbDevice, error) {
	if s.count == 0 {
		return usbDevice{}, ErrUSBMissing
	}
	if s.count > 1 {
		return usbDevice{}, ErrUSBMultiple
	}
	// Ledger's modern product IDs encode the model in the high byte
	// and generic HID in bit 0. Only current Tezos Baking targets.
	pid := s.device.product
	switch pid >> 8 {
	case 0x40, 0x50, 0x60, 0x70: // Nano X, Nano S Plus, Stax, Flex
		if pid&1 != 0 {
			return s.device, nil
		}
	case 0:
		if pid >= 4 && pid <= 7 { // Legacy USB product IDs for those models
			return s.device, nil
		}
	}
	return usbDevice{}, ErrUSBUnsupported
}

// WatchUSB validates a single USB attachment, then closes the channel on
// disconnect, replacement, ambiguity, enumeration failure or cancellation.
// It reads only cached OS metadata. Octez must verify the app and public key.
func WatchUSB(ctx context.Context) (<-chan struct{}, error) {
	return watchUSB(ctx, 500*time.Millisecond, usbProbe{}.read)
}

func watchUSB(ctx context.Context, interval time.Duration, read func(context.Context) (usbDevice, error)) (<-chan struct{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	first, err := read(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				current, err := read(ctx)
				if err != nil || current != first {
					return
				}
			}
		}
	}()
	return done, nil
}
