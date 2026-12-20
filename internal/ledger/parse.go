package ledger

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"baker/internal/account"
	"baker/internal/chain"
)

// Octez wraps these messages according to terminal width. The runner
// flattens whitespace before parsing. Never return USB paths, raw device
// descriptors or user-controlled text to the UI.
var (
	header  = regexp.MustCompile("^## Ledger `(" + animals + ")` Found a Tezos (Baking|Wallet) " + `([0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}) \(git-description: "[^"]*"\) application running on (.+?) at \[.+?\]\. `)
	product = regexp.MustCompile(`(?i)\b(Nano S Plus|Nano S\+|Nano X|Stax|Flex)$`)
	keyPair = regexp.MustCompile(`\* Public Key: (edpk[1-9A-HJ-NP-Za-km-z]{50}) \* Public Key Hash: (tz1[1-9A-HJ-NP-Za-km-z]{33})$`)
	marks   = regexp.MustCompile(`^The high water mark values for (\S+) are ([0-9]+) \(round: ([0-9]+)\) for the main-chain \((\S+)\) and ([0-9]+) \(round: ([0-9]+)\) for the test-chain\.$`)
)

func discover(out string, index int) (Device, error) {
	if out == "" {
		return Device{}, problem("missing")
	}
	if strings.Count(out, "## Ledger ") > 1 {
		return Device{}, problem("multiple")
	}
	m := header.FindStringSubmatch(out)
	if m == nil || m[2] != "Baking" {
		return Device{}, problem("app")
	}
	if !strings.HasPrefix(m[3], "2.") || strings.Count(out, `"ledger://`+m[1]+`/ed25519/0h/0h"`) != 1 {
		return Device{}, problem("unsupported")
	}
	model := "Ledger"
	if name := product.FindString(m[4]); name != "" {
		model += " " + name
	}
	uri := fmt.Sprintf("ledger://%s/ed25519/%dh/0h", m[1], index)
	if _, ok := Index(uri); !ok {
		return Device{}, problem("path")
	}
	return Device{URI: uri, Model: model, Version: m[3]}, nil
}

func readKey(d *Device, out, path string) error {
	if !strings.HasPrefix(out, "Found ledger corresponding to "+d.URI+": ") ||
		!strings.Contains(out, "* Application: Tezos Baking "+d.Version+" (git-description: ") ||
		!strings.Contains(out, "* Curve: `ed25519` * Path: `"+path+"` [") ||
		strings.Count(out, "* Public Key: ") != 1 {
		return problem("changed")
	}
	m := keyPair.FindStringSubmatch(out)
	if m == nil {
		return problem("changed")
	}
	d.Key = account.LocalKey{State: "ready", PublicKey: m[1], Address: m[2]}
	if !Valid(*d) {
		return problem("changed")
	}
	return nil
}

func checkMarks(d Device, out string) error {
	m := marks.FindStringSubmatch(out)
	if m == nil || m[1] != d.URI {
		return problem("unsafe")
	}
	mainnet, _ := chain.Lookup("mainnet")
	// An unassigned device may be initialized once. A Ledger authorized
	// for 'Unspecified' has no network separation and must not be used.
	if m[4] != mainnet.ID && (m[4] != "'Unspecified'" || d.Authorized) {
		return problem("chain")
	}
	for _, v := range []string{m[2], m[3], m[5], m[6]} {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || (!d.Authorized && n != 0) {
			return problem("unsafe")
		}
	}
	return nil
}
