package account

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"baker/internal/octez"
)

const (
	BindProtocol = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"
	BindFee      = "2000"
	BindGas      = "15000"

	// Нулевая подпись используется только в run_operation, который не проверяет подписи.
	bindDummy = "sigMzJ4GVAvXEd2RjsKGfG2H9QvqTSKCZsuB2KiHbZRGFz72XgF6KaKADznh674fQgBatxw3xdHqTtMHUZAGRprxy64wg1aq"
	bindTTL   = 20
)

var errBindStale = errors.New("Данные операции устарели. Обновите состояние узла и заново подготовьте назначение ключа")

// Payload включает байт 03 для подписи. В отправляемые байты этот байт не входит.
type BindPlan struct {
	Payload, Branch, Fee, Gas, Counter string
	ManagerPK                          string `json:"-"`
	Level                              int64
}

func bindContent(manager, pk, counter string) map[string]string {
	return map[string]string{
		"kind": "update_consensus_key", "source": manager, "pk": pk,
		"fee": BindFee, "counter": counter, "gas_limit": BindGas, "storage_limit": "0",
	}
}

func bindBranchValid(hash string) bool {
	return len(hash) == 51 && bytes.HasPrefix(checked58(hash, 34), []byte{1, 52})
}

func bindKeyValid(manager string, local LocalKey) bool {
	return local.State == "ready" && local.Address != manager &&
		strings.HasPrefix(local.Address, "tz1") && walletKeyValid(local.Address, local.PublicKey)
}

// Протокол 026. Ровно одна операция 0x72, источник tz1, ключ edpk без BLS-доказательства.
// Байты для подписи строятся здесь независимо от результата RPC forge.
func (p BindPlan) payload(manager string, local LocalKey) string {
	if p.Fee != BindFee || p.Gas != BindGas || p.Level < 1 || p.Level > math.MaxInt32 ||
		!bindBranchValid(p.Branch) || !walletAmount(p.Counter, true) ||
		!strings.HasPrefix(manager, "tz1") || !walletKeyValid(manager, p.ManagerPK) || !bindKeyValid(manager, local) {
		return ""
	}
	b := append([]byte{0x03}, checked58(p.Branch, 34)[2:]...)
	b = append(b, 0x72, 0x00)
	b = append(b, checked58(manager, 23)[3:]...)
	for _, field := range []string{BindFee, p.Counter, BindGas, "0"} {
		n, _ := strconv.ParseUint(field, 10, 64)
		b = binary.AppendUvarint(b, n)
	}
	b = append(b, 0x00)
	b = append(b, checked58(local.PublicKey, 36)[4:]...)
	return hex.EncodeToString(append(b, 0x00))
}

func (p BindPlan) Matches(manager string, local LocalKey) bool {
	return p.Payload != "" && p.payload(manager, local) == p.Payload
}

// Все чтения контекста и симуляция относятся к одному хешу блока.
func bindHead(ctx context.Context, port int, manager string) (BindPlan, localRPC, error) {
	var empty BindPlan
	if port < 1 || port > 65535 || !strings.HasPrefix(manager, "tz1") || !Valid(manager) {
		return empty, "", errors.New("Для назначения ключа нужен адрес делегата tz1 и локальный RPC")
	}
	h, block, err := endpoint(port).verifiedHead(ctx)
	if err != nil {
		return empty, "", err
	}
	contract := "/context/contracts/" + manager
	var pk, counter string
	if err := block.get(ctx, contract+"/manager_key", &pk); err != nil || !walletKeyValid(manager, pk) {
		return empty, "", errors.New("Узел не подтвердил открытый ключ аккаунта Temple. Проверьте регистрацию делегата")
	}
	if err := block.get(ctx, contract+"/counter", &counter); err != nil {
		return empty, "", err
	}
	n, err := strconv.ParseInt(counter, 10, 64)
	if err != nil || n < 0 || n == math.MaxInt64 || strconv.FormatInt(n, 10) != counter {
		return empty, "", walletDataError
	}
	return BindPlan{ManagerPK: pk, Branch: h.Hash, Fee: BindFee, Gas: BindGas, Counter: strconv.FormatInt(n+1, 10), Level: h.Level}, block, nil
}

