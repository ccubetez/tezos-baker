// Package vault provides local, opt-in credential storage in separate namespaces.
package vault

import (
	"context"
	"errors"
)

type Caps struct{ Automatic, Biometric bool }

type Store interface {
	Capabilities() Caps
	Save(ctx context.Context, id, mode string, password []byte) error
	Load(ctx context.Context, id, mode string) ([]byte, error)
	Delete(ctx context.Context, id, mode string) error
}

var (
	ErrUnavailable = errors.New("credential store unavailable")
	ErrMissing     = errors.New("credential not found")
	ErrCancelled   = errors.New("authorization cancelled")
)
