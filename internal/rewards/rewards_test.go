package rewards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Public burn address, all responses use an in-memory transport.
const address = "tz1burnburnburnburnburnburnburjAYjjX"
const nowText = "2026-12-19T10:00:00Z"

var now, _ = time.Parse(time.RFC3339, nowText)

type responder func(*http.Request) (*http.Response, error)

func (f responder) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func response(body string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

const head = `{"chainId":"NetXdQprcVkpaWU","level":102,"knownLevel":103,"cycle":3,"timestamp":"2026-12-19T09:59:54Z"}`
const cycles = `[
   {"index":4,"lastLevel":200,"endTime":"2026-12-21T09:00:00Z"},
   {"index":3,"lastLevel":150,"endTime":"2026-12-20T09:00:00Z"},
   {"index":2,"lastLevel":100,"endTime":"2026-12-19T09:00:00Z"},
   {"index":1,"lastLevel":50,"endTime":"2026-12-18T09:00:00Z"},
   {"index":0,"lastLevel":1,"endTime":"2026-10-19T09:00:00Z"}
]`

func reward(index int64) map[string]int64 {
	return map[string]int64{
		"cycle":                 index,
		"blockRewardsDelegated": 1, "blockRewardsStakedOwn": 2, "blockRewardsStakedEdge": 3,
		"attestationRewardsDelegated": 4, "attestationRewardsStakedOwn": 5, "attestationRewardsStakedEdge": 6,
		"dalAttestationRewardsDelegated": 7, "dalAttestationRewardsStakedOwn": 8, "dalAttestationRewardsStakedEdge": 9,
		"nonceRevelationRewardsDelegated": 10, "nonceRevelationRewardsStakedOwn": 11, "nonceRevelationRewardsStakedEdge": 12,
		"vdfRevelationRewardsDelegated": 13, "vdfRevelationRewardsStakedOwn": 14, "vdfRevelationRewardsStakedEdge": 15,
		"endorsementRewardsDelegated": 1000, "blockFees": 1000, "doubleBakingLosses": 1000, "blockRewardsStakedShared": 1000,
		"futureBlockRewardsDelegated": 1000, "doubleBakingRewards": 1000,
	}
}

func TestFetch(t *testing.T) {
	for _, tc := range []struct{ network, host, id string }{
		{"mainnet", "api.tzkt.io", "NetXdQprcVkpaWU"},
		{"shadownet", "api.shadownet.tzkt.io", "NetXsqzbfFenSTS"},
	} {
		t.Run(tc.network, func(t *testing.T) {
			requests := 0
			cl := &http.Client{Transport: responder(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != tc.host || r.URL.User != nil || r.Body != nil {
					t.Fatalf("invalid request %v", r.URL)
				}
				requests++
				q := r.URL.Query()
				switch requests {
				case 1:
					if r.URL.RequestURI() != "/v1/head" {
						t.Fatal(r.URL)
					}
					return response(strings.Replace(head, "NetXdQprcVkpaWU", tc.id, 1))
				case 2:
					if r.URL.Path != "/v1/cycles" || q.Get("sort.desc") != "index" || q.Get("select.fields") != "index,lastLevel,endTime" {
						t.Fatal(r.URL)
					}
					return response(cycles)
				case 3:
					if r.URL.Path != "/v1/rewards/bakers/"+address || q.Get("cycle.ge") != "1" || q.Get("cycle.le") != "2" || q.Get("sort.desc") != "cycle" || q.Get("limit") != "128" {
						t.Fatal(r.URL)
					}
					selected := strings.Split(q.Get("select.fields"), ",")
					if len(selected) != 22 {
						t.Fatalf("invalid selection %v", selected)
					}
					r2, r1 := reward(2), reward(1)
					for key, value := range map[string]int64{
						"ownStakedBalance": 800, "attestations": 73, "missedAttestations": 2,
						"missedBlockRewards": 12, "missedAttestationRewards": 9, "missedDalAttestationRewards": 4,
					} {
						r2[key] = value
					}
					seen := map[string]bool{}
					for _, key := range selected {
						if val, ok := r2[key]; !ok || val >= 1000 || seen[key] {
							t.Fatalf("bad field %s", key)
						}
						seen[key] = true
					}
					r2["blockRewardsStakedOwn"] += 1000000
					data, err := json.Marshal([]map[string]int64{r2, r1})
					if err != nil {
						t.Fatal(err)
					}
					return response(string(data))
				default:
					t.Fatalf("extra request %v", r.URL)
				}
				return nil, nil
			})}
			got, err := fetch(t.Context(), cl, tc.network, address, now)
			want := []Sample{
				{Time: now.Add(-25 * time.Hour).Unix(), Amount: 120, Cycle: 1, Own: 40, Edge: 45, Delegated: 35,
					Blocks: 6, Attestations: 15, DAL: 24, Revelations: 75},
				{Time: now.Add(-time.Hour).Unix(), Amount: 1000120, Cycle: 2, Own: 1000040, Edge: 45, Delegated: 35,
					Blocks: 1000006, Attestations: 15, DAL: 24, Revelations: 75, OwnStake: new(int64(800)),
					Attested: new(int64(73)), MissedAttestations: new(int64(2)), Missed: new(int64(25))},
			}
			if err != nil || requests != 3 || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, %v in %d requests", got, err, requests)
			}
		})
	}
}

