package rewards

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"

	"math/big"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const payoutCycle = `{"index":2,"lastLevel":100,"endTime":"2026-12-19T09:00:00Z"}`
const payoutUser = "tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY"
const payoutKT = "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton"

type payoutReply map[string]any

func payoutExample() payoutReply {
	return payoutReply{
		"cycle": 2, "ownDelegatedBalance": 2, "externalDelegatedBalance": 8, "delegatorsCount": 2,
		"blockRewardsDelegated": 100, "attestationRewardsDelegated": 300, "dalAttestationRewardsDelegated": 200,
		"nonceRevelationRewardsDelegated": 150, "vdfRevelationRewardsDelegated": 251,
		"blockFees": 1200, "blockRewardsStakedShared": 2000, "blockRewardsStakedEdge": 400,
		"endorsementRewardsDelegated": 300, "futureBlocks": 100,
		"stakers":       []payoutReply{{"address": payoutUser, "stakedBalance": 2000}},
		"actualStakers": []payoutReply{{"address": payoutUser, "rewards": 1800}},
		// Три строки при счётчике 2 допускаются для оставшегося unstake.
		"delegators": []payoutReply{
			{"address": payoutUser, "delegatedBalance": 5, "emptied": true},
			{"address": payoutKT, "delegatedBalance": 3},
			{"address": "tz1PNv89mrNEwFfiUC2kfBNPqw3UmsgstcEX", "delegatedBalance": 0},
		},
	}
}

func payoutBody(data any) string {
	body, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	return string(body)
}

func splitClient(t *testing.T, network, refs string, split func(int) string) *http.Client {
	t.Helper()
	return &http.Client{Transport: responder(func(r *http.Request) (*http.Response, error) {
		host, id := "api.tzkt.io", "NetXdQprcVkpaWU"
		if network == "shadownet" {
			host, id = "api.shadownet.tzkt.io", "NetXsqzbfFenSTS"
		}
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != host || r.Body != nil || r.URL.User != nil {
			t.Fatalf("unexpected request %v", r.URL)
		}
		switch r.URL.Path {
		case "/v1/head":
			return response(strings.Replace(head, "NetXdQprcVkpaWU", id, 1))
		case "/v1/cycles/2":
			return response(payoutCycle)
		case "/v1/delegates/" + address:
			return response(`{"type":"delegate","address":"` + address + `"}`)
		case "/v1/rewards/bakers/" + address:
			if q := r.URL.Query(); q.Get("limit") != "2" || q.Get("cycle") != "2" || q.Get("select.fields") != payoutFields {
				t.Fatalf("bad query %v", q)
			}
			return response(refs)
		case "/v1/rewards/split/" + address + "/2":
			q := r.URL.Query()
			offset, err := strconv.Atoi(q.Get("offset"))
			if err != nil || q.Get("limit") != strconv.Itoa(payoutPage) && !(refs == "[]" && q.Get("limit") == "1") {
				t.Fatalf("bad pagination %v", q)
			}
			body := split(offset)
			res, err := response(body)
			if body == "204" {
				res.StatusCode = 204
			}
			if body == "503" {
				res.StatusCode = 503
			}
			return res, err
		default:
			t.Fatalf("unexpected path %v", r.URL)
			return nil, ErrInvalid
		}
	})}
}

func TestPayoutCycle(t *testing.T) {
	for _, net := range []string{"mainnet", "shadownet"} {
		page := payoutExample()
		delete(page, "delegators")
		cl := splitClient(t, net, payoutBody([]payoutReply{page}), func(offset int) string {
			if offset != 0 {
				t.Fatal("unexpected page")
			}
			return payoutBody(payoutExample())
		})
		got, err := calculate(t.Context(), cl, net, address, 2, 525, now)
		want := Split{Cycle: 2, FeeBPS: 525, Pool: 1001, Own: 201, Gross: 800, Fee: 41, Net: 759, Rows: []Share{
			{Address: payoutKT, Delegated: 3, Gross: 300, Fee: 15, Net: 285, Manual: true},
			{Address: payoutUser, Delegated: 5, Gross: 500, Fee: 26, Net: 474},
		}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %+v %v", net, got, err)
		}
		for _, fee := range []int64{0, 10000} {
			s, err := calculate(t.Context(), cl, net, address, 2, fee, now)
			if err != nil || s.Fee != s.Gross*fee/10000 || s.Net != s.Gross-s.Fee {
				t.Fatal(fee, s, err)
			}
		}
	}
}

