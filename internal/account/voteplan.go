package account

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/blake2b"
)

var (
	ErrVoteStale     = errors.New("Условия голосования изменились или голос уже учтён. Обновите данные голосования")
	ErrVoteForge     = errors.New("Байты голоса не совпали с ответом Octez. Подписание заблокировано")
	ErrVoteSignature = errors.New("Подпись Temple не соответствует делегату и выбранному голосу")
	ErrVotePreapply  = errors.New("Octez не подтвердил предварительную проверку голоса. Операция не отправлена")
	ErrVoteUnknown   = errors.New("Не удалось подтвердить отправку голоса. Проверьте хеш операции в выбранной сети")
)

// В одном запросе поддерживаем ровно одно существующее предложение
// либо один бюллетень. Любые суммы, переводы и произвольные байты исключены.
type VoteChoice struct {
	Period                  int64
	Phase, Proposal, Choice string
}

type VotePlan struct {
	VoteChoice
	Branch, Payload string
	Level           int64
	ManagerPK       string `json:"-"`
}

func (v VoteChoice) Valid() bool {
	if v.Period < 0 || v.Period > math.MaxInt32 || !ValidProtocolHash(v.Proposal) {
		return false
	}
	switch v.Phase {
	case "proposal":
		return v.Choice == "support"
	case "exploration", "promotion":
		return v.Choice == "yay" || v.Choice == "nay" || v.Choice == "pass"
	}
	return false
}

func (v VoteChoice) Allowed(g Governance) bool {
	if !v.Valid() || g.Protocol != BindProtocol || !strings.HasPrefix(g.Address, "tz1") || !Valid(g.Address) ||
		g.Phase != v.Phase || g.Period != v.Period || g.Ballot != "" || g.Remaining <= 1 || !walletAmount(g.Power, true) {
		return false
	}
	if v.Phase != "proposal" {
		return v.Proposal == g.Proposal
	}
	if g.ProposalsLeft <= 0 || g.ProposalsLeft > 20 || slices.Contains(g.Supported, v.Proposal) {
		return false
	}
	for _, p := range g.Proposals {
		if p.Hash == v.Proposal && walletAmount(p.Power, true) {
			return true
		}
	}
	return false
}

func (v VoteChoice) content(manager string) map[string]any {
	content := map[string]any{"source": manager, "period": v.Period}
	if v.Choice == "support" {
		content["kind"], content["proposals"] = "proposals", []string{v.Proposal}
	} else {
		content["kind"], content["proposal"], content["ballot"] = "ballot", v.Proposal, v.Choice
	}
	return content
}

// Octez 026, теги Proposals 5 и Ballot 6. Период и длина списка в байтах
// имеют фиксированный размер. Байт 03 используется только для подписи.
func (p VotePlan) payload(manager string) string {
	source, _, ok := Ed25519Public(manager, p.ManagerPK)
	if !ok || !p.Valid() || !bindBranchValid(p.Branch) || p.Level < 1 || p.Level > math.MaxInt32 {
		return ""
	}
	proposal := checked58(p.Proposal, 34)[2:]
	b := append([]byte{0x03}, checked58(p.Branch, 34)[2:]...)
	tag := byte(6)
	if p.Choice == "support" {
		tag = 5
	}
	b = append(b, tag, 0) // tz1
	b = append(b, source...)
	b = binary.BigEndian.AppendUint32(b, uint32(p.Period))
	if p.Choice == "support" {
		b = binary.BigEndian.AppendUint32(b, uint32(len(proposal)))
	}
	b = append(b, proposal...)
	switch p.Choice {
	case "yay":
		b = append(b, 0)
	case "nay":
		b = append(b, 1)
	case "pass":
		b = append(b, 2)
	}
	return hex.EncodeToString(b)
}

func (p VotePlan) Matches(manager string) bool {
	return p.Payload != "" && p.payload(manager) == p.Payload
}

