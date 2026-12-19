package install

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (rt roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return rt(req) }
func replaceTransport(t *testing.T, fn roundTrip) {
	prior := client
	client = &http.Client{Transport: fn, CheckRedirect: redirects}
	t.Cleanup(func() { client = prior })
}

const (
	rolling   = "https://snapshots.tzinit.org/shadownet/rolling"
	rpc       = "https://rpc.shadownet.teztnets.com/chains/main"
	backupRPC = "https://tezos-shadownet.octez.io/chains/main"
	chainName = "TEZOS_SHADOWNET_2025-08-07T20:00:00Z"
	chainID   = "NetXsqzbfFenSTS"
)

const validBlock = "BLxRNvutV7Lurr7aojcEasQjvKP1AXdhNXyKRYc6aeFfBzwbJM8"
const snapBody = "fixture-rolling"

func fixture(t *testing.T, which string) {
	replaceTransport(t, func(req *http.Request) (*http.Response, error) {
		var body string
		res := &http.Response{StatusCode: 200, Header: make(http.Header)}
		switch req.URL.String() {
		case rolling + ".json":
			body = fmt.Sprintf(`{"snapshot_header":{"chain_name":"%s","level":6358039,"block_hash":"%s","mode":"rolling"}}`, chainName, validBlock)
			if which == "bad-metadata" {
				body = strings.Replace(body, "rolling", "archive", 1)
			}
		case rpc + "/chain_id":
			body = fmt.Sprintf("%q", chainID)
			if which == "mainnet" {
				body = `"NetXdQprcVkpaWU"`
			}
		case backupRPC + "/chain_id":
			if which != "backup" && which != "bad-backup" {
				t.Fatal("запрос к резервному узлу после расхождения")
			}
			body = fmt.Sprintf("%q", chainID)
			if which == "bad-backup" {
				body = `"NetXdQprcVkpaWU"`
			}
		case backupRPC + "/blocks/6358039/hash":
			if which != "backup" {
				t.Fatal("не проверена резервная сеть")
			}
			body = fmt.Sprintf("%q", validBlock)
		case rpc + "/blocks/6358039/hash":
			if which == "backup" || which == "bad-backup" {
				res.StatusCode = 503
			}
			body = fmt.Sprintf("%q", validBlock)
			if which == "wrong-block" {
				body = `"Baaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`
			}
		case rolling:
			h := crc32.New(crc32.MakeTable(crc32.Castagnoli))
			h.Write([]byte(snapBody))
			if which != "no-crc" {
				res.Header.Set("X-Goog-Hash", "md5=x, crc32c="+base64.StdEncoding.EncodeToString(h.Sum(nil)))
			}
			res.Header.Set("ETag", `"v1"`)
			if req.Method == "GET" {
				if req.Header.Get("If-Match") != `"v1"` {
					t.Error("ETag not sent")
				}
				if which == "rotated" {
					res.Header.Set("ETag", `"v2"`)
				}
				body = snapBody
				if which == "bad-crc" {
					body = strings.ToUpper(body)
				}
				if which == "partial" {
					body = body[1:]
				}
			}
		default:
			t.Fatalf("unexpected URL %s", req.URL)
		}
		res.ContentLength = int64(len(body))
		if req.Method == "HEAD" {
			res.ContentLength = int64(len(snapBody))
		}
		res.Body = io.NopCloser(strings.NewReader(body))
		return res, nil
	})
}

func TestSnapshotVerification(t *testing.T) {
	for _, which := range []string{"mainnet", "bad-metadata", "wrong-block", "no-crc", "ok", "backup", "bad-backup", "partial", "bad-crc", "rotated"} {
		t.Run(which, func(t *testing.T) {
			fixture(t, which)
			ctx := context.Background()
			p, err := PlanSnapshot(ctx)
			switch which {
			case "mainnet", "bad-backup", "bad-metadata", "wrong-block", "no-crc":
				if err == nil {
					t.Fatal("untrusted snapshot planned")
				}
				return
			}
			if err != nil || p.Hash != validBlock || p.Size != int64(len(snapBody)) {
				t.Fatalf("bad plan %v, %v", p, err)
			}
			dir := t.TempDir()
			dst := filepath.Join(dir, "snapshot")
			var progress int64
			err = FetchSnapshot(ctx, p, dst, func(n int64) { progress = n })
			if which != "ok" && which != "backup" {
				contents, _ := os.ReadDir(dir)
				if err == nil || len(contents) != 0 {
					t.Fatal("corrupt snapshot accepted or temporary file left")
				}
				return
			}
			b, readErr := os.ReadFile(dst)
			if err != nil || readErr != nil || string(b) != snapBody || progress != p.Size {
				t.Fatalf("transfer failure %v, %v", err, readErr)
			}
			if FetchSnapshot(ctx, p, dst, nil) == nil {
				t.Error("overwriting existing snapshot")
			}
		})
	}
}

