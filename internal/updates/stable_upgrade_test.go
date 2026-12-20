package updates

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Имена и состав публикации фиксируем независимо от feedPackage.
// В SHA256SUMS.txt входят оба архива macOS, но клиенту нужен только ZIP.
func TestStableMajorUpgrade(t *testing.T) {
	const (
		version = "1.0.0"
		mac     = "Tezos-Baker-1.0.0-macOS.zip"
		amd64   = "tezos-baker_1.0.0_amd64.deb"
		arm64   = "tezos-baker_1.0.0_arm64.deb"
		base    = "https://github.com/ccubetez/tezos-baker/releases/download/v1.0.0/"
	)
	targets := map[string]string{"darwin/amd64": mac, "darwin/arm64": mac, "linux/amd64": amd64, "linux/arm64": arm64}
	stable := feedRecord{Tag: "v1.0.0", Draft: new(bool), Prerelease: new(bool)}
	files := map[string]string{}
	add := func(name, data string) {
		files[base+name] = data
		stable.Assets = append(stable.Assets, feedAsset{
			Name: name, URL: base + name, State: "uploaded", Size: int64(len(data)), Digest: "sha256:" + feedTestHash(data),
		})
	}
	var sums strings.Builder
	for _, name := range []string{mac, "Tezos-Baker-1.0.0-macOS.tar.gz", amd64, arm64} {
		payload := "fixture: " + name
		add(name, payload)
		fmt.Fprintf(&sums, "%s  %s\n", feedTestHash(payload), name)
	}
	add("SHA256SUMS.txt", sums.String())
	for target, want := range targets {
		system, arch, _ := strings.Cut(target, "/")
		name := feedPackage(version, system, arch)
		pkg, ok := stable.find(name, maxPackageSize)
		r := Release{Name: name, SHA256: pkg.Digest}
		if name != want || !ok || !r.verifySums([]byte(sums.String())) {
			t.Fatalf("%s: wrong package or checksum for %q", target, name)
		}
	}

	// Порядок выдачи GitHub не определяет старшинство версий.
	prior := feedTestRecord("0.3.3", "previous preview", true)
	draft := feedTestRecord("1.0.2", "draft", false)
	*draft.Draft = true
	files[feedURL] = feedJSON(t, prior, draft, stable, feedTestRecord("0.3.2", "older preview", true))
	client := feedMock(t, files)
	want := targets[runtime.GOOS+"/"+runtime.GOARCH]
	for _, from := range []string{"0.3.2", "0.3.3"} {
		if !upgradeFrom(from, version) || upgradeFrom(version, from) {
			t.Fatalf("unexpected installer ordering %s → %s", from, version)
		}
		for _, previews := range []bool{false, true} {
			r, err := feedCheck(t.Context(), client, from, previews)
			if err != nil || r.Preview || r.Version != version || r.Name != want || r.SHA256 != feedTestHash(files[base+want]) {
				t.Fatalf("from %s, previews=%t: %+v %v", from, previews, r, err)
			}
			dir := feedTestDir(t)
			path, err := feedDownload(t.Context(), client, r, dir, nil)
			if err != nil || path != filepath.Join(dir, want) || Verify(path, r) != nil {
				t.Fatalf("staging from %s: %s %v", from, path, err)
			}
			if err := os.WriteFile(path, []byte(strings.Repeat("x", int(r.Size))), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Apply(t.Context(), path, r); err != ErrIntegrity {
				t.Fatalf("modified package passed verification: %v", err)
			}
		}
	}
	for _, current := range []string{version, "1.0.1"} {
		r, err := feedCheck(t.Context(), client, current, true)
		if err != nil || r != (Release{}) || upgradeFrom(current, version) {
			t.Fatalf("reinstall or downgrade from %s: %+v %v", current, r, err)
		}
	}
	files[feedURL] = feedJSON(t, feedTestRecord("1.0.1", "future preview", true), stable)
	if r, err := feedCheck(t.Context(), client, "0.3.3", false); err != nil || r.Version != version || r.Preview {
		t.Fatalf("preview opt-out ignored: %+v %v", r, err)
	}
}
