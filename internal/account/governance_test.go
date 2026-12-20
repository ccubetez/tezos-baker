package account

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"baker/internal/octez"
)

// Ответы голосования Octez 026, в том числе два одновременно
// предложенных протокола с разной поддержкой. Сеть и заголовок тестовые.
const (
	govCandidateA = "PsViennaAZVMmEM7Fm8VfaY6fyRkyLiN7Cv96jM2yJywf24zK1N"
	govCandidateB = "PtViennaBpBo7SqMhW2PbXBeBDnKS4QyyaBb3pQNkAx86WL8Ezc"
	govRoot       = walletBlock + "/votes/"
	govInfo       = walletDelegate + "/voting_info"
	govCount      = govRoot + "proposal_count/" + testAddr
)

func governanceFixture(phase string) map[string]string {
	data := map[string]string{
		walletHead:                     fmt.Sprintf(`{"protocol":%q,"chain_id":%q,"hash":%q,"level":16321683,"timestamp":%q}`, BindProtocol, octez.ChainID, blockHash, time.Now().UTC().Format(time.RFC3339)),
		walletConstants:                `{"minimal_block_delay":"6","max_proposals_per_delegate":20,"max_operations_time_to_live":600,"min_proposal_quorum":500}`,
		govRoot + "current_period":     fmt.Sprintf(`{"voting_period":{"index":189,"kind":%q,"start_position":16277088},"position":44594,"remaining":157005}`, phase),
		govRoot + "current_quorum":     "4998",
		govRoot + "total_voting_power": `"657627160415998"`,
		govRoot + "current_proposal":   strconv.Quote(govCandidateB),
		govInfo:                        `{"voting_power":"575227342264"}`,
	}
	switch phase {
	case "proposal":
		data[govRoot+"current_proposal"] = "null"
		data[govRoot+"proposals"] = fmt.Sprintf(`[[%q,"720692297038"],[%q,"6085615643700"]]`, govCandidateA, govCandidateB)
		data[govInfo] = fmt.Sprintf(`{"voting_power":"575227342264","current_proposals":[%q,%q],"remaining_proposals":18}`, govCandidateB, govCandidateA)
		data[govCount] = "2"
	case "promotion", "exploration":
		data[govRoot+"ballots"] = `{"yay":"600000000000","nay":"900000000000","pass":"575227342264"}`
	}
	return data
}

func TestGovernanceUnregisteredAddress(t *testing.T) {
	data := governanceFixture("proposal")
	data[walletBlock+"/protocols"] = testProtocols
	for _, tc := range []struct {
		contract string
		viewOnly bool
	}{
		{`{"balance":"1"}`, true},
		{`{"balance":"0","delegate":"` + futurePKH + `"}`, true},
		{`{"balance":"1","delegate":"` + testAddr + `"}`, false},
		{`{"balance":"1","delegate":null}`, false},
		{`{"balance":"1","delegate":"unknown"}`, false},
		{`{}`, false},
	} {
		port := loopback(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" {
				t.Error("unexpected write attempt")
			}
			switch path := r.URL.Path; {
			case path == govInfo:
				http.Error(w, `[{"kind":"temporary","id":"proto.026-PtUSHuai.delegate.not_registered"}]`, 500)
			case path == walletContract:
				fmt.Fprint(w, tc.contract)
			case data[path] != "":
				fmt.Fprint(w, data[path])
			default:
				testNetwork(w, r)
			}
		})
		g, err := InspectGovernance(t.Context(), port, testAddr)
		if (err == nil) != tc.viewOnly || tc.viewOnly && (g.Power != "0" || g.ProposalsLeft != -1 || len(g.Proposals) != 2 || g.Address != testAddr) {
			t.Fatal(tc.contract, g, err)
		}
	}
}