func TestWrongNetworkPlan(t *testing.T) {
	fixture(t, "ok")
	plan, err := PlanSnapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan.networkID = "NetXdQprcVkpaWU"
	if err := FetchSnapshot(t.Context(), plan, filepath.Join(t.TempDir(), "snap"), nil); err == nil {
		t.Fatal("foreign snapshot accepted")
	}
}

func TestChecksumsAndRedirects(t *testing.T) {
	source, _ := http.NewRequest("GET", "https://rpc.tzkt.io/mainnet/chains/main/chain_id", nil)
	redirect, _ := http.NewRequest("GET", rolling, nil)
	if redirects(redirect, []*http.Request{source}) == nil {
		t.Fatal("проверка блока перенаправлена на сервер снимка")
	}
	replaceTransport(t, func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("abc")), ContentLength: 3}, nil
	})
	f := asset{url: linuxURL + "x86_64/octez-node", size: 3, sha: strings.Repeat("0", 64)}
	if download(context.Background(), f, filepath.Join(t.TempDir(), "file"), "", "", &meter{}) == nil {
		t.Error("wrong SHA accepted")
	}
	for _, s := range []string{"http://octez.tezos.com/a", "https://127.0.0.1/x", "https://data@github.com/test", "https://example.com/"} {
		req, _ := http.NewRequest("GET", s, nil)
		if redirects(req, nil) == nil {
			t.Errorf("redirect allowed: %s", s)
		}
	}
}

func TestPinnedBinaries(t *testing.T) {
	for _, os := range []string{"linux", "darwin"} {
		for _, arch := range []string{"amd64", "arm64"} {
			for _, names := range [][]string{node, services} {
				a := assets(os, arch, names)
				if len(a) == 0 {
					t.Fatal("no files")
				}
				for _, file := range a {
					raw, err := hex.DecodeString(file.sha)
					if err != nil || len(raw) != 32 || file.size < 1 || !strings.HasPrefix(file.url, "https://") {
						t.Fatalf("unverified file %v", file)
					}
				}
			}
		}
	}
	if assets("linux", "386", node) != nil {
		t.Error("unsupported platform accepted")
	}
}

func TestTrustedSignatures(t *testing.T) {
	valid := func(key string) string {
		return "[GNUPG:] VALIDSIG " + key + " 2026-11-30 1796038608 0 4 0 1 10 00 " + fingerprint + "\n"
	}
	twoSignatures := valid("first") + valid("second")
	if !trustedSignatures(twoSignatures) {
		t.Fatal("expected pinned primary key")
	}
	for _, bad := range []string{"", valid("first"), valid("first") + valid("first"), strings.ReplaceAll(twoSignatures, fingerprint, "bogus"), twoSignatures + "[GNUPG:] REVKEYSIG X"} {
		if trustedSignatures(bad) {
			t.Error("accepted unreliable signatures")
		}
	}
}

func TestMacBundle(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "octez-baker.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"malicious/../junk", "octez-baker", "octez-accuser"} {
		if err := tw.WriteHeader(&tar.Header{Name: "octez-baker-" + OctezVersion + "/bin/" + name, Size: 3, Mode: 0700}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, "abc"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extract(context.Background(), dir, "octez-baker"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"octez-accuser", "octez-baker"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(b) != "abc" {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "junk")); !os.IsNotExist(err) {
		t.Error("unexpected archive file")
	}
}

func TestResumeSnapshot(t *testing.T) {
	for _, variant := range []string{"match", "rotated", "wrong-range", "ignored"} {
		t.Run(variant, func(t *testing.T) {
			count := 0
			replaceTransport(t, func(r *http.Request) (*http.Response, error) {
				count++
				res := &http.Response{StatusCode: 200, ContentLength: -1, Header: make(http.Header)}
				res.Header.Set("ETag", "same")
				if count == 1 {
					res.Body = io.NopCloser(strings.NewReader("abc"))
					return res, nil
				}
				if r.Header.Get("Range") != "bytes=3-" || r.Header.Get("If-Match") != "same" {
					t.Fatal("incorrect range request")
				}
				res.StatusCode = 206
				res.Header.Set("Content-Range", "bytes 3-5/6")
				res.Body = io.NopCloser(strings.NewReader("def"))
				switch variant {
				case "rotated":
					res.Header.Set("ETag", "different")
				case "wrong-range":
					res.Header.Set("Content-Range", "bytes 2-4/6")
				case "ignored":
					res.StatusCode = 200
				}
				return res, nil
			})
			var b strings.Builder
			_, err := receive(context.Background(), asset{url: rolling, size: 6}, "same", &b)
			if count != 2 {
				t.Fatalf("requests %d", count)
			}
			if variant == "match" {
				if err != nil || b.String() != "abcdef" {
					t.Fatalf("resume: %v, %v", b.String(), err)
				}
			} else if err == nil || b.String() != "abc" {
				t.Error("wrong fragment appended")
			}
		})
	}
}
