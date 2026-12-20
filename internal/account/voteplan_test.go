package account

import (
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/octez"
)

// Изолированные векторы Taquito local-forging 25.0.0, signer/utils 25.2.0.
// Синтетические адрес, предложение и ветвь. Подписанта в тестах нет.
const (
	voteManager  = "tz1hJx5evUmBRViRjFSkTyxSjvdqezaytPPs"
	votePublic   = "edpkv9eZs5rCdWyjqc168W8Xjez578SZLtdfF2syd1D4gqFTj4gVgG"
	voteProposal = "PsDsoic2z535nuvf9UKazMU2kVbvSvFwWF8ZpezHJHgR9BdCwZD"
	voteLevel    = 6_351_452
)

type voteVector struct{ phase, choice, forged, signature, hash string }

var voteVectors = []voteVector{
	{phase: "proposal", choice: "support",
		forged:    "13131313131313131313131313131313131313131313131313131313131313130500edb703b774a90223517758585998f29ca8d40891000000bd000000204242424242424242424242424242424242424242424242424242424242424242",
		signature: "edsigthKoStuyVopYet5zoEjT9bgT2zU28ec2daTs7PCw6CGgNkwZ3d7mF2bM8sEKUbVKQtAq1woYU77HKwMqSBxTrS2SDqsVie",
		hash:      "ooKwGdMY12RKuC6VimaQKPtC5P8XTF2HC6Uto4BNFNA75C19Xba"},
	{phase: "exploration", choice: "yay",
		forged:    "13131313131313131313131313131313131313131313131313131313131313130600edb703b774a90223517758585998f29ca8d40891000000bd424242424242424242424242424242424242424242424242424242424242424200",
		signature: "sigPZWLwfBbbgBYjuNVDNt6E6QYK5zk9Ff28g4zZnuZd9LFd4eGLt7jLn5HBcCa6mDwswXHbCbAWCkYRLVUjW4Rmwg7PBeHq",
		hash:      "onmVooRiPxf5Uz5k4EU5e7Tx6wr4EbCPKuNWxEDV3LhjgsrRE81"},
	{phase: "promotion", choice: "nay",
		forged:    "13131313131313131313131313131313131313131313131313131313131313130600edb703b774a90223517758585998f29ca8d40891000000bd424242424242424242424242424242424242424242424242424242424242424201",
		signature: "edsigu5n5Qh8WXqEsLy6ERqUMetd1U3qEHJJ6dpLA2PCwq78SkcfVLBKt9ffUSqZXArPoWkcjrWCXBsaupyJ8uRcN1ceSvttMu7",
		hash:      "opKag4KVBN1bxoK549q8paojqMEpcGjHyXEnWQc2R3M93sXuTJC"},
	{phase: "promotion", choice: "pass",
		forged:    "13131313131313131313131313131313131313131313131313131313131313130600edb703b774a90223517758585998f29ca8d40891000000bd424242424242424242424242424242424242424242424242424242424242424202",
		signature: "sigRFzcXtT62jkNawQqvvxCcn9KakWsZdBMiwHYEqcgLJVBTXZE7kV16DvBHMTXtR35TUZpRPr2KZ1KSPZeYnn6cv4bYp89p",
		hash:      "opQqnDjDWvhk2ZYB2eHM7NgJ8HXbELiZxD1P5m5MuUgf6iPZTxi"},
}

func (v voteVector) plan() VotePlan {
	return VotePlan{VoteChoice: VoteChoice{Period: 189, Phase: v.phase, Choice: v.choice, Proposal: voteProposal},
		Level: voteLevel, Branch: injectBranch, Payload: "03" + v.forged, ManagerPK: votePublic}
}

