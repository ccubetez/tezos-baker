package account

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/octez"
)

func TestDashboardMetrics(t *testing.T) {
	r, err := Inspect(t.Context(), fixture(t, nil), testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if r.NextKind != "attestation" || r.NextLevel != 402 || r.NextRound != 0 ||
		r.NextTime != time.Date(2026, 12, 15, 8, 23, 0, 0, time.UTC).Unix() ||
		r.DALAttested != 15 || r.DALAttestable != 20 || r.EvidenceLevel != 397 {
		t.Fatalf("dashboard: %+v", r)
	}
	for _, tc := range []struct {
		att, bake, kind string
		level, round    int64
	}{
		{"[]", `[{"level":403,"delegate":"` + testAddr + `","round":1}]`, "reserve", 403, 1},
		{"[]", `[{"level":403,"delegate":"` + testAddr + `","round":0}]`, "baking", 403, 0},
		{`[{"level":401,"delegates":[{"delegate":"` + testAddr + `"}]}]`, `[{"level":401,"delegate":"` + testAddr + `","round":1,"estimated_time":"2026-12-15T08:23:00Z"}]`, "attestation", 401, 0},
		{"[]", "[]", "none", 0, 0},
		{"null", "[]", "", 0, 0},
		{"[]", `[{"level":401,"delegate":"` + testAddr + `"}]`, "", 0, 0},
		{"[{}]", "[]", "", 0, 0},
	} {
		r, err := Inspect(t.Context(), fixture(t, map[string]string{
			"/helpers/attestation_rights":    tc.att,
			"/helpers/baking_rights":         tc.bake,
			"/context/delegates/" + testAddr: `{"dal_participation":{"delegate_attested_dal_slots":2,"delegate_attestable_dal_slots":1}}`,
		}), testAddr)
		if err != nil || r.NextKind != tc.kind || r.NextLevel != tc.level || r.NextRound != tc.round || r.NextTime != 0 ||
			r.DALAttested != -1 || r.DALAttestable != -1 || r.DAL != "" || r.Missed != -1 {
			t.Fatalf("for %+v: %+v, %v", tc, r, err)
		}
	}
}

// Cycle starts at level 1000. At head 1210, block 1208 is finalized
// and includes votes for level 1207. Mock one right per even level.
func cycleReport() Report {
	return Report{Address: testAddr, Delegate: "active", Cycle: 3, Level: 1210,
		CyclePosition: 210, BlocksPerCycle: 240, snapshotHash: blockHash}
}

func totalsFixture(t *testing.T, activation, participation string, rights func([]string) string) int {
	t.Helper()
	return loopback(t, func(w http.ResponseWriter, r *http.Request) {
		const finalized = walletBlock + "~2"
		switch {
		case strings.HasPrefix(r.URL.Path, walletBlock+"~") && strings.HasSuffix(r.URL.Path, "/header"):
			fmt.Fprintf(w, `{"chain_id":%q,"level":998,"hash":%q,"protocol":%q}`, octez.ChainID, blockHash, BindProtocol)
		case r.URL.Path == finalized+"/helpers/all_bakers_attest_activation_level":
			io.WriteString(w, activation)
		case r.URL.Path == finalized+"/helpers/attestation_rights":
			q := r.URL.Query()
			if q.Get("delegate") != testAddr || len(q["level"]) == 0 || len(q["level"]) > rightsBatch {
				t.Errorf("invalid query: %v", q)
			}
			io.WriteString(w, rights(q["level"]))
		case r.URL.Path == finalized+"/context/delegates/"+testAddr+"/participation":
			io.WriteString(w, participation)
		default:
			t.Errorf("unexpected RPC: %s", r.URL)
			http.NotFound(w, r)
		}
	})
}

func right(level string) string {
	return fmt.Sprintf(`{"level":%s,"delegates":[{"delegate":%q,"attesting_power":12}]}`, level, testAddr)
}

func TestAttestationTotalsBackfill(t *testing.T) {
	var requested atomic.Int64
	requested.Store(998)
	port := totalsFixture(t, "null", `{"expected_cycle_activity":50000,"missed_slots":7,"missed_levels":2}`, func(levels []string) string {
		var rows []string
		for _, raw := range levels {
			n, err := strconv.ParseInt(raw, 10, 64)
			want := requested.Add(1)
			if err != nil || n != want {
				t.Errorf("requested %q, want %d", raw, want)
			}
			if n%2 == 0 {
				rows = append(rows, right(raw))
			}
		}
		return "[" + strings.Join(rows, ",") + "]"
	})
	r := cycleReport()
	got, err := AttestationTotals(t.Context(), port, r)
	if !errors.Is(err, ErrTotalsPending) || got != (Totals{}) || requested.Load() != 998+maxBatches*rightsBatch {
		t.Fatalf("partial totals %+v err %v through %d", got, err, requested.Load())
	}
	for _, delta := range []int64{0, 0, 2} {
		r.Level += delta
		r.CyclePosition += delta
		got, err = AttestationTotals(t.Context(), port, r)
		want := Totals{Cycle: 3, Level: r.Level - 2, Assigned: 104 + delta/2, Missed: 2, Successful: 102 + delta/2}
		if err != nil || got != want || requested.Load() != r.Level-3 {
			t.Fatalf("totals %+v, err %v through %d, want %+v", got, err, requested.Load(), want)
		}
	}
}

func TestAttestationTotalsAllBakers(t *testing.T) {
	for _, tc := range []struct {
		rows     string
		assigned int64
	}{
		{"[" + right("999") + "," + right("1000") + "]", 209},
		{"[" + right("1000") + "]", 208},
		{"[" + right("999") + "]", 0},
		{"[]", 0},
	} {
		var calls atomic.Int32
		port := totalsFixture(t, `{"level":1000}`, `{"missed_levels":0}`, func(levels []string) string {
			if strings.Join(levels, ",") != "999,1000" || calls.Add(1) > 1 {
				t.Errorf("unexpected rights query: %v", levels)
			}
			return tc.rows
		})
		r := cycleReport()
		for i := int64(0); i <= 1; i++ {
			want := tc.assigned
			if want > 0 {
				want += i
			}
			got, err := AttestationTotals(t.Context(), port, r)
			if err != nil || got.Assigned != want || got.Successful != want || got.Level != r.Level-2 {
				t.Fatalf("got %+v (%v), want %d", got, err, want)
			}
			r.Level++
			r.CyclePosition++
		}
	}
}

func TestAttestationTotalsRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct{ rows, participation string }{
		{"null", `{"missed_levels":0}`},
		{"[" + right("1000") + "," + right("1000") + "]", `{"missed_levels":0}`},
		{"[" + right("1001") + "]", `{"missed_levels":0}`},
		{"[" + strings.ReplaceAll(right("1000"), testAddr, testKey) + "]", `{"missed_levels":0}`},
		{"[]", `{"missed_levels":1}`},
		{"[]", `{"missed_levels":-1}`},
		{"[]", `{}`},
	} {
		port := totalsFixture(t, `{"level":1000}`, tc.participation, func([]string) string { return tc.rows })
		got, err := AttestationTotals(t.Context(), port, cycleReport())
		if err == nil || got != (Totals{}) {
			t.Fatalf("accepted invalid RPC %+v: %+v, %v", tc, got, err)
		}
	}
	r := cycleReport()
	r.CyclePosition = 2
	if _, err := AttestationTotals(t.Context(), 1234, r); !errors.Is(err, ErrTotalsPending) {
		t.Fatalf("unfinalized start of cycle: %v", err)
	}
}