func PrepareBind(ctx context.Context, port int, manager string, local LocalKey, expected WalletInfo) (BindPlan, error) {
	var empty BindPlan
	if !bindKeyValid(manager, local) {
		return empty, errors.New("Проверьте отдельный локальный ключ консенсуса Ed25519")
	}
	if !Valid(expected.Active) || expected.Active == local.Address || expected.Pending != "" ||
		expected.PendingCycle != 0 || expected.Level < 1 {
		return empty, errBindStale
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	p, block, err := bindHead(ctx, port, manager)
	if err != nil {
		return empty, err
	}
	if p.Level < expected.Level || p.Level-expected.Level > bindTTL {
		return empty, errBindStale
	}
	var current key
	if err := block.get(ctx, "/context/delegates/"+manager+"/consensus_key", &current); err != nil {
		return empty, err
	}
	pending, _, _, err := current.nextPending(expected.Cycle)
	if err != nil || pending != "" || current.Active == nil || current.Active.PKH != expected.Active ||
		!walletKeyValid(current.Active.PKH, current.Active.PK) {
		return empty, errBindStale
	}
	p.Payload = p.payload(manager, local)
	content := bindContent(manager, local.PublicKey, p.Counter)
	op := map[string]any{"branch": p.Branch, "contents": []map[string]string{content}}
	var forged string
	if p.Payload == "" || block.postBind(ctx, "/helpers/forge/operations", op, &forged) != nil || "03"+forged != p.Payload {
		return empty, errors.New("Байты операции не удалось подтвердить через Octez. Подписание заблокировано")
	}
	op["signature"] = bindDummy
	req := map[string]any{"chain_id": octez.ChainID, "operation": op}
	var result struct {
		Contents  []map[string]json.RawMessage
		Signature string
	}
	if block.postBind(ctx, "/helpers/scripts/run_operation", req, &result) != nil ||
		result.Signature != bindDummy || len(result.Contents) != 1 || !bindApplied(result.Contents[0], content) {
		return empty, errors.New("Пробная проверка назначения ключа в Octez не прошла. Проверьте аккаунт и доступный баланс")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return p, nil
}

// Проверяем состав операции и списание только фиксированной комиссии.
func bindApplied(got map[string]json.RawMessage, want map[string]string) bool {
	if len(got) != len(want)+1 {
		return false
	}
	for name, value := range want {
		var s string
		if json.Unmarshal(got[name], &s) != nil || s != value {
			return false
		}
	}
	var metadata struct {
		Result struct {
			Status  string
			Updates []json.RawMessage `json:"balance_updates"`
		} `json:"operation_result"`
		Internal []json.RawMessage                                   `json:"internal_operation_results"`
		Fees     []struct{ Kind, Contract, Category, Change string } `json:"balance_updates"`
	}
	if json.Unmarshal(got["metadata"], &metadata) != nil || metadata.Result.Status != "applied" ||
		len(metadata.Result.Updates) != 0 || len(metadata.Internal) != 0 || len(metadata.Fees) != 2 {
		return false
	}
	from, to := metadata.Fees[0], metadata.Fees[1]
	return from.Kind == "contract" && from.Contract == want["source"] && from.Change == "-"+BindFee &&
		to.Kind == "accumulator" && to.Category == "block fees" && to.Change == BindFee
}

// Перед отправкой исключаем реорганизацию цепочки, смену протокола и повторное
// использование счётчика. Подтверждение в кошельке может занять несколько блоков.
func (p BindPlan) CheckFresh(ctx context.Context, port int, manager string) error {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	current, block, err := bindHead(ctx, port, manager)
	if err != nil {
		return err
	}
	if p.Level < 1 || p.Level > current.Level || current.Level-p.Level > bindTTL ||
		current.Counter != p.Counter || current.ManagerPK != p.ManagerPK || !bindBranchValid(p.Branch) {
		return errBindStale
	}
	ancestor := current.Branch
	if delta := current.Level - p.Level; delta > 0 {
		ancestor = ""
		if err := block.get(ctx, "~"+strconv.FormatInt(delta, 10)+"/hash", &ancestor); err != nil {
			return errBindStale
		}
	}
	if ancestor != p.Branch {
		return errBindStale
	}
	return ctx.Err()
}