func TestGovernanceSnapshot(t *testing.T) {
	for _, s := range []string{BindProtocol, govCandidateA, govCandidateB} {
		if !ValidProtocolHash(s) {
			t.Fatalf("invalid %s", s)
		}
	}
	for _, s := range []string{"", govCandidateA[:50], govCandidateB + "1", govCandidateA[:50] + "2", blockHash, testAddr} {
		if ValidProtocolHash(s) {
			t.Fatalf("accepted %s", s)
		}
	}
	data := governanceFixture("proposal")
	g, err := InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
	if err != nil || g.Address != testAddr || g.Branch != blockHash || g.Level != 16321683 || g.Protocol != BindProtocol || g.Period != 189 || g.Phase != "proposal" || g.Model != "full" || g.BlockDelay != 6 || g.MaxTTL != 600 ||
		g.Position != 44594 || g.Remaining != 157005 || g.Quorum != 4998 || g.MinProposalQuorum != 500 || g.Power != "575227342264" || g.Total != "657627160415998" || g.ProposalsLeft != 18 ||
		!slices.Equal(g.Proposals, []ProtocolProposal{{govCandidateA, "720692297038"}, {govCandidateB, "6085615643700"}}) || !slices.Equal(g.Supported, []string{govCandidateB, govCandidateA}) || g.Ballot != "" || g.Proposal != "" {
		t.Fatalf("proposal: %+v %v", g, err)
	}
	data[govCount] = "20"
	g, err = InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
	if err != nil || g.ProposalsLeft != 0 {
		t.Fatal("duplicate proposals still consume quota", g, err)
	}
	data[govRoot+"proposals"] = "[]"
	data[govInfo] = `{"voting_power":"100583173449","remaining_proposals":20}`
	delete(data, govCount)
	g, err = InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
	if err != nil || g.ProposalsLeft != 20 || g.Supported == nil || g.Proposals == nil || len(g.Proposals) != 0 || len(g.Supported) != 0 {
		t.Fatal(g, err)
	}
	data[govInfo] = "{}"
	g, err = InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
	if err != nil || g.Power != "0" || g.ProposalsLeft != -1 {
		t.Fatal("unlisted", g, err)
	}
	delete(data, govInfo)
	data[walletConstants] = `{"minimal_block_delay":"6"}`
	g, err = InspectGovernance(t.Context(), walletRPC(t, data), "")
	if err != nil || g.Address != "" || g.Power != "0" || g.MaxTTL != 0 || g.MinProposalQuorum != -1 {
		t.Fatal("read only", g, err)
	}
}

func TestGovernancePhases(t *testing.T) {
	for _, phase := range []string{"exploration", "promotion", "cooldown", "adoption"} {
		data := governanceFixture(phase)
		g, err := InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
		if err != nil || g.Phase != phase || g.Proposal != govCandidateB || g.Ballot != "" || g.ProposalsLeft != -1 || g.Supported == nil || g.Proposals == nil {
			t.Fatal(g, err)
		}
		// Вне фазы предложения Octez 026 пропускает поля с нулевыми
		// значениями по умолчанию или отдаёт их явно.
		data[govInfo] = `{"voting_power":"575227342264","remaining_proposals":0,"current_proposals":[]}`
		g, err = InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
		if err != nil || g.ProposalsLeft != -1 || g.Quorum != 4998 {
			t.Fatal(g, err)
		}
		if phase == "cooldown" || phase == "adoption" {
			if g.Yea != "" || g.Nay != "" || g.Pass != "" {
				t.Fatal(g)
			}
			continue
		}
		for _, vote := range []string{"yay", "nay", "pass"} {
			data[govInfo] = fmt.Sprintf(`{"voting_power":"575227342264","current_ballot":%q}`, vote)
			g, err = InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
			if err != nil || g.Ballot != vote || g.Yea != "600000000000" || g.Nay != "900000000000" || g.Pass != "575227342264" {
				t.Fatal(g, err)
			}
		}
	}
}

func TestGovernanceCompactReadOnly(t *testing.T) {
	data := governanceFixture("promotion")
	data[walletHead] = strings.Replace(data[walletHead], BindProtocol, govCandidateB, 1)
	data[walletBlock+"/protocols"] = strings.ReplaceAll(testProtocols, BindProtocol, govCandidateB)
	data[walletConstants] = `{"minimal_block_delay":"6","governance_model":"compact","min_proposal_quorum":500}`
	port := walletRPC(t, data)
	g, err := InspectGovernance(t.Context(), port, testAddr)
	if err != nil || g.Model != "compact" || g.Phase != "promotion" || g.Protocol != govCandidateB {
		t.Fatal(g, err)
	}
	if _, _, err := endpoint(port).verifiedHead(t.Context()); err == nil {
		t.Fatal("unexpected protocol accepted by signing flow")
	}
	data[govRoot+"current_period"] = strings.Replace(data[govRoot+"current_period"], "promotion", "exploration", 1)
	if _, err := InspectGovernance(t.Context(), walletRPC(t, data), testAddr); err == nil {
		t.Fatal("compact exploration accepted")
	}
}

