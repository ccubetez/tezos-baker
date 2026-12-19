package updates

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func feedTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func feedFixture(t *testing.T, data string) (Release, map[string]string) {
	t.Helper()
	row := feedTestRecord("0.3.0", data, false)
	files := map[string]string{
		feedURL:           feedJSON(t, row),
		row.Assets[0].URL: data,
		row.Assets[1].URL: feedTestHash(data) + "  " + row.Assets[0].Name + "\n",
	}
	r, err := feedCheck(t.Context(), feedMock(t, files), "0.2.6", false)
	if err != nil {
		t.Fatal(err)
	}
	return r, files
}

func TestFeedDownloadAndVerify(t *testing.T) {
	payload := strings.Repeat("example", 100000)
	r, files := feedFixture(t, payload)
	dir := filepath.Join(t.TempDir(), "update dir")
	var reported int64
	path, err := feedDownload(t.Context(), feedMock(t, files), r, dir, func(n int64) {
		if n < reported || n > r.Size {
			t.Fatal("invalid progress")
		}
		reported = n
	})
	if err != nil || reported != r.Size || path != filepath.Join(dir, r.Name) {
		t.Fatal(path, reported, err)
	}
	if err = Verify(path, r); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != payload {
		t.Fatal(err)
	}
	// Повторная загрузка переиспользует только проверенный файл.
	delete(files, feedBase+r.Version+"/"+r.Name)
	cached, err := feedDownload(t.Context(), feedMock(t, files), r, dir, nil)
	if err != nil || cached != path {
		t.Fatal(cached, err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", len(payload))), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(path, r); err != ErrIntegrity {
		t.Fatal(err)
	}
	if p, err := feedDownload(t.Context(), feedMock(t, files), r, dir, nil); err != ErrIntegrity || p != "" {
		t.Fatal(p, err)
	}
}

func TestFeedDownloadIntegrity(t *testing.T) {
	for _, tc := range []string{"sumsHash", "absent", "duplicate", "different", "format", "corrupt", "truncated", "long", "alias", "platform"} {
		t.Run(tc, func(t *testing.T) {
			r, files := feedFixture(t, "package")
			base := feedBase + r.Version + "/"
			sums := files[base+feedSums]
			switch tc {
			case "sumsHash":
				r.sumsHash = feedTestHash("forged")
			case "absent":
				sums = feedTestHash("something") + "  other.zip\n"
			case "duplicate":
				sums += sums
			case "different":
				sums = feedTestHash("other") + "  " + r.Name + "\n"
			case "format":
				sums += "broken\n"
			case "corrupt":
				files[base+r.Name] = "packagg"
			case "truncated":
				files[base+r.Name] = "pack"
			case "long":
				files[base+r.Name] += "!"
			case "alias":
				r.Name = "../" + r.Name
			case "platform":
				r.Name = "placeholder.deb"
			}
			if sums != files[base+feedSums] {
				files[base+feedSums] = sums
				r.sumsHash = feedTestHash(sums)
				r.sumsSize = int64(len(sums))
			}
			dir := feedTestDir(t)
			if p, err := feedDownload(t.Context(), feedMock(t, files), r, dir, nil); err != ErrIntegrity || p != "" {
				t.Fatal(p, err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Fatal(entries, err)
			}
		})
	}
}

func TestFeedDownloadPrivateDirectory(t *testing.T) {
	r, files := feedFixture(t, "payload")
	dir := feedTestDir(t)
	c := feedMock(t, files)
	target := filepath.Join(t.TempDir(), r.Name)
	if err := os.WriteFile(target, []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(filepath.Dir(target), alias); err != nil {
		t.Fatal(err)
	}
	if p, err := feedDownload(t.Context(), c, r, alias, nil); err != ErrDisk || p != "" {
		t.Fatal(p, err)
	}
	if Verify(filepath.Join(alias, r.Name), r) == nil {
		t.Fatal("accepted directory link")
	}
	dest := filepath.Join(dir, r.Name)
	if err := os.Symlink(target, dest); err != nil {
		t.Fatal(err)
	}
	if Verify(dest, r) == nil {
		t.Fatal("accepted file link")
	}
	if p, err := feedDownload(t.Context(), c, r, dir, nil); err != ErrIntegrity || p != "" {
		t.Fatal(p, err)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(target, dest); err != nil {
		t.Fatal(err)
	}
	if Verify(dest, r) == nil {
		t.Fatal("accepted hard link")
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if p, err := feedDownload(t.Context(), c, r, dir, nil); err != ErrDisk || p != "" {
		t.Fatal(p, err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if p, err := Download(t.Context(), Release{}, dir, nil); err != ErrIntegrity || p != "" {
		t.Fatal(p, err)
	}
}

func TestFeedDownloadCancelled(t *testing.T) {
	r, files := feedFixture(t, strings.Repeat("d", 1<<20))
	dir := feedTestDir(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if p, err := feedDownload(ctx, feedMock(t, files), r, dir, func(int64) { cancel() }); err != context.Canceled || p != "" {
		t.Fatal(p, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

type feedFailWriter struct{}

func (feedFailWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestFeedTransferLimits(t *testing.T) {
	for _, tc := range []struct {
		body string
		dst  io.Writer
		want error
	}{{"payload", feedFailWriter{}, ErrDisk}, {"payload!", io.Discard, ErrIntegrity}, {"pay", io.Discard, ErrIntegrity}} {
		c := &http.Client{Transport: feedTransport(func(req *http.Request) (*http.Response, error) {
			r := feedReply(200, tc.body)
			r.ContentLength = -1
			return r, nil
		})}
		if err := feedReceive(t.Context(), c, feedBase, 7, feedTestHash("payload"), tc.dst, nil); err != tc.want {
			t.Fatal(err)
		}
	}
}
