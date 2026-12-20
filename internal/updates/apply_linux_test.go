package updates

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestVerifiedSealedDeb(t *testing.T) {
	if _, err := os.Stat("/usr/bin/dpkg-deb"); err != nil {
		t.Skip("requires dpkg-deb")
	}
	for _, version := range []string{"1.0.0", "1.2.3"} {
		t.Run(version, func(t *testing.T) { testVerifiedSealedDeb(t, version) })
	}
}

func testVerifiedSealedDeb(t *testing.T, version string) {
	t.Helper()
	pkg := t.TempDir()
	path := filepath.Join(t.TempDir(), "test.deb")
	put := func(name string, data []byte, mode os.FileMode) {
		dest := filepath.Join(pkg, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			t.Fatal(err)
		}
	}
	control := "Package: tezos-baker\nVersion: " + version + "\nArchitecture: " + runtime.GOARCH + "\nDescription: fixture\nMaintainer: Test <test@example.invalid>\n"
	put("DEBIAN/control", []byte(control), 0644)
	elf := make([]byte, 64)
	copy(elf, "\x7fELF\x02\x01")
	machine := uint16(62)
	if runtime.GOARCH == "arm64" {
		machine = 183
	}
	binary.LittleEndian.PutUint16(elf[18:], machine)
	put("usr/bin/tezos-baker", elf, 0755)
	put("usr/share/applications/tezos-baker.desktop", []byte("desktop"), 0644)
	put("usr/share/doc/tezos-baker/copyright", []byte("notice"), 0644)
	put("usr/share/icons/hicolor/512x512/apps/tezos-baker.png", []byte("png"), 0644)
	for _, script := range []bool{false, true} {
		if script {
			put("DEBIAN/postinst", []byte("#!/bin/sh\nexit 1\n"), 0755)
		}
		if out, err := exec.Command("/usr/bin/dpkg-deb", "--root-owner-group", "--build", pkg, path).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := sealedPackage(data)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteAt([]byte("replace"), 0); err == nil {
			t.Fatal("seal")
		}
		proc := fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), f.Fd())
		if err := checkDeb(t.Context(), proc, "1.2.2"); err != ErrIntegrity {
			t.Fatal("version", err)
		}
		if err := checkDeb(t.Context(), proc, version); script && err != ErrIntegrity || !script && err != nil {
			t.Fatal(script, err)
		}
	}
}