// Все данные делегата читаются на том же блоке, что и период голосования.
func voteHead(ctx context.Context, port int, manager string, vote VoteChoice) (VotePlan, localRPC, error) {
	var zero VotePlan
	if port < 1 || port > 65535 || !vote.Valid() || !strings.HasPrefix(manager, "tz1") || !Valid(manager) {
		return zero, "", ErrVoteStale
	}
	g, err := InspectGovernance(ctx, port, manager)
	age := time.Since(g.HeadTime)
	if err != nil || age < -15*time.Second || age > time.Minute || !bindBranchValid(g.Branch) || g.Address != manager || !vote.Allowed(g) {
		return zero, "", ErrVoteStale
	}
	block := endpoint(port) + localRPC("/chains/main/blocks/"+g.Branch)
	var pk string
	if block.get(ctx, "/context/contracts/"+manager+"/manager_key", &pk) != nil || !walletKeyValid(manager, pk) {
		return zero, "", ErrVoteStale
	}
	var delegateState struct {
		Deactivated *bool `json:"deactivated"`
		Forbidden   *bool `json:"is_forbidden"`
	}
	if block.get(ctx, "/context/delegates/"+manager, &delegateState) != nil || delegateState.Deactivated == nil || *delegateState.Deactivated ||
		delegateState.Forbidden == nil || *delegateState.Forbidden {
		return zero, "", ErrVoteStale
	}
	return VotePlan{VoteChoice: vote, Branch: g.Branch, Level: g.Level, ManagerPK: pk}, block, nil
}

func PrepareVote(ctx context.Context, port int, manager string, vote VoteChoice) (VotePlan, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	p, block, err := voteHead(ctx, port, manager, vote)
	if err != nil {
		return VotePlan{}, err
	}
	p.Payload = p.payload(manager)
	op := map[string]any{"branch": p.Branch, "contents": []any{p.content(manager)}}
	var forged string
	if p.Payload == "" || block.postBind(ctx, "/helpers/forge/operations", op, &forged) != nil || "03"+forged != p.Payload || ctx.Err() != nil {
		return VotePlan{}, ErrVoteForge
	}
	return p, nil
}

// Для этих операций Octez возвращает пустые metadata. Сверяем ответ целиком,
// не принимая дополнительные операции, поля менеджера или другую подпись.
func (p VotePlan) preapply(ctx context.Context, block localRPC, manager, signature string, sig []byte) bool {
	content := p.content(manager)
	op := map[string]any{"protocol": BindProtocol, "branch": p.Branch, "contents": []any{content}, "signature": signature}
	var reply []struct {
		Contents  []map[string]any
		Signature string
	}
	if block.postBind(ctx, "/helpers/preapply/operations", []any{op}, &reply) != nil || len(reply) != 1 ||
		len(reply[0].Contents) != 1 || !bytes.Equal(bindSignature(reply[0].Signature), sig) {
		return false
	}
	content["metadata"] = struct{}{}
	want, _ := json.Marshal(content)
	got, _ := json.Marshal(reply[0].Contents[0])
	return bytes.Equal(want, got)
}

// Страница передаёт только подпись. Перед единственным вызовом injection
// контроллер проверяет сеанс и сохраняет ожидаемый хеш в локальном журнале.
func InjectVote(ctx context.Context, port int, manager string, p VotePlan, signature string, beforeSend func(hash string) bool) (string, error) {
	if beforeSend == nil || ctx.Err() != nil || !p.Matches(manager) {
		return "", ErrVoteStale
	}
	payload, err := hex.DecodeString(p.Payload)
	sig := bindSignature(signature)
	digest := blake2b.Sum256(payload)
	if err != nil || len(sig) != ed25519.SignatureSize || !ed25519.Verify(checked58(p.ManagerPK, 36)[4:], digest[:], sig) {
		return "", ErrVoteSignature
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	current, block, err := voteHead(ctx, port, manager, p.VoteChoice)
	delta := current.Level - p.Level
	if err != nil || current.ManagerPK != p.ManagerPK || delta < 0 || delta > bindTTL {
		return "", ErrVoteStale
	}
	ancestor := current.Branch
	if delta > 0 {
		ancestor = ""
		if block.get(ctx, "~"+strconv.FormatInt(delta, 10)+"/hash", &ancestor) != nil {
			return "", ErrVoteStale
		}
	}
	if ancestor != p.Branch {
		return "", ErrVoteStale
	}
	if !p.preapply(ctx, block, manager, signature, sig) {
		return "", ErrVotePreapply
	}
	signed := append(payload[1:], sig...)
	want := bindHash(signed)
	if ctx.Err() != nil || !beforeSend(want) {
		return "", ErrVoteStale
	}
	var actual string
	if ctx.Err() != nil || endpoint(port).postBind(ctx, "/injection/operation?chain=main", hex.EncodeToString(signed), &actual) != nil || actual != want {
		return want, ErrVoteUnknown
	}
	return want, nil
}
