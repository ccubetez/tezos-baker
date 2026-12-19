// Package updates checks and stages public Tezos Baker release assets.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	feedRepo       = "ccubetez/tezos-baker"
	feedURL        = "https://api.github.com/repos/" + feedRepo + "/releases?per_page=100"
	feedBase       = "https://github.com/" + feedRepo + "/releases/download/v"
	feedSums       = "SHA256SUMS.txt"
	maxPackageSize = 128 << 20
	maxSumsSize    = 64 << 10
)

var (
	ErrNetwork   = errors.New("release service unavailable")
	ErrIntegrity = errors.New("release verification failed")
	ErrDisk      = errors.New("cannot store the update")
	feedHash     = regexp.MustCompile(`^[a-f0-9]{64}$`)
	feedClient   = &http.Client{
		Transport: &http.Transport{
			Proxy:                  http.ProxyFromEnvironment,
			MaxResponseHeaderBytes: 64 << 10,
			IdleConnTimeout:        15 * time.Second,
			ResponseHeaderTimeout:  15 * time.Second,
			TLSHandshakeTimeout:    10 * time.Second,
		},
		CheckRedirect: feedRedirect,
	}
)

// Release хранится в памяти. URL и хеши от интерфейса не принимаем.
type Release struct {
	Version  string
	Name     string
	Size     int64
	SHA256   string
	Preview  bool
	sumsSize int64
	sumsHash string
}

type feedAsset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	State  string `json:"state"`
	Size   int64  `json:"size"`
	URL    string `json:"browser_download_url"`
}

type feedRecord struct {
	Tag        string      `json:"tag_name"`
	Draft      *bool       `json:"draft"`
	Prerelease *bool       `json:"prerelease"`
	Assets     []feedAsset `json:"assets"`
}

func feedRedirect(req *http.Request, via []*http.Request) error {
	// Метаданные доверены только api.github.com. Файлы GitHub выдаёт через CDN.
	if len(via) == 1 && via[0].URL.Host == "github.com" && req.URL.Scheme == "https" && req.URL.User == nil &&
		(req.URL.Host == "release-assets.githubusercontent.com" || req.URL.Host == "objects.githubusercontent.com") {
		return nil
	}
	return http.ErrUseLastResponse
}

func feedGet(ctx context.Context, client *http.Client, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, ErrIntegrity
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "Tezos-Baker-Updater")
	if target == feedURL {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("Cache-Control", "no-cache")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, feedFailure(ctx)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, ErrNetwork
	}
	return resp, nil
}

func feedFailure(ctx context.Context) error {
	if ctx.Err() == context.Canceled {
		return context.Canceled
	}
	return ErrNetwork
}

func feedVersion(version string) ([3]uint64, bool) {
	var v [3]uint64
	if len(version) > 32 {
		return v, false
	}
	parts := strings.Split(version, ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func feedPackage(version, system, arch string) string {
	if arch != "amd64" && arch != "arm64" {
		return ""
	}
	switch system {
	case "darwin":
		return "Tezos-Baker-" + version + "-macOS.zip"
	case "linux":
		return "tezos-baker_" + version + "_" + arch + ".deb"
	}
	return ""
}

// Check выбирает наибольший допустимый номер среди последних 100 публикаций.
// Канал определяется флагом GitHub, теги у обеих групп имеют вид vX.Y.Z.
func Check(ctx context.Context, current string, includePreviews bool) (Release, error) {
	return feedCheck(ctx, feedClient, current, includePreviews)
}

func feedCheck(ctx context.Context, client *http.Client, current string, includePreviews bool) (Release, error) {
	best, ok := feedVersion(current)
	if !ok {
		return Release{}, ErrIntegrity
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := feedGet(ctx, client, feedURL)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	const maxList = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxList+1))
	if err != nil || ctx.Err() != nil {
		return Release{}, feedFailure(ctx)
	}
	var rows []feedRecord
	if len(data) > maxList || json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > 100 {
		return Release{}, ErrIntegrity
	}
	var latest *feedRecord
	for i := range rows {
		row := &rows[i]
		if row.Tag == "" || row.Draft == nil || row.Prerelease == nil {
			return Release{}, ErrIntegrity
		}
		if *row.Draft || *row.Prerelease && !includePreviews {
			continue
		}
		tag, ok := strings.CutPrefix(row.Tag, "v")
		if !ok {
			continue
		}
		v, ok := feedVersion(tag)
		if ok && slices.Compare(v[:], best[:]) > 0 {
			best, latest = v, row
		}
	}
	if latest == nil {
		return Release{}, nil
	}
	version := latest.Tag[1:]
	name := feedPackage(version, runtime.GOOS, runtime.GOARCH)
	pkg, ok := latest.find(name, maxPackageSize)
	sums, valid := latest.find(feedSums, maxSumsSize)
	if name == "" || !ok || !valid {
		return Release{}, ErrIntegrity
	}
	return Release{Version: version, Name: name, Size: pkg.Size, SHA256: pkg.Digest, Preview: *latest.Prerelease,
		sumsHash: sums.Digest, sumsSize: sums.Size}, nil
}

func (r feedRecord) find(name string, limit int64) (feedAsset, bool) {
	var result feedAsset
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		if result.Name != "" || a.State != "uploaded" || a.Size < 1 || a.Size > limit || !ok || !feedHash.MatchString(digest) ||
			a.URL != feedBase+r.Tag[1:]+"/"+name {
			return feedAsset{}, false
		}
		result = a
		result.Digest = digest
	}
	return result, result.Name != ""
}