func TestVotePlanVectors(t *testing.T) {
	for _, v := range voteVectors {
		p := v.plan()
		if !p.Matches(voteManager) || p.Matches(testAddr) {
			t.Fatalf("Данные Taquito не совпали с %s", v.choice)
		}
		for _, change := range []func(p *VotePlan){
			func(p *VotePlan) { p.Level = 0 },
			func(p *VotePlan) { p.Branch = blockHash },
			func(p *VotePlan) { p.Payload = v.forged },
			func(p *VotePlan) { p.Phase = "cooldown" },
			func(p *VotePlan) { p.Phase = "adoption" },
			func(p *VotePlan) { p.Period = -1 },
			func(p *VotePlan) { p.Period = math.MaxInt32 + 1 },
			func(p *VotePlan) { p.Choice = "yea" },
			func(p *VotePlan) { p.ManagerPK = injectManagerPK },
			func(p *VotePlan) { p.Proposal = voteProposal[:50] + "1" },
			func(p *VotePlan) { p.Proposal = BindProtocol },
		} {
			alt := p
			change(&alt)
			if alt.Matches(voteManager) {
				t.Fatal("Не отклонена подмена плана")
			}
		}
		g := Governance{Address: voteManager, Protocol: BindProtocol, Period: p.Period, Phase: p.Phase, Power: "7000000000", Remaining: 2}
		if p.Phase == "proposal" {
			g.Proposals = []ProtocolProposal{{Hash: voteProposal, Power: "1"}}
			g.ProposalsLeft = 20
		} else {
			g.Proposal = voteProposal
		}
		if !p.Allowed(g) {
			t.Fatalf("Не разрешен %s", v.choice)
		}
		for _, change := range []func(g *Governance){
			func(g *Governance) { g.Protocol = voteProposal },
			func(g *Governance) { g.Address = testKey },
			func(g *Governance) { g.Phase = "cooldown" },
			func(g *Governance) { g.Period++ },
			func(g *Governance) { g.Remaining = 1 },
			func(g *Governance) { g.Remaining = 0 },
			func(g *Governance) { g.Power = "0" },
			func(g *Governance) { g.Power = "1.5" },
			func(g *Governance) { g.Ballot = "pass" },
			func(g *Governance) { g.Proposal = BindProtocol; g.Proposals = nil },
			func(g *Governance) { g.Proposal = ""; g.Supported = []string{voteProposal} },
			func(g *Governance) { g.Proposal = ""; g.ProposalsLeft = 0 },
		} {
			alt := g
			change(&alt)
			if p.Allowed(alt) {
				t.Fatalf("Голос %s разрешён при %v", v.choice, alt)
			}
		}
	}
}