func TestRewardShares(t *testing.T) {
	// Разные комиссии в двух циклах с одинаковой общей наградой внешнего стейка.
	// Часть стейкера и комиссия за операции не входят в доход бейкера.
	var rows []map[string]*int64
	for i, edge := range []int64{0, 100000} {
		row := reward(int64(i))
		for _, k := range fields {
			row[k] = 0
		}
		row["blockRewardsStakedShared"] = 1000000 - edge
		row["blockRewardsStakedEdge"] = edge
		row["dalAttestationRewardsStakedOwn"] = 1
		row["nonceRevelationRewardsDelegated"] = 2
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		var parsed map[string]*int64
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, parsed)
	}
	got, err := samples(rows, map[int64]int64{0: 42, 1: 43})
	want := []Sample{
		{Time: 42, Cycle: 0, Amount: 3, Own: 1, Edge: 0, Delegated: 2, DAL: 1, Revelations: 2},
		{Time: 43, Cycle: 1, Amount: 100003, Own: 1, Edge: 100000, Delegated: 2, Blocks: 100000, DAL: 1, Revelations: 2},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v, want %v", got, err, want)
	}
}

func TestAnalyticsAbsentAndZero(t *testing.T) {
	first, second := reward(1), reward(2)
	for _, k := range strings.Split(analyticsFields, ",") {
		first[k], second[k] = 0, 0
	}
	delete(second, "missedDalAttestationRewards")
	second["missedBlockRewards"] = 20
	second["missedBlockFees"] = 10
	delete(second, "ownStakedBalance")
	delete(second, "missedAttestations")
	data, _ := json.Marshal([]map[string]int64{first, second})
	var rows []map[string]*int64
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	got, err := samples(rows, map[int64]int64{1: 1, 2: 2})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, p := range []*int64{got[0].OwnStake, got[0].Attested, got[0].MissedAttestations, got[0].Missed, got[1].Attested} {
		if p == nil || *p != 0 {
			t.Fatal("expected explicit zero")
		}
	}
	if got[1].Missed != nil || got[1].OwnStake != nil || got[1].MissedAttestations != nil {
		t.Fatalf("expected unknowns for missing fields, got %+v", got[1])
	}
	for _, row := range got {
		if row.Amount != 120 || row.Amount != row.Blocks+row.Attestations+row.DAL+row.Revelations {
			t.Fatalf("source mismatch %+v", row)
		}
	}
}

