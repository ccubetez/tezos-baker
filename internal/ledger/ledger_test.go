package ledger

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Octez signer 26.1 transcripts from an APDU fixture using the public bytes
// 00..1f. Device descriptors replace the emulator's USB-less header.
const (
	addr = "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF"
	pub  = "edpkteE38F3sjXHPrNR1sfRMgdjXsSLDeJnBPAewkBtN5nmV3KcA7Q"
	uri  = "ledger://pleasing-wallaby-chubby-oyster/ed25519/1h/0h"
	info = "## Ledger `pleasing-wallaby-chubby-oyster`\n" + `Found a Tezos Baking 2.4.0 (git-description: "v2.4.0") application running on
Ledger Nano X at [/dev/hidraw1].

To use keys at BIP32 path m/44'/1729'/0'/0' (default Tezos key path), use one
of:
  octez-client import secret key ledger_user "ledger://pleasing-wallaby-chubby-oyster/ed25519/0h/0h"
  octez-client import secret key ledger_user "ledger://pleasing-wallaby-chubby-oyster/secp256k1/0h/0h"
  octez-client import secret key ledger_user "ledger://pleasing-wallaby-chubby-oyster/P-256/0h/0h"
  octez-client import secret key ledger_user "ledger://pleasing-wallaby-chubby-oyster/bip25519/0h/0h"`
	keyInfo = "Found ledger corresponding to " + uri + ":\n" + `* Manufacturer: Ledger
* Product: Nano X
* Application: Tezos Baking 2.4.0 (git-description: "v2.4.0")
` + "* Curve: `ed25519`\n* Path: `44h/1729h/1h/0h` [0x8000002C; 0x800006C1; 0x80000001; 0x80000000]\n* Public Key: " + pub + "\n* Public Key Hash: " + addr + "\n\n"
	pathInfo     = "Authorized baking path: 44h/1729h/1h/0h\nAuthorized baking curve: ed25519\nAuthorized baking URI: " + uri
	initialMarks = "The high water mark values for\n" + uri + " are\n0 (round: 0) for the main-chain ('Unspecified') and\n0 (round: 0) for the test-chain."
	usedMarks    = "The high water mark values for\n" + uri + " are\n74565 (round: 5) for the main-chain (NetXdQprcVkpaWU) and\n17 (round: 6) for the test-chain."
	prompt       = "Please validate (and write down) the public key hash displayed on the Ledger,\nit should be equal\nto `" + addr + "`:\nTezos address added: " + addr
	setupOut     = `Setting up the ledger:
* Main chain ID: 'Unspecified' -> NetXdQprcVkpaWU
* Main chain High Watermark: 0 (round: 0) -> 0 (round: 0)
* Test chain High Watermark: 0 (round: 0) -> 0 (round: 0)
Authorized baking for address: ` + addr + "\nCorresponding full public key: " + pub
	listing  = "list connected ledgers"
	show     = "show ledger " + uri
	pathCmd  = "get ledger authorized path for " + uri
	getMarks = "get ledger high water mark for " + uri + " --no-legacy-instructions"
	ask      = "import secret key consensus " + uri
	setup    = "setup ledger to bake for " + uri + " --main-chain-id NetXdQprcVkpaWU"
)

type scripted map[string]string

func fresh() scripted {
	return scripted{listing: info, show: keyInfo, pathCmd: "No baking key authorized at all.", getMarks: initialMarks}
}
func (s scripted) run(t *testing.T) runner {
	return func(args ...string) (string, error) {
		cmd := strings.Join(args, " ")
		reply, ok := s[cmd]
		if !ok {
			t.Fatalf("unexpected command %s", cmd)
		}
		if cmd == setup {
			delete(s, setup)
			s[pathCmd] = pathInfo
			s[getMarks] = usedMarks
		}
		if cmd == ask {
			delete(s, ask)
		}
		return flat(reply), nil
	}
}

func TestHardwareWorkflow(t *testing.T) {
	s := fresh()
	s[ask] = prompt
	run := s.run(t)
	d, err := scan(run, 1)
	if err != nil || d.Authorized || !Valid(d) || d.Key.Address != addr || d.Key.PublicKey != pub || d.URI != uri || d.Model != "Ledger Nano X" || d.Version != "2.4.0" {
		t.Fatalf("scan = %+v, %v", d, err)
	}
	if _, ok := s[ask]; ok {
		t.Fatal("skipped on-device confirmation")
	}
	if _, err := check(run, d); Code(err) != "denied" {
		t.Fatal(err)
	}
	s[setup] = setupOut
	active, err := authorize(run, d)
	if err != nil || !active.Authorized || active.Key != d.Key {
		t.Fatal(active, err)
	}
	if _, ok := s[setup]; ok {
		t.Fatal("skipped setup")
	}
	if checked, err := check(run, active); err != nil || checked != active {
		t.Fatal(checked, err)
	}
	if same, err := authorize(run, active); err != nil || same != active {
		t.Fatal(same, err)
	}
	s[ask] = prompt
	if same, err := scan(run, 1); err != nil || same != active {
		t.Fatal(same, err)
	}
	if _, err := authorize(fresh().run(t), active); Code(err) != "changed" {
		t.Fatal(err)
	}
}

