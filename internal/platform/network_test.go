package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"baker/internal/octez"
)

const (
	primaryRPC = "rpc.shadownet.teztnets.com"
	backupRPC  = "tezos-shadownet.octez.io"
)

type headTransport func(*http.Request) (*http.Response, error)

func (f headTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func headResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1,
	}
}

func headJSON(level int64, timestamp time.Time) string {
	return fmt.Sprintf(`{"chain_id":%q,"level":%d,"timestamp":%q,"source":"other"}`,
		octez.ChainID, level, timestamp.UTC().Format(time.RFC3339))
}

func TestNetworkHeadFreshRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int64
		var previous string
		rpc := headTransport(func(req *http.Request) (*http.Response, error) {
			if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != primaryRPC || req.URL.Path != headPath {
				t.Errorf("неожиданный запрос %s", req.URL)
			}
			if req.URL.RawQuery == previous || !strings.Contains(req.Header.Get("Cache-Control"), "no-cache") {
				t.Error("повторный запрос может получить старый ответ из кэша")
			}
			previous = req.URL.RawQuery
			return headResponse(headJSON(100+calls.Add(1), time.Now())), nil
		})
		for _, want := range []int64{101, 102} {
			head, err := fetchNetworkHead(t.Context(), rpc)
			if err != nil || head.Level != want || head.Source != primaryRPC || !head.Timestamp.Equal(time.Now()) {
				t.Fatalf("ожидался блок %d, получено %+v, %v", want, head, err)
			}
			time.Sleep(12 * time.Second)
		}
		if calls.Load() != 2 {
			t.Error("лишний запрос к резервному RPC")
		}
	})
}

func TestNetworkHeadInvalid(t *testing.T) {
	now := time.Now()
	valid := headJSON(55, now)
	for name, data := range map[string]string{
		"mainnet":   strings.Replace(valid, octez.ChainID, "NetXdQprcVkpaWU", 1),
		"empty":     "",
		"malformed": valid + "{}",
		"large":     valid + strings.Repeat(" ", maxHeadSize),
		"zero":      headJSON(0, now),
		"negative":  headJSON(-42, now),
		"overflow":  headJSON(1<<31, now),
		"stale":     headJSON(55, now.Add(-65*time.Second)),
		"future":    headJSON(55, now.Add(30*time.Second)),
		"no-time":   strings.Replace(valid, "timestamp", "old", 1),
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			head, err := fetchNetworkHead(t.Context(), headTransport(func(*http.Request) (*http.Response, error) {
				calls.Add(1)
				return headResponse(data), nil
			}))
			if err == nil || head != (NetworkHead{}) || calls.Load() != 2 {
				t.Fatalf("недопустимый ответ, получено %+v, %v, запросов %d", head, err, calls.Load())
			}
		})
	}
}

func TestNetworkHeadCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	head, err := fetchNetworkHead(ctx, headTransport(func(*http.Request) (*http.Response, error) {
		t.Error("отменённый запрос дошёл до RPC")
		return nil, context.Canceled
	}))
	if !errors.Is(err, context.Canceled) || head != (NetworkHead{}) {
		t.Fatalf("ожидалась отмена, получено %+v, %v", head, err)
	}
}

func TestNetworkHeadFallback(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusServiceUnavailable} {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			head, err := fetchNetworkHead(t.Context(), headTransport(func(req *http.Request) (*http.Response, error) {
				res := headResponse(headJSON(7, start))
				switch req.URL.Host {
				case primaryRPC:
					res.StatusCode = status
					res.Header.Set("Location", "https://example.invalid/")
				case backupRPC:
				default:
					t.Errorf("переход на %s запрещён", req.URL)
				}
				return res, nil
			}))
			if err != nil || head.Source != backupRPC || head.Level != 7 || time.Since(start) != 0 {
				t.Fatalf("резервный запрос после HTTP %d не выполнен сразу: %+v, %v", status, head, err)
			}
		})
	}
}

func TestNetworkHeadTimeout(t *testing.T) {
	for _, wait := range []time.Duration{time.Second, publicRPCTimeout, 100 * time.Millisecond} {
		synctest.Test(t, func(t *testing.T) {
			ctx := t.Context()
			if wait < time.Second {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, wait)
				defer cancel()
			}
			start := time.Now()
			head, err := fetchNetworkHead(ctx, headTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == backupRPC && wait == time.Second {
					return headResponse(headJSON(99, time.Now())), nil
				}
				<-req.Context().Done()
				return nil, req.Context().Err()
			}))
			if time.Since(start) != wait {
				t.Fatalf("запрос занял %v вместо %v", time.Since(start), wait)
			}
			if wait == time.Second {
				if err != nil || head.Source != backupRPC {
					t.Fatalf("медленный RPC заблокировал резервный: %+v, %v", head, err)
				}
			} else if !errors.Is(err, context.DeadlineExceeded) || head != (NetworkHead{}) {
				t.Fatalf("нарушен срок ожидания: %+v, %v", head, err)
			}
		})
	}
}

func TestLiveNetworkHead(t *testing.T) {
	if os.Getenv("BAKER_TEST_NETWORK_HEAD") != "1" {
		t.Skip("Для сверки с Shadownet укажите BAKER_TEST_NETWORK_HEAD=1")
	}
	head, err := FetchNetworkHead(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s, блок %d, время %s", head.Source, head.Level, head.Timestamp.UTC())
}
