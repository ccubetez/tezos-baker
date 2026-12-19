package updates

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// Обмен выполняется только внутри одноразового каталога теста. Ни один
// исполняемый файл из архива не запускается.
func TestMacBundleSwapAndQuarantine(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := unpackBundle(t.Context(), root, testBundle(t, "0.2.6", ""), "0.2.6"); err != nil {
		t.Fatal(err)
	}
	err = applyBundle(t.Context(), filepath.Join(root, bundleBinary), []string{root}, testBundle(t, "0.2.7", ""), Release{Version: "0.2.7"}, markDownloaded, exchangeBundles)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{bundleDir, bundleBinary} {
		n, err := unix.Lgetxattr(filepath.Join(root, entry), "com.apple.quarantine", nil)
		if err != nil || n == 0 {
			t.Fatal("missing quarantine", entry, err)
		}
	}
	matches, err := filepath.Glob(filepath.Join(root, ".Tezos-Baker-backup-*", bundlePlist))
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	before, err := os.ReadFile(matches[0])
	if err != nil || bundleVersion(before) != "0.2.6" {
		t.Fatal("missing previous app", err)
	}
}