func TestRefuseChangedDeviceOrUnsafeSetup(t *testing.T) {
	d, err := inspect(fresh().run(t), 1, Device{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, cmd, replacement, code string }{
		{"missing", listing, "", "missing"},
		{"multiple", listing, info + "\n" + info, "multiple"},
		{"wallet", listing, strings.Replace(info, "Baking", "Wallet", 1), "app"},
		{"proxy", listing, strings.Replace(info, "Ledger Nano X at [/dev/hidraw1]", "proxy server", 1), "app"},
		{"legacy", listing, strings.Replace(info, "2.4.0", "1.4.0", 1), "unsupported"},
		{"different device", listing, strings.ReplaceAll(info, "oyster", "tiger"), "changed"},
		{"other key", show, strings.Replace(keyInfo, addr, addr[:35]+"2", 1), "changed"},
		{"other path", show, strings.Replace(keyInfo, "1729h/1h", "1729h/2h", 1), "changed"},
		{"different authorization", pathCmd, strings.ReplaceAll(pathInfo, "/1h/", "/2h/"), "path"},
		{"no path", pathCmd, "", "path"},
		{"malformed", getMarks, "", "unsafe"},
		{"unknown chain", getMarks, strings.Replace(initialMarks, "'Unspecified'", "NetXsqzbfFenSTS", 1), "chain"},
		{"no rounds", getMarks, strings.ReplaceAll(initialMarks, " (round: 0)", ""), "unsafe"},
		{"main level", getMarks, strings.Replace(initialMarks, "0 (round", "1 (round", 1), "unsafe"},
		{"main round", getMarks, strings.Replace(initialMarks, "round: 0", "round: 1", 1), "unsafe"},
		{"test level", getMarks, strings.Replace(initialMarks, "and\n0", "and\n1", 1), "unsafe"},
		{"test round", getMarks, strings.Replace(initialMarks, "0) for the test", "1) for the test", 1), "unsafe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fresh()
			s[tc.cmd] = tc.replacement
			if _, err := authorize(s.run(t), d); Code(err) != tc.code {
				t.Fatalf("got %v, want %s", err, tc.code)
			}
		})
	}
	s := fresh()
	s[pathCmd] = pathInfo
	if _, err := check(s.run(t), d); Code(err) != "chain" {
		t.Fatal(err)
	}
	s[getMarks] = strings.Replace(usedMarks, "74565", "2147483648", 1)
	if _, err := check(s.run(t), d); Code(err) != "unsafe" {
		t.Fatal(err)
	}
	s = fresh()
	s[ask] = strings.Replace(prompt, addr, "other", 1)
	if _, err := scan(s.run(t), 1); Code(err) != "changed" {
		t.Fatal(err)
	}
	s[setup] = strings.Replace(setupOut, pub, "other", 1)
	if _, err := authorize(s.run(t), d); Code(err) != "changed" {
		t.Fatal(err)
	}
}

func TestLedgerInputs(t *testing.T) {
	for _, v := range []string{"0h/0h", "-1h/0h", "101h/0h", "01h/0h", "1/0", "1h/0h?", "1h/1h", "1h/0h\n", "../file", "1h/0h/1h"} {
		if _, ok := Index(strings.TrimSuffix(uri, "1h/0h") + v); ok {
			t.Error(v)
		}
	}
	if i, ok := Index(strings.Replace(uri, "1h/", "100h/", 1)); !ok || i != 100 {
		t.Fatal(i)
	}
	ctx := t.Context()
	home := t.TempDir()
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(ctx, home, "shadownet", 0); Code(err) != "path" {
		t.Fatal(err)
	}
	if _, err := Scan(ctx, home, "ghostnet", 1); Code(err) != "chain" {
		t.Fatal(err)
	}
	if _, err := Scan(ctx, "relative", "shadownet", 1); Code(err) != "unsafe" {
		t.Fatal(err)
	}
	if _, err := Scan(ctx, home, "shadownet", 1); Code(err) != "install" {
		t.Fatal(err)
	}
	if _, err := Authorize(ctx, home, "shadownet", Device{}); Code(err) != "changed" {
		t.Fatal(err)
	}
	if err := Check(ctx, home, "mainnet", Device{}); Code(err) != "changed" {
		t.Fatal(err)
	}
	if dirs, err := filepath.Glob(filepath.Join(home, ".ledger-*")); err != nil || len(dirs) > 0 {
		t.Fatal("scratch retained", dirs, err)
	}
	if Code(context.Canceled) != "denied" || Code(context.DeadlineExceeded) != "timeout" || Code(errors.New("private output")) != "failed" {
		t.Fatal("context or redaction")
	}
	for s, code := range map[string]string{"Found no ledger corresponding to": "missing", "Path and curve do not match": "path", "Conditions of use not satisfied": "denied", "arbitrary HID data": "failed"} {
		if got := commandError(s); Code(got) != code || got.Error() != code {
			t.Error(got)
		}
	}
}
