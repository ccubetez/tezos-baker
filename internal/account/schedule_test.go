package account

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"baker/internal/octez"
)

func TestCalendarDistinctDuties(t *testing.T) {
	clock := time.Date(2026, 12, 15, 8, 22, 0, 0, time.UTC)
	data := map[string]string{
		"/helpers/attestation_rights": fmt.Sprintf(`[
   {"level":400,"delegates":[{"delegate":%q}]},
   {"level":402,"delegates":[{"delegate":%q}]},
   {"level":407,"delegates":[{"delegate":%q}]},
   {"level":405,"estimated_time":"2026-12-15T08:22:30Z","delegates":[{"delegate":%q}]}
  ]`, testAddr, testKey, testAddr, testAddr),
		"/helpers/baking_rights": fmt.Sprintf(`[
   {"level":417,"round":0,"delegate":%q},
   {"level":401,"round":0,"delegate":%q},
   {"level":416,"round":0,"delegate":%q},
   {"level":402,"round":2,"delegate":%q},
   {"level":402,"round":1,"estimated_time":"2026-12-15T08:22:18Z","delegate":%q},
   {"level":408,"round":0,"estimated_time":"2026-12-15T08:22:48Z","delegate":%q},
   {"level":403,"round":2,"delegate":%q}
  ]`, testAddr, testKey, testAddr, testAddr, testAddr, testAddr, testAddr),
	}
	r, err := Inspect(t.Context(), fixture(t, data), testAddr)
	if err != nil || r.NextKind != "reserve" || r.NextRound != 1 || r.NextTime != clock.Unix()+18 || r.NextLevel != 402 ||
		r.Attestation != (Duty{Level: 405, Time: clock.Unix() + 30}) ||
		r.Baking != (Duty{Level: 408, Time: clock.Unix() + 48}) ||
		r.Reserve != (Duty{Level: 402, Round: 1, Time: clock.Unix() + 18}) {
		t.Fatal(err, r)
	}
	data["/helpers/attestation_rights"] = `null`
	data["/helpers/baking_rights"] = fmt.Sprintf(`[{"level":401,"round":0,"estimated_time":"2026-12-15T08:21:54Z","delegate":%q}]`, testAddr)
	r, err = Inspect(t.Context(), fixture(t, data), testAddr)
	if err != nil || r.Baking != (Duty{Level: 401}) || r.NextTime != 0 || r.Attestation != (Duty{}) || r.Reserve != (Duty{}) {
		t.Fatal(err, r)
	}
}

func scheduleFixture(phase string) map[string]string {
	data := governanceFixture(phase)
	data[walletBlock+"/protocols"] = testProtocols
	data[walletCycle] = `{"level":16321683,"cycle":1449,"cycle_position":1394}`
	data[walletConstants] = `{"minimal_block_delay":"6","blocks_per_cycle":14400}`
	// 1394 + 157005 = 158399, последний блок одиннадцатого цикла.
	for delta := 2; delta <= 8; delta++ {
		actor := strconv.Quote(testKey)
		switch delta {
		case 2:
			actor = strconv.Quote(testAddr)
		case 8:
			actor = fmt.Sprintf(`{"delegate":%q,"consensus_key":%q}`, testAddr, testKey)
		}
		data[fmt.Sprintf("%s~%d/metadata", walletBlock, delta)] = fmt.Sprintf(`{"protocol":%q,"level_info":{"level":%d},"proposer":%q,"baker_consensus_key":%q,"baker":%s}`, BindProtocol, 16321683-delta, testAddr, testAddr, actor)
	}
	return data
}

func TestScheduleAdoptionAndFinalizedBlocks(t *testing.T) {
	data := scheduleFixture("adoption")
	// Эти RPC относятся к подробному экрану голосования и при фоновом опросе не нужны.
	delete(data, govRoot+"total_voting_power")
	delete(data, govRoot+"current_quorum")
	delete(data, govInfo)
	s, err := InspectSchedule(t.Context(), walletRPC(t, data), testAddr)
	if err != nil || s.Protocol != BindProtocol || s.Address != testAddr || s.Level != 16321683 || s.HeadTime.IsZero() ||
		s.BlockDelay != 6 || s.Cycle != 1449 || s.BlocksPerCycle != 14400 || s.CyclePosition != 1394 ||
		s.Period != 189 || s.Remaining != 157005 || s.Phase != "adoption" ||
		s.Proposal != govCandidateB || s.ActivationLevel != s.Level+s.Remaining ||
		!s.BakedChecked || !slices.Equal(s.Baked, []int64{s.Level - 8, s.Level - 2}) {
		t.Fatalf("schedule %+v, %v", s, err)
	}
}

