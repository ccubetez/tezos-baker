package rewards

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func rosterClient(t *testing.T, network, header, ref string, page func(int) string) *http.Client {
	t.Helper()
	host := "api.tzkt.io"
	if network == "shadownet" {
		host = "api.shadownet.tzkt.io"
		header = strings.Replace(header, "NetXdQprcVkpaWU", "NetXsqzbfFenSTS", 1)
	}
	return &http.Client{Transport: responder(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != host || r.URL.User != nil || r.Body != nil {
			t.Fatalf("unexpected request %v", r.URL)
		}
		switch r.URL.Path {
		case "/v1/head":
			if r.URL.RawQuery != "" {
				t.Fatalf("address disclosed before chain check: %v", r.URL)
			}
			return response(header)
		case "/v1/delegates/" + address:
			if ref == "" {
				t.Fatal("unexpected delegate request")
			}
			return response(ref)
		case "/v1/accounts":
			q := r.URL.Query()
			cursor, err := strconv.Atoi(q.Get("id.gt"))
			if err != nil || len(q) != 5 || q.Get("sort.asc") != "id" || q.Get("limit") != strconv.Itoa(participantPage) || q.Get("select.fields") != participantFields || q.Get("delegate") != address {
				t.Fatalf("bad query: %v", q)
			}
			body := page(cursor)
			res, err := response(body)
			if body == "429" {
				res.StatusCode = 429
			}
			return res, err
		default:
			t.Fatalf("unexpected path %v", r.URL)
			return nil, ErrInvalid
		}
	})}
}

func rosterRef(count int) string {
	return fmt.Sprintf(`{"type":"delegate","address":"%s","numDelegators":%d}`, address, count)
}

func member(id int) payoutReply {
	return payoutReply{"id": id, "type": "user", "address": payoutAddress(id), "delegate": payoutReply{"address": address}, "balance": 100, "stakedBalance": 40, "unstakedBalance": 15, "delegationTime": "2026-12-19T09:00:00Z"}
}

func TestParticipants(t *testing.T) {
	contract, staker, empty := member(2), member(3), member(4)
	contract["type"], contract["address"], contract["delegationTime"] = "contract", payoutKT, nil
	contract["stakedBalance"], contract["unstakedBalance"] = 0, nil
	staker["balance"] = 55
	empty["balance"], empty["stakedBalance"] = 15, 0
	rows := []payoutReply{member(1), contract, staker, empty}
	for _, net := range []string{"mainnet", "shadownet"} {
		cl := rosterClient(t, net, head, rosterRef(len(rows)), func(id int) string {
			if id != 0 {
				t.Fatalf("unexpected cursor %d", id)
			}
			return payoutBody(rows)
		})
		got, err := participants(t.Context(), cl, net, address, now)
		want := Roster{Time: now.Unix() - 6, Level: 102, Rows: []Participant{
			{Address: payoutAddress(1), Delegated: 45, Staked: 40, Joined: now.Unix() - 3600},
			{Address: payoutKT, Delegated: 100},
			{Address: payoutAddress(3), Staked: 40, Joined: now.Unix() - 3600},
		}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %+v %v", net, got, err)
		}
	}
	cl := rosterClient(t, "mainnet", head, rosterRef(0), func(int) string { return "[]" })
	got, err := participants(t.Context(), cl, "mainnet", address, now)
	if err != nil || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
}

