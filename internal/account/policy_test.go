package account

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const (
	policyLimit         = "limit_of_staking_over_baking_millionth"
	policyEdge          = "edge_of_baking_over_staking_billionth"
	policyDefault       = `{"` + policyLimit + `":0,"` + policyEdge + `":1000000000}`
	policyExample       = `{"` + policyLimit + `":3250001,"` + policyEdge + `":122345678}`
	policyConstantsJSON = `{"minimal_stake":"5000000000","minimal_frozen_stake":"700000000","consensus_key_activation_delay":2,"minimal_block_delay":"6","blocks_per_cycle":100,"delegate_parameters_activation_delay":5,"global_limit_of_staking_over_baking":9}`
)

func policyFixture(t *testing.T, active, pending, extra, constants string) int {
	t.Helper()
	d := strings.Replace(walletResponse(""), `"own_staked":"0","baking_power":"0"`, `"own_staked":"700000000","baking_power":"5000000000"`, 1)
	d = d[:len(d)-1] + `,"active_staking_parameters":` + active + `,"pending_staking_parameters":` + pending + extra + `}`
	return fixture(t, map[string]string{"/context/constants": constants, "/context/delegates/" + testAddr: d})
}

func TestPolicyPinnedSnapshot(t *testing.T) {
	// В цикле 3 при задержке 5 изменение может вступить в силу в цикле 9.
	pending := `[{"cycle":9,"parameters":` + policyDefault + `},{"cycle":4,"parameters":{"` + policyLimit + `":9000000,"` + policyEdge + `":0}}]`
	extra := fmt.Sprintf(`,"external_staked":"9007199254740997","external_delegated":"987654321",
    "stakers":[{"staker":%q,"frozen_deposits":"700000000"},{"staker":%q,"frozen_deposits":"9007199254740997"}],
    "delegators":[%q,%q,"KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton"]`, testAddr, testKey, testAddr, testKey)
	port := policyFixture(t, policyExample, pending, extra, policyConstantsJSON)
	want := &StakingPolicy{Limit: 3250001, Edge: 122345678, MaxLimit: 9000000, Delay: 5, Pending: []PolicyChange{{Limit: 9000000, Edge: 0, Cycle: 4}, {Limit: 0, Edge: 1000000000, Cycle: 9}}, Own: "700000000", External: "9007199254740997", Delegated: "987654321", Stakers: 1, Delegators: 2}
	r, err := Inspect(t.Context(), port, testAddr)
	if err != nil || !r.Ready || !reflect.DeepEqual(r.Policy, want) || r.ActivationDelay != 2 {
		t.Fatalf("report: %+v, %v", r.Policy, err)
	}
	w, err := InspectWallet(t.Context(), port, testAddr)
	if err != nil || !reflect.DeepEqual(w.Policy, want) || w.Delay != 2 || w.Staked != want.Own {
		t.Fatalf("wallet: %+v, %v", w.Policy, err)
	}
	for _, item := range []struct {
		body any
		name string
	}{{r, "policy"}, {w, "Policy"}} {
		raw, err := json.Marshal(item.body)
		if err != nil || !strings.Contains(string(raw), `"`+item.name+`":{"Limit":3250001,"Edge":122345678`) || strings.Contains(string(raw), "KT1RJ6") {
			t.Fatalf("unexpected payload: %s %v", raw, err)
		}
	}
}

func TestPolicyNoChanges(t *testing.T) {
	for _, tc := range []struct {
		extra               string
		external, delegated string
		stakers, delegators int64
	}{
		{"", "", "", -1, -1},
		{`,"external_staked":0,"external_delegated":"-5","stakers":[{"staker":"bad","frozen_deposits":"1"}],"delegators":null`, "", "", -1, -1},
		{`,"external_staked":"0","external_delegated":"0","stakers":[],"delegators":["` + testAddr + `"]`, "0", "0", 0, 0},
		{`,"external_staked":"00","external_delegated":null,"stakers":{},"delegators":["` + testKey + `","` + testKey + `"]`, "", "", -1, -1},
	} {
		w, err := InspectWallet(t.Context(), policyFixture(t, policyDefault, "[]", tc.extra, policyConstantsJSON), testAddr)
		p := w.Policy
		if err != nil || p == nil || p.Limit != 0 || p.Edge != 1000000000 || p.Pending == nil || len(p.Pending) != 0 ||
			p.External != tc.external || p.Delegated != tc.delegated || p.Stakers != tc.stakers || p.Delegators != tc.delegators {
			t.Fatalf("empty policy or bad stats: %+v %v", p, err)
		}
	}
}

func TestInvalidPolicyDoesNotChangeReadiness(t *testing.T) {
	pending := `{"cycle":5,"parameters":` + policyExample + `}`
	for _, tc := range []struct{ active, pending, constants string }{
		{"null", "[]", policyConstantsJSON},
		{`{"` + policyLimit + `":0}`, "[]", policyConstantsJSON},
		{`{"` + policyLimit + `":-1,"` + policyEdge + `":5}`, "[]", policyConstantsJSON},
		{`{"` + policyLimit + `":2147483648,"` + policyEdge + `":5}`, "[]", policyConstantsJSON},
		{`{"` + policyLimit + `":1,"` + policyEdge + `":1000000001}`, "[]", policyConstantsJSON},
		{`{"` + policyLimit + `":1,"` + policyEdge + `":null}`, "[]", policyConstantsJSON},
		{`{"` + policyLimit + `":1,"` + policyEdge + `":0,"new_option":3}`, "[]", policyConstantsJSON},
		{policyDefault, "null", policyConstantsJSON},
		{policyDefault, "{}", policyConstantsJSON},
		{policyDefault, "[null]", policyConstantsJSON},
		{policyDefault, "[" + pending + "," + pending + "]", policyConstantsJSON},
		{policyDefault, `[{"cycle":3,"parameters":` + policyDefault + `}]`, policyConstantsJSON},
		{policyDefault, `[{"cycle":10,"parameters":` + policyDefault + `}]`, policyConstantsJSON},
		{policyDefault, `[{"cycle":4}]`, policyConstantsJSON},
		{policyDefault, `[{"cycle":4,"parameters":null}]`, policyConstantsJSON},
		{policyDefault, "[]", strings.Replace(policyConstantsJSON, "delay\":5", "delay\":null", 1)},
		{policyDefault, "[]", strings.Replace(policyConstantsJSON, "delay\":5", "delay\":256", 1)},
		{policyDefault, "[]", strings.Replace(policyConstantsJSON, "baking\":9", "baking\":\"9\"", 1)},
	} {
		port := policyFixture(t, tc.active, tc.pending, "", tc.constants)
		r, err := Inspect(t.Context(), port, testAddr)
		if err != nil || !r.Ready || r.Policy != nil {
			t.Fatalf("invalid policy changed readiness: %+v %+v %v", tc, r.Policy, err)
		}
		w, err := InspectWallet(t.Context(), port, testAddr)
		if err != nil || w.Policy != nil || w.Active != testKey {
			t.Fatalf("invalid policy changed wallet: %+v %+v %v", tc, w.Policy, err)
		}
	}
}
