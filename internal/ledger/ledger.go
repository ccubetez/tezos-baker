// Package ledger pairs a USB Tezos Baking app via the pinned Octez signer.
// A device record contains a hardware locator and public data only.
package ledger

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
)

type Device struct {
	URI, Model, Version string
	Key                 account.LocalKey
	Authorized          bool
}

// Do not accept arbitrary signer URIs, default wallet path 0h/0h,
// alternative derivation schemes or non-canonical path components.
const animals = `[a-z]{1,32}(?:-[a-z]{1,32}){3}`

var locator = regexp.MustCompile(`^ledger://` + animals + `/ed25519/([1-9][0-9]?|100)h/0h$`)

func Index(uri string) (int, bool) {
	match := locator.FindStringSubmatch(uri)
	if match == nil {
		return 0, false
	}
	i, err := strconv.Atoi(match[1])
	return i, err == nil
}

// Valid checks a stored public binding, not USB presence or authorization.
func Valid(d Device) bool {
	if _, ok := Index(d.URI); !ok || d.Key.State != "ready" || d.Key.Message != "" {
		return false
	}
	_, _, ok := account.Ed25519Public(d.Key.Address, d.Key.PublicKey)
	return ok
}

type runner func(args ...string) (string, error)

// Scan requires confirmation of the displayed address on the Ledger.
// The disposable wallet is never used to sign anything or reused by the daemon.
func Scan(ctx context.Context, home, network string, index int) (Device, error) {
	if index < 1 || index > 100 {
		return Device{}, problem("path")
	}
	return session(ctx, home, network, 2*time.Minute, func(run runner) (Device, error) {
		return scan(run, index)
	})
}

func scan(run runner, index int) (Device, error) {
	d, err := inspect(run, index, Device{})
	if err != nil {
		return Device{}, err
	}
	// "show ledger" alone is read-only and does NOT prompt. A first
	// import of the ledger:// reference requests explicit address approval.
	out, err := run("import", "secret", "key", "consensus", d.URI)
	if err != nil {
		return Device{}, err
	}
	if !strings.Contains(out, "to `"+d.Key.Address+"`:") || !strings.HasSuffix(out, "Tezos address added: "+d.Key.Address) {
		return Device{}, problem("changed")
	}
	return d, nil
}

// Authorize is only for an explicitly confirmed setup. It must not be used by
// automatic recovery. Never reconfigure an already authorized Ledger.
func Authorize(ctx context.Context, home, network string, expected Device) (Device, error) {
	if !Valid(expected) {
		return Device{}, problem("changed")
	}
	return session(ctx, home, network, 2*time.Minute, func(run runner) (Device, error) {
		return authorize(run, expected)
	})
}

func authorize(run runner, expected Device) (Device, error) {
	index, _ := Index(expected.URI)
	d, err := inspect(run, index, expected)
	if err != nil {
		return Device{}, err
	}
	if d.Authorized {
		return d, nil
	}
	if expected.Authorized {
		return Device{}, problem("changed")
	}

	// Only an empty, unassigned path with both watermarks at 0:0 can
	// reach here. Octez setup preserves levels but resets both rounds.
	// Mainnet always uses the main slot and Shadownet the test slot.
	mainnet, _ := chain.Lookup("mainnet")
	out, err := run("setup", "ledger", "to", "bake", "for", d.URI, "--main-chain-id", mainnet.ID)
	if err != nil {
		return Device{}, err
	}
	if !strings.HasSuffix(out, "Authorized baking for address: "+d.Key.Address+" Corresponding full public key: "+d.Key.PublicKey) {
		return Device{}, problem("changed")
	}
	return check(run, d)
}

// Check is a pre-launch, read-only verification. It never imports,
// authorizes, resets watermarks, or requests a signature.
func Check(ctx context.Context, home, network string, expected Device) error {
	if !Valid(expected) {
		return problem("changed")
	}
	_, err := session(ctx, home, network, 20*time.Second, func(run runner) (Device, error) {
		return check(run, expected)
	})
	return err
}

func check(run runner, expected Device) (Device, error) {
	index, _ := Index(expected.URI)
	d, err := inspect(run, index, expected)
	if err != nil {
		return Device{}, err
	}
	if !d.Authorized {
		return Device{}, problem("denied")
	}
	return d, nil
}

func inspect(run runner, index int, expected Device) (Device, error) {
	out, err := run("list", "connected", "ledgers")
	if err != nil {
		return Device{}, err
	}
	d, err := discover(out, index)
	if err != nil {
		return Device{}, err
	}
	if expected.URI != "" && d.URI != expected.URI {
		return Device{}, problem("changed")
	}
	out, err = run("show", "ledger", d.URI)
	if err != nil {
		return Device{}, err
	}
	path := fmt.Sprintf("44h/1729h/%dh/0h", index)
	if err := readKey(&d, out, path); err != nil {
		return Device{}, err
	}
	if expected.URI != "" && d.Key != expected.Key {
		return Device{}, problem("changed")
	}
	out, err = run("get", "ledger", "authorized", "path", "for", d.URI)
	if err != nil {
		return Device{}, err
	}
	switch out {
	case "No baking key authorized at all.":
	case "Authorized baking path: " + path + " Authorized baking curve: ed25519 Authorized baking URI: " + d.URI:
		d.Authorized = true
	default:
		return Device{}, problem("path")
	}
	out, err = run("get", "ledger", "high", "water", "mark", "for", d.URI, "--no-legacy-instructions")
	if err != nil {
		return Device{}, err
	}
	if err := checkMarks(d, out); err != nil {
		return Device{}, err
	}
	return d, nil
}