func TestParticipantInvalid(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"id", 0}, {"type", "contract"}, {"type", "delegate"}, {"address", address}, {"address", "tz1..."},
		{"delegate", nil}, {"delegate", payoutReply{"address": payoutUser}}, {"balance", nil}, {"balance", -1}, {"balance", maxSafe + 1}, {"balance", 1.25},
		{"stakedBalance", nil}, {"stakedBalance", -2}, {"stakedBalance", 105}, {"unstakedBalance", -1}, {"unstakedBalance", 61},
		{"unstakedBalance", nil}, {"delegationTime", nowText}, {"delegationTime", "2026"},
	} {
		row := member(1)
		row[tc.key] = tc.value
		cl := rosterClient(t, "mainnet", head, rosterRef(1), func(int) string { return payoutBody([]payoutReply{row}) })
		if _, err := participants(t.Context(), cl, "mainnet", address, now); err != ErrInvalid {
			t.Fatalf("accepted %s=%v: %v", tc.key, tc.value, err)
		}
	}
	for _, ref := range []string{"null", "{}", rosterRef(-1), strings.Replace(rosterRef(1), address, payoutUser, 1)} {
		cl := rosterClient(t, "mainnet", head, ref, nil)
		if _, err := participants(t.Context(), cl, "mainnet", address, now); err != ErrInvalid {
			t.Fatal(ref, err)
		}
	}
	limit := rosterClient(t, "mainnet", head, rosterRef(maxDelegators+1), nil)
	if _, err := participants(t.Context(), limit, "mainnet", address, now); err != ErrRosterLimit {
		t.Fatal(err)
	}
	big := member(1)
	big["balance"] = maxSafe
	cl := rosterClient(t, "mainnet", head, rosterRef(2), func(int) string { return payoutBody([]payoutReply{big, member(2)}) })
	if _, err := participants(t.Context(), cl, "mainnet", address, now); err != ErrInvalid {
		t.Fatal("unsafe aggregate accepted")
	}
}

func TestParticipantsPagination(t *testing.T) {
	page := make([]payoutReply, participantPage)
	for i := range page {
		page[i] = member(2*i + 2)
	}
	first := payoutBody(page)
	for _, mode := range []string{"valid", "truncated", "repeatID", "repeatAddress", "null", "rateLimited"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			cl := rosterClient(t, "mainnet", head, rosterRef(len(page)+1), func(cursor int) string {
				calls++
				if calls == 1 && cursor == 0 {
					return first
				}
				if calls != 2 || cursor != 2*len(page) {
					t.Fatalf("bad cursor %d, call %d", cursor, calls)
				}
				r := member(cursor + 1)
				switch mode {
				case "repeatID":
					r["id"] = cursor
				case "repeatAddress":
					r["address"] = payoutAddress(2)
				case "truncated":
					return "[]"
				case "null":
					return "null"
				case "rateLimited":
					return "429"
				}
				return payoutBody([]payoutReply{r})
			})
			got, err := participants(t.Context(), cl, "mainnet", address, now)
			if calls != 2 {
				t.Fatal(calls)
			}
			if mode == "valid" {
				if err != nil || len(got.Rows) != len(page)+1 {
					t.Fatal(len(got.Rows), err)
				}
				return
			}
			want := ErrInvalid
			if mode == "rateLimited" {
				want = ErrUnavailable
			}
			if err != want || !reflect.DeepEqual(got, Roster{}) {
				t.Fatal("partial or corrupt roster", err)
			}
		})
	}
}

func TestParticipantsPrivacy(t *testing.T) {
	for _, tc := range []struct {
		header string
		want   error
	}{
		{strings.Replace(head, "NetXdQprcVkpaWU", "NetXsqzbfFenSTS", 1), ErrNetwork},
		{strings.Replace(head, "2026-12-19", "2026-12-18", 1), ErrStale},
		{strings.Replace(head, "103", "111", 1), ErrStale},
		{strings.Replace(head, "103", "0", 1), ErrInvalid},
	} {
		cl := rosterClient(t, "mainnet", tc.header, "", nil)
		if _, err := participants(t.Context(), cl, "mainnet", address, now); err != tc.want {
			t.Fatal(err)
		}
	}
	cl := &http.Client{Transport: responder(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request %v", r.URL)
		return nil, ErrInvalid
	})}
	if _, err := participants(t.Context(), cl, "testnet", address, now); err != ErrNetwork {
		t.Fatal(err)
	}
	if _, err := participants(t.Context(), cl, "mainnet", "tz1...", now); err != ErrInvalid {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Participants(ctx, "mainnet", address); err != ErrUnavailable {
		t.Fatal(err)
	}
}
