package ledger

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/platform"
)

type problem string

func (e problem) Error() string { return string(e) }

// Code exposes only a fixed set of localization keys.
func Code(err error) string {
	var p problem
	switch {
	case err == nil:
		return ""
	case errors.As(err, &p):
		return string(p)
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "denied"
	case errors.Is(err, ErrUSBMissing):
		return "missing"
	case errors.Is(err, ErrUSBMultiple):
		return "multiple"
	case errors.Is(err, ErrUSBUnsupported):
		return "unsupported"
	default:
		return "failed"
	}
}

func commandError(text string) error {
	switch {
	case strings.Contains(text, "Path and curve do not match"):
		return problem("path")
	case strings.Contains(text, "Found no ledger corresponding"):
		return problem("missing")
	case strings.Contains(text, "Conditions of use not satisfied"), strings.Contains(text, "rejected the operation"):
		return problem("denied")
	case strings.Contains(text, "not supported"), strings.Contains(text, "Unrecognized command"):
		return problem("unsupported")
	case strings.Contains(text, "Tezos Baking app"), strings.Contains(text, "Tezos application wasn't found"):
		return problem("app")
	default:
		return problem("failed")
	}
}

// Limit data produced by Octez, including untrusted HID strings. Continue
// draining the pipes so a malformed response cannot stall the child.
type output struct {
	buf      bytes.Buffer
	overflow bool
}

func (o *output) Write(p []byte) (int, error) {
	if len(p) > 65536-o.buf.Len() {
		o.overflow = true
		return len(p), nil
	}
	return o.buf.Write(p)
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// Serialize setup and the device queries immediately preceding it.
var busy = make(chan struct{}, 1)

func session(ctx context.Context, home, network string, timeout time.Duration, fn func(runner) (Device, error)) (Device, error) {
	if _, err := chain.Lookup(network); err != nil {
		return Device{}, problem("chain")
	}
	if !filepath.IsAbs(home) || filepath.Clean(home) != home || platform.PrivateDir(home) != nil {
		return Device{}, problem("unsafe")
	}
	select {
	case busy <- struct{}{}:
		defer func() { <-busy }()
	default:
		return Device{}, problem("failed")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	bin := filepath.Join(home, "bin", "octez-signer")
	dir, err := os.MkdirTemp(home, ".ledger-")
	if err != nil {
		return Device{}, problem("unsafe")
	}
	defer os.RemoveAll(dir)
	run := func(args ...string) (string, error) {
		if ctx.Err() != nil {
			return "", problem(Code(context.Cause(ctx)))
		}
		if !install.VerifiedSigner(bin) {
			return "", problem("install")
		}
		cmd := exec.CommandContext(ctx, bin, append([]string{"-d", dir}, args...)...)
		cmd.Dir = dir
		// Do not inherit LEDGER_PROXY_*, wallet settings, RPC or loader overrides.
		cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH=/usr/bin:/bin", "LC_ALL=C", "LANG=C"}
		var stdout, stderr output
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		cmd.WaitDelay = 2 * time.Second
		err := cmd.Run()
		if ctx.Err() != nil {
			return "", problem(Code(context.Cause(ctx)))
		}
		if stdout.overflow || stderr.overflow {
			return "", problem("failed")
		}
		if err != nil {
			return "", commandError(flat(stderr.buf.String()))
		}
		return flat(stdout.buf.String()), nil
	}
	return fn(run)
}