func TestGovernanceRejectsInvalidRPC(t *testing.T) {
	for _, tc := range []struct{ phase, key, value string }{
		{"proposal", "/chains/main/chain_id", `"bad"`},
		{"proposal", "/chains/main/blocks/genesis/hash", `"bad"`},
		{"proposal", walletBlock + "/protocols", strings.Replace(testProtocols, BindProtocol, govCandidateA, 1)},
		{"proposal", walletBlock + "/protocols", strings.ReplaceAll(testProtocols, BindProtocol, govCandidateB)},
		{"proposal", walletHead, fmt.Sprintf(`{"protocol":%q,"chain_id":%q,"hash":%q,"level":16321683,"timestamp":"2001-01-01T00:00:00Z"}`, BindProtocol, octez.ChainID, blockHash)},
		{"proposal", walletConstants, `{"minimal_block_delay":"0"}`},
		{"proposal", walletConstants, `{"minimal_block_delay":"6","max_operations_time_to_live":-1}`},
		{"proposal", walletConstants, `{"minimal_block_delay":"6","max_operations_time_to_live":32768}`},
		{"proposal", walletConstants, `{"minimal_block_delay":"6","max_proposals_per_delegate":21}`},
		{"proposal", walletConstants, `{"minimal_block_delay":"6","governance_model":"compact"}`},
		{"proposal", walletConstants, `{"minimal_block_delay":"6","min_proposal_quorum":10001}`},
		{"proposal", govRoot + "current_period", `{"voting_period":{"index":2,"kind":"proposal"},"position":1,"remaining":0}`},
		{"proposal", govRoot + "current_period", `{"voting_period":{"kind":"proposal"},"position":1,"remaining":1}`},
		{"proposal", govRoot + "current_period", `{"voting_period":{"index":2,"kind":"bogus"},"position":1,"remaining":1}`},
		{"proposal", govRoot + "current_quorum", "null"},
		{"proposal", govRoot + "current_quorum", "10001"},
		{"exploration", govRoot + "current_quorum", `"4998"`},
		{"proposal", govRoot + "total_voting_power", `"0"`},
		{"proposal", govRoot + "total_voting_power", `"0000123"`},
		{"proposal", govRoot + "current_proposal", strconv.Quote(govCandidateB)},
		{"proposal", govRoot + "proposals", "null"},
		{"proposal", govRoot + "proposals", `[["invalid","22"]]`},
		{"proposal", govRoot + "proposals", fmt.Sprintf(`[[%q,"123","45"]]`, govCandidateA)},
		{"proposal", govRoot + "proposals", fmt.Sprintf(`[[%q,"123"],[%q,"45"]]`, govCandidateA, govCandidateA)},
		{"proposal", govRoot + "proposals", fmt.Sprintf(`[[%q,"9223372036854775807"]]`, govCandidateA)},
		{"proposal", govCount, "1"},
		{"proposal", govCount, "21"},
		{"proposal", govInfo, "null"},
		{"proposal", govInfo, `{"voting_power":"1","current_ballot":"yay"}`},
		{"proposal", govInfo, `{"voting_power":"1","current_proposals":["xyz"]}`},
		{"proposal", govInfo, `{"voting_power":"1","remaining_proposals":21}`},
		{"proposal", govInfo, `{"voting_power":"-1"}`},
		{"proposal", govInfo, `{"remaining_proposals":10}`},
		{"adoption", govInfo, `{"voting_power":"1","current_ballot":"pass"}`},
		{"promotion", govRoot + "current_proposal", "null"},
		{"promotion", govRoot + "current_proposal", strconv.Quote(blockHash)},
		{"promotion", govRoot + "ballots", `{"yay":"0","nay":"1"}`},
		{"promotion", govRoot + "ballots", `{"yay":"657627160415998","nay":"1","pass":"0"}`},
		{"promotion", govInfo, `{"voting_power":"1","current_ballot":null}`},
		{"promotion", govInfo, `{"voting_power":"1","current_ballot":"yea"}`},
		{"promotion", govInfo, `{"voting_power":"1","current_ballot":"yay","extra":"unknown"}`},
		{"promotion", govInfo, `{"voting_power":"1","remaining_proposals":2}`},
		{"promotion", govInfo, `{"voting_power":"575227342265","current_ballot":"pass"}`},
	} {
		data := governanceFixture(tc.phase)
		data[tc.key] = tc.value
		got, err := InspectGovernance(t.Context(), walletRPC(t, data), testAddr)
		if err == nil || !reflect.DeepEqual(got, Governance{}) {
			t.Errorf("accepted %s %s: %+v", tc.key, tc.value, got)
		}
	}
	for _, pair := range []struct {
		port    int
		address string
	}{{0, testAddr}, {65536, testAddr}, {1, "../invalid"}} {
		if _, err := InspectGovernance(t.Context(), pair.port, pair.address); err != invalidGovernance {
			t.Fatal(pair, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := InspectGovernance(ctx, walletRPC(t, nil), testAddr); err == nil {
		t.Fatal("request accepted after cancellation")
	}
}