func voteRPC(t *testing.T, v voteVector, mode string, recorded, sends *atomic.Int32) int {
	t.Helper()
	hash, level := injectBranch, voteLevel
	if mode == "advanced" || mode == "reorg" || mode == "missing_ancestor" {
		hash = blockHash
		level++
	}
	if mode == "late" {
		hash = blockHash
		level += bindTTL + 1
	}
	block := "/chains/main/blocks/" + hash
	manager := block + "/context/delegates/" + voteManager
	stamp := time.Now().UTC().Truncate(time.Second)
	if mode == "expired" {
		stamp = stamp.Add(-2 * time.Minute)
	}
	period := 189
	if mode == "period" {
		period++
	}
	remaining := 201598
	if mode == "closing" {
		remaining = 1
	}
	info := map[string]any{"voting_power": "100583173449"}
	if v.phase == "proposal" {
		info["remaining_proposals"] = 20
	}
	data := map[string]any{
		"/chains/main/chain_id":            octez.ChainID,
		"/chains/main/blocks/genesis/hash": octez.Genesis,
		walletHead:                         map[string]any{"chain_id": octez.ChainID, "hash": hash, "protocol": BindProtocol, "level": level, "timestamp": stamp},
		block + "/protocols":               map[string]string{"protocol": BindProtocol, "next_protocol": BindProtocol},
		block + "/context/constants":       map[string]any{"minimal_block_delay": "6", "min_proposal_quorum": 500, "max_proposals_per_delegate": 20, "max_operations_time_to_live": 600},
		block + "/context/contracts/" + voteManager + "/manager_key": votePublic,
		manager:                             map[string]any{"is_forbidden": false, "deactivated": false},
		manager + "/voting_info":            info,
		block + "/votes/current_period":     map[string]any{"voting_period": map[string]any{"index": period, "kind": v.phase, "start_position": 0}, "position": 201599 - remaining, "remaining": remaining},
		block + "/votes/total_voting_power": "657627160415998",
		block + "/votes/current_quorum":     4998,
		block + "/votes/proposals":          [][]string{{voteProposal, "720692297038"}},
		block + "/votes/current_proposal":   nil,
		block + "/votes/ballots":            map[string]string{"yay": "10", "nay": "20", "pass": "5"},
		block + "~1/hash":                   injectBranch,
	}
	if v.phase != "proposal" {
		data[block+"/votes/current_proposal"] = voteProposal
	}
	switch mode {
	case "wrong_chain":
		data["/chains/main/chain_id"] = "NetWrong"
	case "wrong_protocol":
		data[block+"/protocols"] = map[string]string{"protocol": BindProtocol, "next_protocol": voteProposal}
	case "wrong_key":
		data[block+"/context/contracts/"+voteManager+"/manager_key"] = injectManagerPK
	case "forbidden":
		data[manager] = map[string]any{"is_forbidden": true, "deactivated": false}
	case "voted":
		info["current_ballot"] = "yay"
	case "reorg":
		data[block+"~1/hash"] = blockHash
	case "no_power":
		info["voting_power"] = "0"
	}
	return loopback(t, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.RequestURI()
		reply := json.NewEncoder(w)
		if mode == "missing_ancestor" && path == block+"~1/hash" {
			http.NotFound(w, r)
			return
		}
		if value, ok := data[path]; ok && r.Method == http.MethodGet {
			reply.Encode(value)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Error("Неожиданный запрос", path)
			http.NotFound(w, r)
			return
		}
		content := map[string]any{"source": voteManager, "kind": "ballot", "period": float64(189), "ballot": v.choice, "proposal": voteProposal}
		if v.phase == "proposal" {
			content = map[string]any{"source": voteManager, "kind": "proposals", "period": float64(189), "proposals": []any{voteProposal}}
		}
		request := map[string]any{"branch": injectBranch, "contents": []any{content}}
		decode := json.NewDecoder(r.Body)
		switch path {
		case block + "/helpers/forge/operations":
			var body map[string]any
			if decode.Decode(&body) != nil || !reflect.DeepEqual(body, request) {
				t.Error("Неожиданные параметры forge")
			}
			if mode == "forge" {
				reply.Encode(v.forged + "00")
				return
			}
			reply.Encode(v.forged)
		case block + "/helpers/preapply/operations":
			var body []map[string]any
			request["protocol"] = BindProtocol
			request["signature"] = v.signature
			if decode.Decode(&body) != nil || !reflect.DeepEqual(body, []map[string]any{request}) || recorded.Load() != 0 {
				t.Error("Неожиданные параметры preapply")
			}
			content["metadata"] = struct{}{}
			result := map[string]any{"contents": []any{content}, "signature": v.signature}
			switch mode {
			case "preapply":
				http.Error(w, v.signature, 400)
				return
			case "extra":
				result["contents"] = []any{content, content}
			case "other_choice":
				content["ballot"] = "nay"
			case "fees":
				content["fee"] = "42"
			case "sig_changed":
				result["signature"] = injectSig
			case "no_metadata":
				delete(content, "metadata")
			case "bad_metadata":
				content["metadata"] = map[string]string{"status": "failed"}
			}
			reply.Encode([]any{result})
		case "/injection/operation?chain=main":
			var raw string
			if sends.Add(1) != 1 || recorded.Load() != 1 || decode.Decode(&raw) != nil || raw != v.forged+hex.EncodeToString(bindSignature(v.signature)) {
				t.Error("Изменены подписанные байты или порядок записи и отправки")
			}
			switch mode {
			case "unknown":
				http.Error(w, raw, 503)
			case "wrong_hash":
				reply.Encode(injectHash)
			case "redirect":
				http.Redirect(w, r, "/other", 307)
			default:
				reply.Encode(v.hash)
			}
		default:
			t.Error("Неожиданный POST", path)
			http.NotFound(w, r)
		}
	})
}