func TestFetchGuardrails(t *testing.T) {
	tests := []struct {
		name, network, addr string
		replies             []string
		want                error
	}{
		{"network", "unknown", address, nil, ErrNetwork},
		{"address", "mainnet", "../invalid", nil, ErrInvalid},
		{"wrong chain", "shadownet", address, []string{head}, ErrNetwork},
		{"index delay", "mainnet", address, []string{strings.Replace(head, "103", "111", 1)}, ErrStale},
		{"old", "mainnet", address, []string{strings.Replace(head, "09:59", "09:40", 1)}, ErrStale},
		{"future", "mainnet", address, []string{strings.Replace(head, "09:59", "10:10", 1)}, ErrStale},
		{"missing cycle", "mainnet", address, []string{strings.Replace(head, `"cycle":3`, `"cycle":null`, 1)}, ErrInvalid},
		{"truncated", "mainnet", address, []string{head, "[]"}, ErrStale},
		{"duplicate cycles", "mainnet", address, []string{head, strings.Replace(cycles, `"index":1`, `"index":2`, 1)}, ErrInvalid},
		{"missing boundary", "mainnet", address, []string{head, strings.Replace(cycles, "2026-12-18", "2026-12-20", 1)}, ErrInvalid},
		{"no history", "mainnet", address, []string{head, cycles, "[]"}, nil},
		{"bad json", "mainnet", address, []string{head, cycles, "{"}, ErrInvalid},
		{"null replies", "mainnet", address, []string{head, cycles, "null"}, ErrInvalid},
		{"bad row", "mainnet", address, []string{head, cycles, `[{"cycle":2}]`}, ErrInvalid},
		{"payload", "mainnet", address, []string{head, cycles, "[]" + strings.Repeat(" ", 1<<20)}, ErrInvalid},
		{"rate limit", "mainnet", address, []string{head, cycles, "429"}, ErrUnavailable},
		{"no redirect", "mainnet", address, []string{head, cycles, "302"}, ErrUnavailable},
		{"transport", "mainnet", address, []string{head, cycles, "offline"}, ErrUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			cl := &http.Client{CheckRedirect: client.CheckRedirect, Transport: responder(func(req *http.Request) (*http.Response, error) {
				if requests >= len(tc.replies) {
					t.Fatalf("unexpected request %v", req.URL)
				}
				reply := tc.replies[requests]
				requests++
				switch reply {
				case "429":
					return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
				case "302":
					return &http.Response{StatusCode: 302, Body: http.NoBody, Header: http.Header{"Location": {"https://example.invalid"}}}, nil
				case "offline":
					return nil, fmt.Errorf("offline %s", req.URL)
				}
				return response(reply)
			})}
			got, err := fetch(t.Context(), cl, tc.network, tc.addr, now)
			if !errors.Is(err, tc.want) || requests != len(tc.replies) || len(got) != 0 || (err == nil) == (got == nil) {
				t.Fatalf("result %v err %v requests %d", got, err, requests)
			}
			if err != nil && strings.Contains(err.Error(), address) {
				t.Fatal("address leaked")
			}
		})
	}
}

func TestCancelBeforeAddressRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cl := &http.Client{Transport: responder(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v1/head":
			return response(head)
		case "/v1/cycles":
			cancel()
			return response(cycles)
		default:
			t.Fatal("address request after cancellation")
			return nil, nil
		}
	})}
	if got, err := fetch(ctx, cl, "mainnet", address, now); err != ErrUnavailable || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestWaitForFinality(t *testing.T) {
	var h indexedHead
	var c []cycle
	if json.Unmarshal([]byte(head), &h) != nil || json.Unmarshal([]byte(cycles), &c) != nil {
		t.Fatal("fixture")
	}
	h.Level = 101
	closed, first, last, err := completed(c, h, now.Add(-history))
	if err != nil || len(closed) != 1 || first != 1 || last != 1 {
		t.Fatalf("unexpected bounds %v, %d %d %v", closed, first, last, err)
	}
}

func TestRejectInvalidTotals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		update func(a, b map[string]int64)
	}{
		{"duplicate", func(a, b map[string]int64) { a["cycle"] = 2 }},
		{"wrong cycle", func(a, b map[string]int64) { a["cycle"] = 3 }},
		{"missing", func(a, b map[string]int64) { delete(a, "attestationRewardsStakedOwn") }},
		{"negative", func(a, b map[string]int64) { a["blockRewardsStakedOwn"] = -1 }},
		{"unsafe total", func(a, b map[string]int64) { b["blockRewardsStakedOwn"] = maxSafe - 120 }},
		{"negative historical stake", func(a, b map[string]int64) { a["ownStakedBalance"] = -1 }},
		{"unsafe historical stake", func(a, b map[string]int64) { b["ownStakedBalance"] = maxSafe + 1 }},
		{"negative missed", func(a, b map[string]int64) { a["missedBlockRewards"] = -1 }},
		{"negative slots", func(a, b map[string]int64) { b["missedAttestations"] = -1 }},
		{"unsafe slots", func(a, b map[string]int64) { a["attestations"], b["missedAttestations"] = maxSafe, 1 }},
		{"unsafe missed", func(a, b map[string]int64) {
			a["missedBlockRewards"], a["missedAttestationRewards"], a["missedDalAttestationRewards"] = maxSafe, 0, 0
			b["missedBlockRewards"], b["missedAttestationRewards"], b["missedDalAttestationRewards"] = 0, 0, 1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := reward(1), reward(2)
			tc.update(a, b)
			data, _ := json.Marshal([]map[string]int64{a, b})
			var rows []map[string]*int64
			if err := json.Unmarshal(data, &rows); err != nil {
				t.Fatal(err)
			}
			got, err := samples(rows, map[int64]int64{1: 1, 2: 2})
			if got != nil || err != ErrInvalid {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}
