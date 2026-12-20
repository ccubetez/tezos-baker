package updates

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

type feedTransport func(*http.Request) (*http.Response, error)

func (fn feedTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func feedReply(code int, data string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(data)), ContentLength: int64(len(data))}
}

func feedMock(t *testing.T, data map[string]string) *http.Client {
	t.Helper()
	return &http.Client{CheckRedirect: feedRedirect, Transport: feedTransport(func(req *http.Request) (*http.Response, error) {
		content, ok := data[req.URL.String()]
		if !ok || req.Method != http.MethodGet || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Header.Get("Accept-Encoding") != "identity" {
			t.Fatalf("unexpected request %s %s", req.Method, req.URL)
		}
		return feedReply(200, content), nil
	})}
}

func feedJSON(t *testing.T, rows ...feedRecord) string {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func feedTestHash(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

func feedTestRecord(version, content string, preview bool) feedRecord {
	name := feedPackage(version, runtime.GOOS, runtime.GOARCH)
	sums := feedTestHash(content) + "  " + name + "\n"
	asset := func(n, data string) feedAsset {
		return feedAsset{Name: n, Digest: "sha256:" + feedTestHash(data), State: "uploaded", Size: int64(len(data)), URL: feedBase + version + "/" + n}
	}
	return feedRecord{Tag: "v" + version, Draft: new(bool), Prerelease: &preview, Assets: []feedAsset{asset(name, content), asset(feedSums, sums)}}
}

func TestFeedCheck(t *testing.T) {
	raw := func(v string) feedRecord { return feedTestRecord(v, "package", false) }
	draft := raw("4.0.0")
	*draft.Draft = true
	data := feedJSON(t, raw("0.2.9"), draft, raw("2.0.0-rc.1"), raw("3.00.0"), feedTestRecord("1.0.0", "preview", true), raw("0.2.10"), raw("0.2.5"))
	c := feedMock(t, map[string]string{feedURL: data})
	for _, tc := range []struct {
		current string
		opted   bool
		want    string
	}{{"0.2.6", false, "0.2.10"}, {"0.2.9", true, "1.0.0"}, {"0.2.10", false, ""}, {"1.0.0", true, ""}, {"1.2.0", false, ""}} {
		got, err := feedCheck(t.Context(), c, tc.current, tc.opted)
		if err != nil || got.Version != tc.want || got.Preview != (tc.want == "1.0.0") {
			t.Fatalf("%+v => %+v %v", tc, got, err)
		}
	}
	for _, s := range []string{"", "v1.2.3", "1.2", "1.02.3", "+1.2.3", "1.2.3+test", "0.1.9-rc", "1.2.4294967296", "1.2.3\n", strings.Repeat("1", 128)} {
		if _, ok := feedVersion(s); ok {
			t.Errorf("accepted version %q", s)
		}
	}
	if _, err := Check(t.Context(), "invalid", true); err != ErrIntegrity {
		t.Fatal(err)
	}
	if feedPackage("1.2.3", "darwin", "arm64") != "Tezos-Baker-1.2.3-macOS.zip" ||
		feedPackage("1.2.3", "linux", "amd64") != "tezos-baker_1.2.3_amd64.deb" ||
		feedPackage("1.2.3", "linux", "arm64") != "tezos-baker_1.2.3_arm64.deb" ||
		feedPackage("1.2.3", "linux", "386") != "" || feedPackage("1.2.3", "unknown", "amd64") != "" {
		t.Fatal("package mapping")
	}
}

func TestDelegatorsPreviewUpgrade(t *testing.T) {
	// Пропускаем версию 0.2.9. Стабильный канал не предлагает тестовую сборку.
	data := feedJSON(t, feedTestRecord("0.3.0", "next", true), feedTestRecord("0.2.8", "installed", true))
	c := feedMock(t, map[string]string{feedURL: data})
	for _, tc := range []struct {
		current string
		opted   bool
		want    string
	}{{"0.2.8", false, ""}, {"0.2.8", true, "0.3.0"}, {"0.3.0", true, ""}} {
		got, err := feedCheck(t.Context(), c, tc.current, tc.opted)
		if err != nil || got.Version != tc.want || got.Preview != (tc.want != "") {
			t.Fatalf("%+v => %+v %v", tc, got, err)
		}
	}
}

func TestFeedRejectsBadMetadata(t *testing.T) {
	assertFailure := func(data string) {
		t.Helper()
		c := feedMock(t, map[string]string{feedURL: data})
		if r, err := feedCheck(t.Context(), c, "0.1.0", false); err != ErrIntegrity || r != (Release{}) {
			t.Fatalf("%+v %v", r, err)
		}
	}
	for _, data := range []string{"null", "[null]", "[{}]", "[", "{}", "[]{}", strings.Repeat(" ", (4<<20)+1) + "[]"} {
		assertFailure(data)
	}
	for _, change := range []func(*feedRecord){
		func(r *feedRecord) { r.Prerelease = nil },
		func(r *feedRecord) { r.Draft = nil },
		func(r *feedRecord) { r.Assets = r.Assets[:1] },
		func(r *feedRecord) { r.Assets = append(r.Assets, r.Assets[0]) },
		func(r *feedRecord) { r.Assets[0].Size = 0 },
		func(r *feedRecord) { r.Assets[0].Size = maxPackageSize + 1 },
		func(r *feedRecord) { r.Assets[1].Size = maxSumsSize + 1 },
		func(r *feedRecord) { r.Assets[0].State = "starter" },
		func(r *feedRecord) { r.Assets[1].Digest = "sha256:abcd" },
		func(r *feedRecord) { r.Assets[0].Digest = strings.Repeat("a", 64) },
		func(r *feedRecord) {
			r.Assets[0].URL = "https://github.com/other/repo/releases/download/v1.0.0/" + r.Assets[0].Name
		},
		func(r *feedRecord) { r.Assets[1].URL = feedBase + "2.0.0/" + feedSums },
		func(r *feedRecord) { r.Assets[0].Name = "alien.zip" },
	} {
		row := feedTestRecord("1.0.0", "payload", false)
		change(&row)
		assertFailure(feedJSON(t, feedTestRecord("0.2.6", "fallback", false), row))
	}
}

func TestFeedNetwork(t *testing.T) {
	for _, tc := range []struct {
		source, dest string
		allowed      bool
	}{
		{feedBase + "1.0.0/" + feedSums, "https://release-assets.githubusercontent.com/asset?sig=test", true},
		{feedBase + "1.0.0/" + feedSums, "https://objects.githubusercontent.com/asset", true},
		{feedURL, "https://release-assets.githubusercontent.com/asset", false},
		{feedBase + "1.0.0/" + feedSums, "http://objects.githubusercontent.com/asset", false},
		{feedBase + "1.0.0/" + feedSums, "https://github.com.example.com/asset", false},
		{feedBase + "1.0.0/" + feedSums, "https://objects.githubusercontent.com:2345/asset", false},
		{feedBase + "1.0.0/" + feedSums, "https://who@objects.githubusercontent.com/asset", false},
	} {
		calls := 0
		c := &http.Client{CheckRedirect: feedRedirect, Transport: feedTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				resp := feedReply(302, "")
				resp.Header.Set("Location", tc.dest)
				return resp, nil
			}
			return feedReply(200, "ok"), nil
		})}
		res, err := feedGet(t.Context(), c, tc.source)
		if tc.allowed && err == nil {
			res.Body.Close()
			continue
		}
		if tc.allowed || calls != 1 || err != ErrNetwork {
			t.Fatal(tc, calls, err)
		}
	}
	c := &http.Client{Transport: feedTransport(func(req *http.Request) (*http.Response, error) { return nil, errors.New("private") })}
	if _, err := feedCheck(t.Context(), c, "1.2.3", false); err != ErrNetwork {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := feedCheck(ctx, c, "1.2.3", false); err != context.Canceled {
		t.Fatal(err)
	}
}