func TestScheduleNetworkOnly(t *testing.T) {
	for _, phase := range []string{"proposal", "exploration", "cooldown", "promotion", "adoption"} {
		data := scheduleFixture(phase)
		for delta := 2; delta <= 8; delta++ {
			delete(data, fmt.Sprintf("%s~%d/metadata", walletBlock, delta))
		}
		hash := govCandidateB
		if phase == "proposal" {
			delete(data, govRoot+"current_proposal")
			hash = ""
		}
		data[walletCycle] = `{"level":16321683,"cycle":1449,"cycle_position":14399}`
		data[govRoot+"current_period"] = fmt.Sprintf(`{"voting_period":{"index":189,"kind":%q},"position":43199,"remaining":14400}`, phase)
		s, err := InspectSchedule(t.Context(), walletRPC(t, data), "")
		if err != nil || s.Phase != phase || s.Proposal != hash || s.CyclePosition != 14399 || s.BlocksPerCycle != 14400 || s.BakedChecked || len(s.Baked) != 0 || s.Address != "" || (s.ActivationLevel > 0) != (phase == "adoption") {
			t.Fatal(s, err)
		}
		if s.Level-s.CyclePosition+s.BlocksPerCycle != s.Level+1 {
			t.Fatal("cycle starts next block")
		}
	}
}

func TestSchedulePartial(t *testing.T) {
	for _, tc := range []struct {
		name, path, body                                string
		hasClock, hasPeriod, hasProposal, hasActivation bool
	}{
		{"wrong head", walletCycle, `{"level":16321684,"cycle":0,"cycle_position":0}`, false, true, true, true},
		{"invalid position", walletCycle, `{"level":16321683,"cycle":10,"cycle_position":14400}`, false, true, true, true},
		{"inconsistent activation", walletCycle, `{"level":16321683,"cycle":1449,"cycle_position":1395}`, true, true, true, false},
		{"no clock", walletConstants, `{}`, false, true, true, true},
		{"transition", govRoot + "current_period", `{"voting_period":{"index":190,"kind":"adoption"},"position":19699,"remaining":0}`, true, false, false, false},
		{"unknown phase", govRoot + "current_period", `{"voting_period":{"index":190,"kind":"next"},"position":9,"remaining":99}`, true, false, false, false},
		{"no candidate", govRoot + "current_proposal", `null`, true, true, false, false},
		{"invalid candidate", govRoot + "current_proposal", strconv.Quote(blockHash), true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := scheduleFixture("adoption")
			data[tc.path] = tc.body
			s, err := InspectSchedule(t.Context(), walletRPC(t, data), testAddr)
			if err != nil || !s.BakedChecked || (s.BlocksPerCycle > 0) != tc.hasClock || (s.Phase != "") != tc.hasPeriod || (s.Proposal != "") != tc.hasProposal || (s.ActivationLevel > 0) != tc.hasActivation {
				t.Fatal(s, err)
			}
		})
	}
}

func TestScheduleSkipBadMetadata(t *testing.T) {
	data := scheduleFixture("exploration")
	delete(data, walletBlock+"~2/metadata")
	data[walletBlock+"~3/metadata"] = fmt.Sprintf(`{"protocol":%q,"level_info":{"level":1},"baker":%q}`, BindProtocol, testAddr)
	data[walletBlock+"~4/metadata"] = fmt.Sprintf(`{"protocol":%q,"level_info":{"level":16321679},"baker":%q}`, govCandidateA, testAddr)
	data[walletBlock+"~5/metadata"] = fmt.Sprintf(`{"protocol":%q,"level_info":{"level":16321678},"baker":{"consensus_key":%q}}`, BindProtocol, testAddr)
	data[walletBlock+"~6/metadata"] = fmt.Sprintf(`{"protocol":%q,"level_info":{"level":16321677},"baker":null}`, BindProtocol)
	// Ни номер блока, ни право, ни proposer или baker_consensus_key не доказывают создание блока.
	port := loopback(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write attempt")
		}
		path := r.URL.RequestURI()
		if data[path] != "" {
			fmt.Fprint(w, data[path])
			return
		}
		if path != walletBlock+"~2/metadata" && path != "/chains/main/chain_id" && path != "/chains/main/blocks/genesis/hash" {
			t.Errorf("unexpected path %s", path)
		}
		testNetwork(w, r)
	})
	s, err := InspectSchedule(t.Context(), port, testAddr)
	if err != nil || s.BakedChecked || !slices.Equal(s.Baked, []int64{16321675}) || s.Phase != "exploration" || s.ActivationLevel != 0 {
		t.Fatal(s, err)
	}
}

func TestScheduleIdentityAndFreshness(t *testing.T) {
	for path, body := range map[string]string{
		"/chains/main/chain_id":            `"other"`,
		"/chains/main/blocks/genesis/hash": `"other"`,
		walletBlock + "/protocols":         fmt.Sprintf(`{"protocol":%q,"next_protocol":%q}`, BindProtocol, govCandidateA),
		walletHead:                         fmt.Sprintf(`{"protocol":%q,"chain_id":%q,"hash":%q,"level":16321683,"timestamp":%q}`, BindProtocol, octez.ChainID, blockHash, time.Now().Add(-2*time.Minute).UTC().Format(time.RFC3339)),
	} {
		data := scheduleFixture("adoption")
		data[path] = body
		if s, err := InspectSchedule(t.Context(), walletRPC(t, data), testAddr); err == nil || s.Level != 0 {
			t.Fatal(path, s, err)
		}
	}
	port := walletRPC(t, scheduleFixture("adoption"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := InspectSchedule(ctx, port, testAddr); err == nil {
		t.Fatal("cancelled")
	}
	if _, err := InspectSchedule(t.Context(), 0, testAddr); err == nil {
		t.Fatal("port")
	}
	if _, err := InspectSchedule(t.Context(), port, "invalid"); err == nil {
		t.Fatal("manager")
	}
}
