package updates

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testBundle(t *testing.T, version, problem string) []byte {
	t.Helper()
	plist := fmt.Sprintf(`<plist version="1.0"><dict>
    <key>CFBundleExecutable</key><string>tezos-baker</string>
    <key>CFBundleIdentifier</key><string>org.tezosbaker.desktop</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleVersion</key><string>%[1]s</string>
    <key>CFBundleShortVersionString</key><string>%[1]s</string>
    <key>LSUIElement</key><true/>
    </dict></plist>`, version)
	fat := make([]byte, 32768+32)
	be, le := binary.BigEndian.PutUint32, binary.LittleEndian.PutUint32
	be(fat, 0xcafebabe)
	be(fat[4:], 2)
	for i, cpu := range []uint32{0x01000007, 0x0100000c} {
		head := fat[8+i*20:]
		off := (i + 1) * 16384
		be(head, cpu)
		be(head[8:], uint32(off))
		be(head[12:], 32)
		be(head[16:], 14)
		le(fat[off:], 0xfeedfacf)
		le(fat[off+4:], cpu)
		le(fat[off+12:], 2)
	}
	if problem == "arch" {
		fat[32768] = 0
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	put := func(path string, data []byte, mode os.FileMode) {
		h := &zip.FileHeader{Name: path, Method: zip.Deflate}
		h.SetMode(mode)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	put(bundlePlist, []byte(plist), 0644)
	put(bundleBinary, fat, 0755)
	put(bundlePrefix+"Resources/tezos-baker.icns", []byte("icon"), 0644)
	name := bundlePrefix + "Resources/ThirdPartyLicenses.txt"
	mode := os.FileMode(0644)
	switch problem {
	case "link":
		mode |= os.ModeSymlink
	case "path":
		name = "../../../escaped"
	case "duplicate":
		name = bundleBinary
		mode = 0755
	}
	put(name, []byte("licenses"), mode)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBundleRejectsInvalid(t *testing.T) {
	for _, issue := range []string{"arch", "link", "path", "duplicate", "version"} {
		t.Run(issue, func(t *testing.T) {
			version := "0.2.7"
			if issue == "version" {
				version = "0.2.8"
			}
			if err := unpackBundle(t.Context(), t.TempDir(), testBundle(t, version, issue), "0.2.7"); err != ErrIntegrity {
				t.Fatal(err)
			}
		})
	}
}

func TestBundleStagingAndBackup(t *testing.T) {
	for _, tc := range []struct{ from, to string }{
		{"0.2.6", "0.2.7"}, {"0.3.2", "1.0.0"}, {"0.3.3", "1.0.0"},
	} {
		t.Run(tc.from+"-to-"+tc.to, func(t *testing.T) {
			testBundleStagingAndBackup(t, tc.from, tc.to)
		})
	}
}

func testBundleStagingAndBackup(t *testing.T, from, to string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, bundleBinary)
	if err := unpackBundle(t.Context(), root, testBundle(t, from, ""), from); err != nil {
		t.Fatal(err)
	}
	next := testBundle(t, to, "")
	r := Release{Version: to}
	quarantine := map[string]bool{}
	mark := func(path string) error { quarantine[path] = true; return nil }
	fail := func(from, to string) error { return os.ErrPermission }
	if err := applyBundle(t.Context(), exe, []string{root}, next, r, mark, fail); err != ErrManual {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 || entries[0].Name() != bundleDir {
		t.Fatal(entries, err)
	}
	if err := applyBundle(t.Context(), exe, []string{root}, next, Release{Version: "0.2.5"}, mark, fail); err != ErrIntegrity {
		t.Fatal(err)
	}
	if err := applyBundle(t.Context(), exe, []string{root}, next, r, func(string) error { return os.ErrPermission }, fail); err != ErrDisk {
		t.Fatal(err)
	}
	var saved string
	exchange := func(from, to string) error {
		saved = filepath.Dir(from)
		if !quarantine[from] || !quarantine[filepath.Join(saved, bundleBinary)] {
			t.Fatal("missing quarantine")
		}
		tmp := filepath.Join(root, "old")
		if err := os.Rename(to, tmp); err != nil {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		return os.Rename(tmp, from)
	}
	if err := applyBundle(t.Context(), exe, []string{root}, next, r, mark, exchange); err != nil {
		t.Fatal(err)
	}
	for parent, want := range map[string]string{root: to, saved: from} {
		info, err := os.ReadFile(filepath.Join(parent, bundlePlist))
		if err != nil || bundleVersion(info) != want {
			t.Fatal(want, err)
		}
	}
}

func TestApplyRechecksBeforeUse(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	r := Release{Version: "1.2.3", Name: feedPackage("1.2.3", runtime.GOOS, runtime.GOARCH), Size: 3, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("ABC")))}
	path := filepath.Join(dir, r.Name)
	if err := os.WriteFile(path, []byte("XYZ"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Apply(t.Context(), path, r); err != ErrIntegrity {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Apply(ctx, path, r); err != context.Canceled {
		t.Fatal(err)
	}
	if err := Reveal("../outside"); err != ErrIntegrity {
		t.Fatal(err)
	}
}