func TestPayoutInvalid(t *testing.T) {
	for _, kind := range []string{"cycle", "fee", "network", "empty", "missing", "null", "negative", "overflow", "totals", "count", "self", "duplicated", "checksum", "contract", "unknown amount", "too much", "too little", "rows", "unavailable"} {
		t.Run(kind, func(t *testing.T) {
			page := payoutExample()
			rows := page["delegators"].([]payoutReply)
			switch kind {
			case "cycle":
				page["cycle"] = 3
			case "empty":
				page["delegators"] = nil
			case "missing":
				delete(page, "blockRewardsDelegated")
			case "null":
				page["delegatorsCount"] = nil
			case "negative":
				page["ownDelegatedBalance"] = -1
			case "overflow":
				page["attestationRewardsDelegated"] = int64(maxSafe)
			case "count":
				page["delegatorsCount"] = 4
			case "self":
				rows[0]["address"] = address
			case "duplicated":
				rows[0]["address"] = payoutKT
			case "checksum":
				rows[0]["address"] = payoutUser[:35] + "1"
			case "contract":
				rows[1]["address"] = payoutKT[:35] + "2"
			case "unknown amount":
				delete(rows[1], "delegatedBalance")
			case "too much":
				rows[0]["delegatedBalance"] = 6
			case "too little":
				rows[0]["delegatedBalance"] = 4
			case "rows":
				rows[2]["delegatedBalance"] = -1
			}
			refs := payoutBody([]payoutReply{page})
			if kind == "totals" {
				page["blockRewardsDelegated"] = 99
				page["attestationRewardsDelegated"] = 301
			}
			cl := splitClient(t, "mainnet", refs, func(int) string {
				if kind == "unavailable" {
					return "503"
				}
				return payoutBody(page)
			})
			fee := int64(100)
			if kind == "fee" {
				fee = 10001
			}
			net := "mainnet"
			if kind == "network" {
				net = "testnet"
			}
			got, err := calculate(t.Context(), cl, net, address, 2, fee, now)
			if err == nil || !reflect.DeepEqual(got, Split{}) {
				t.Fatal(got, err)
			}
		})
	}
}

func TestPayoutZero(t *testing.T) {
	for _, body := range []string{"204", "[]", "503", payoutBody(payoutExample())} {
		cl := splitClient(t, "mainnet", "[]", func(int) string { return body })
		got, err := calculate(t.Context(), cl, "mainnet", address, 2, 550, now)
		if body == "204" {
			if err != nil || got.Cycle != 2 || got.FeeBPS != 550 || got.Pool != 0 || len(got.Rows) != 0 {
				t.Fatal(got, err)
			}
		} else if err == nil {
			t.Fatal("unconfirmed zero", body)
		}
	}
	page := payoutExample()
	page["delegators"] = []payoutReply{}
	page["externalDelegatedBalance"] = 0
	page["delegatorsCount"] = 0
	cl := splitClient(t, "mainnet", payoutBody([]payoutReply{page}), func(int) string { return payoutBody(page) })
	got, err := calculate(t.Context(), cl, "mainnet", address, 2, 1000, now)
	if err != nil || got.Pool != 1001 || got.Own != 1001 || got.Fee != 0 || got.Net != 0 || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
}