func TestVoteRPC(t *testing.T) {
	for _, v := range voteVectors {
		t.Run(v.choice, func(t *testing.T) {
			var records, sends atomic.Int32
			port := voteRPC(t, v, "", &records, &sends)
			plan, err := PrepareVote(t.Context(), port, voteManager, v.plan().VoteChoice)
			if err != nil || plan != v.plan() {
				t.Fatal("План не совпал", err)
			}
			raw, _ := json.Marshal(plan)
			if strings.Contains(string(raw), votePublic) {
				t.Fatal("В интерфейс отдан лишний ключ")
			}
			hash, err := InjectVote(t.Context(), port, voteManager, plan, v.signature, func(hash string) bool { return records.Add(1) == 1 && hash == v.hash })
			if hash != v.hash || err != nil || sends.Load() != 1 {
				t.Fatal("Ошибка отправки", hash, err, sends.Load())
			}
		})
	}
}

func TestVoteGuards(t *testing.T) {
	v := voteVectors[1]
	if plan, err := PrepareVote(t.Context(), 0, voteManager, v.plan().VoteChoice); err != ErrVoteStale || plan != (VotePlan{}) {
		t.Fatal("План без локального узла", err)
	}
	for _, mode := range []string{"forge", "period", "closing", "expired", "wrong_chain", "wrong_protocol", "wrong_key", "forbidden", "no_power", "voted",
		"late", "reorg", "missing_ancestor", "advanced", "preapply", "extra", "other_choice", "fees", "sig_changed", "no_metadata", "bad_metadata",
		"not_recorded", "unknown", "wrong_hash", "redirect", "bad_sig", "wrong_vote", "no_callback"} {
		t.Run(mode, func(t *testing.T) {
			var records, sends atomic.Int32
			port := voteRPC(t, v, mode, &records, &sends)
			p, signature := v.plan(), v.signature
			if mode == "forge" {
				if _, err := PrepareVote(t.Context(), port, voteManager, p.VoteChoice); err != ErrVoteForge {
					t.Fatal(err)
				}
				return
			}
			before := func(hash string) bool { return records.Add(1) == 1 && hash == v.hash && mode != "not_recorded" }
			switch mode {
			case "bad_sig":
				signature = injectEdSig
			case "wrong_vote":
				p = voteVectors[2].plan()
			case "no_callback":
				before = nil
			}
			hash, err := InjectVote(t.Context(), port, voteManager, p, signature, before)
			if err != nil && strings.Contains(err.Error(), signature) {
				t.Fatal("В ошибке есть подпись")
			}
			switch mode {
			case "advanced":
				if err != nil || hash != v.hash || records.Load() != 1 || sends.Load() != 1 {
					t.Fatal("Не принята допустимая ветвь", err)
				}
			case "wrong_hash", "redirect", "unknown":
				if err != ErrVoteUnknown || hash != v.hash || records.Load() != 1 || sends.Load() != 1 {
					t.Fatal("Хеш не сохранён", hash, err)
				}
			case "not_recorded":
				if err == nil || hash != "" || records.Load() != 1 || sends.Load() != 0 {
					t.Fatal("Обход записи в журнал")
				}
			default:
				if err == nil || hash != "" || records.Load() != 0 || sends.Load() != 0 {
					t.Fatal("Не отклонена ошибка", mode, hash, err)
				}
			}
		})
	}
}