func TestPayoutFinalityAndPrivacy(t *testing.T) {
	for _, tc := range []struct {
		header, cycle string
		want          error
	}{
		{strings.Replace(head, "2026-12-19", "2026-12-18", 1), payoutCycle, ErrStale},
		{strings.Replace(head, `"cycle":3`, `"cycle":2`, 1), payoutCycle, ErrNotFinal},
		{head, strings.Replace(payoutCycle, "100", "101", 1), ErrNotFinal},
		{head, strings.Replace(payoutCycle, `"index":2`, `"index":1`, 1), ErrInvalid},
		{strings.Replace(head, "NetXdQprcVkpaWU", "NetXsqzbfFenSTS", 1), payoutCycle, ErrNetwork},
	} {
		cl := &http.Client{Transport: responder(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1/head":
				return response(tc.header)
			case "/v1/cycles/2":
				return response(tc.cycle)
			default:
				t.Fatalf("unexpected address disclosure: %s", r.URL)
				return nil, ErrInvalid
			}
		})}
		if _, err := calculate(t.Context(), cl, "mainnet", address, 2, 0, now); err != tc.want {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Calculate(ctx, "mainnet", address, 2, 0); err != ErrUnavailable {
		t.Fatal(err)
	}
}

func TestFloorShare(t *testing.T) {
	for _, args := range [][3]int64{{maxSafe, maxSafe - 10, maxSafe}, {maxSafe, 9999, 10000}, {maxSafe, 10000, 10000}, {maxSafe - 7, 1, maxSafe}, {2, 1, 3}} {
		a, b, c := args[0], args[1], args[2]
		want := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
		want.Div(want, big.NewInt(c))
		if got := floorShare(a, b, c); got != want.Int64() {
			t.Fatalf("%v: %v vs %v", args, got, want)
		}
	}
}

// Для тестов пагинации нужны уникальные корректные адреса без реальных кошельков.
func payoutAddress(i int) string {
	b := make([]byte, 23)
	copy(b, []byte{6, 161, 159})
	binary.BigEndian.PutUint32(b[19:], uint32(i))
	sum := sha256.Sum256(b)
	sum = sha256.Sum256(sum[:])
	n := new(big.Int).SetBytes(append(b, sum[:4]...))
	m, r := big.NewInt(58), new(big.Int)
	var v []byte
	for n.Sign() > 0 {
		n.QuoRem(n, m, r)
		v = append(v, "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"[r.Int64()])
	}
	slices.Reverse(v)
	return string(v)
}

func TestPayoutPagination(t *testing.T) {
	rows := make([]payoutReply, payoutPage+1)
	for i := range rows {
		rows[i] = payoutReply{"address": payoutAddress(i), "delegatedBalance": 1}
	}
	for _, mode := range []string{"valid", "truncated", "repeat", "changed", "excess"} {
		t.Run(mode, func(t *testing.T) {
			page := payoutExample()
			page["delegatorsCount"] = len(rows)
			page["externalDelegatedBalance"] = len(rows)
			page["ownDelegatedBalance"] = 0
			refs := payoutBody([]payoutReply{page})
			calls := 0
			cl := splitClient(t, "mainnet", refs, func(offset int) string {
				calls++
				switch offset {
				case 0:
					page["delegators"] = rows[:payoutPage]
					if mode == "excess" {
						page["delegators"] = rows
					}
				case payoutPage:
					page["delegators"] = rows[payoutPage:]
					switch mode {
					case "truncated":
						page["delegators"] = []payoutReply{}
					case "repeat":
						page["delegators"] = rows[:1]
					case "changed":
						page["ownDelegatedBalance"] = 1
					}
				default:
					t.Fatal("unexpected offset", offset)
				}
				return payoutBody(page)
			})
			got, err := calculate(t.Context(), cl, "mainnet", address, 2, 50, now)
			if mode == "valid" {
				if err != nil || calls != 2 || len(got.Rows) != len(rows) || got.Pool != 1001 || got.Net != 1001 {
					t.Fatal(err, calls, len(got.Rows), got.Net)
				}
			} else if err == nil || len(got.Rows) > 0 {
				t.Fatal("partial payout accepted")
			}
		})
	}
}
