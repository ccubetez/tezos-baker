package rewards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
)

// Transfer содержит адрес и точную сумму выплаты в мьютезах.
type Transfer struct{ Address, Amount string }

// ErrFailed возвращается только для окончательной группы с нулём исполненных
// переводов. Отсутствие хеша в индексе не означает ошибку исполнения.
var ErrFailed = errors.New("payout operation failed on chain")

var confirmationRPC = &http.Client{
	Transport:     &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 2, IdleConnTimeout: 15 * time.Second, MaxResponseHeaderBytes: 32 << 10},
	Timeout:       4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var confirmationBlock = regexp.MustCompile(`^B[1-9A-HJ-NP-Za-km-z]{50}$`)

type indexedOperation struct {
	Type, Hash, Status, Block string
	Level, Counter, Amount    int64
	Sender, Target            struct{ Address string }
	Nonce                     *int64
	HasInternals              bool
}

type confirmationGroup struct {
	ChainID  string `json:"chain_id"`
	Hash     string
	Contents []struct {
		Kind, Source, Destination, Counter, Amount string
		Parameters                                 *struct {
			Entrypoint string
			Value      struct{ Prim string }
		}
		Metadata struct {
			Result   struct{ Status string } `json:"operation_result"`
			Internal []json.RawMessage       `json:"internal_operation_results"`
		}
	}
}

// ConfirmPayout сверяет конкретную группу из Temple после двух блоков
// подтверждения. Неизвестный статус не разрешает повторную отправку.
func ConfirmPayout(ctx context.Context, network, manager, hash string, lines []Transfer, localPort int, minLevel int64) (bool, error) {
	return confirmPayout(ctx, client, network, manager, hash, lines, localPort, minLevel)
}

func confirmPayout(ctx context.Context, index *http.Client, network, manager, hash string, lines []Transfer, localPort int, minLevel int64) (bool, error) {
	n, err := chain.Lookup(network)
	if err != nil || n.ID != octez.ChainID {
		return false, ErrNetwork
	}
	if !account.Valid(manager) || !account.ValidOperationHash(hash) || localPort < 1 || localPort > 65535 ||
		minLevel < 1 || minLevel >= math.MaxInt32 || len(lines) < 1 || len(lines) > 40 {
		return false, ErrInvalid
	}
	want := make(map[string]int64, len(lines))
	var total int64
	for _, line := range lines {
		amount, err := strconv.ParseInt(line.Amount, 10, 64)
		if !account.Valid(line.Address) || line.Address == manager || want[line.Address] != 0 ||
			err != nil || amount <= 0 || amount > maxSafe-total || strconv.FormatInt(amount, 10) != line.Amount {
			return false, ErrInvalid
		}
		total += amount
		want[line.Address] = amount
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	local, err := octez.Probe(ctx, localPort)
	if errors.Is(err, octez.ErrWrongChain) {
		return false, ErrNetwork
	}
	if err != nil {
		return false, ErrUnavailable
	}
	if !local.Synced || local.Level > math.MaxInt32 {
		return false, ErrStale
	}

	base := "https://api.tzkt.io/v1/"
	if network == "shadownet" {
		base = "https://api.shadownet.tzkt.io/v1/"
	}
	var head indexedHead
	if err := read(ctx, index, base+"head", &head); err != nil {
		return false, err
	}
	if head.ChainID != n.ID {
		return false, ErrNetwork
	}
	if age := time.Since(head.Timestamp); head.Level < 1 || head.Level > math.MaxInt32 || age > 5*time.Minute || age < -time.Minute || head.KnownLevel-head.Level > 8 {
		return false, ErrStale
	}
	// GET /operations/{hash} включает и reveal, и все внутренние операции.
	var ops []indexedOperation
	if err := read(ctx, index, base+"operations/"+hash, &ops); err != nil {
		return false, err
	}
	if ops == nil || len(ops) > len(lines)+1 {
		return false, ErrInvalid
	}
	if len(ops) == 0 {
		return false, nil
	}
	level, block := ops[0].Level, ops[0].Block
	if level <= minLevel || level > math.MaxInt32 || !confirmationBlock.MatchString(block) {
		return false, ErrInvalid
	}
	if head.Level-level < 2 || local.Level-level < 2 {
		return false, nil
	}

	// Путь RPC содержит только уровень, хеш блока локальной сети и индекс.
	// Ни адреса, ни суммы из индексатора в запросы к узлу не подставляются.
	root := fmt.Sprintf("http://127.0.0.1:%d/chains/main/blocks/", localPort)
	var canonical string
	if err := read(ctx, confirmationRPC, root+strconv.FormatInt(level, 10)+"/hash", &canonical); err != nil {
		return false, err
	}
	if canonical != block {
		return false, ErrNetwork
	}
	var hashes []string
	if err := read(ctx, confirmationRPC, root+canonical+"/operation_hashes/3", &hashes); err != nil {
		return false, err
	}
	offset := -1
	for i, h := range hashes {
		if h == hash {
			if offset >= 0 {
				return false, ErrInvalid
			}
			offset = i
		}
	}
	if offset < 0 {
		return false, ErrInvalid
	}
	var group confirmationGroup
	if err := read(ctx, confirmationRPC, root+canonical+"/operations/3/"+strconv.Itoa(offset)+"?metadata=always", &group); err != nil {
		return false, err
	}
	if group.ChainID != n.ID || group.Hash != hash || len(group.Contents) != len(ops) {
		return false, ErrInvalid
	}
	if ctx.Err() != nil {
		return false, ErrUnavailable
	}
	err = group.verify(ops, manager, want)
	return err == nil, err
}

// Порядок выдачи TzKT может отличаться. Сопоставляем по counter.
// Допустим только один reveal перед переводами, без вызовов контрактов.
func (group confirmationGroup) verify(ops []indexedOperation, manager string, want map[string]int64) error {
	indexed := make(map[int64]indexedOperation, len(ops))
	for _, op := range ops {
		if _, duplicate := indexed[op.Counter]; duplicate || op.Counter <= 0 || op.Level != ops[0].Level || op.Block != ops[0].Block ||
			op.Hash != group.Hash || op.Sender.Address != manager || op.Nonce != nil || op.HasInternals {
			return ErrInvalid
		}
		indexed[op.Counter] = op
	}
	var prev int64
	var applied, failed bool
	for i, tx := range group.Contents {
		counter, err := strconv.ParseInt(tx.Counter, 10, 64)
		op, ok := indexed[counter]
		if err != nil || !ok || strconv.FormatInt(counter, 10) != tx.Counter || i > 0 && counter != prev+1 || tx.Kind != op.Type ||
			tx.Source != manager || tx.Metadata.Result.Status != op.Status || len(tx.Metadata.Internal) != 0 {
			return ErrInvalid
		}
		prev = counter
		// В откатившейся группе после первой ошибки пропущены все
		// остальные переводы. Не принимаем смешанные или неполные статусы.
		switch {
		case op.Status == "applied" && (i == 0 || applied):
			applied = true
		case op.Status == "failed" && !applied && !failed:
			failed = true
		case op.Status == "backtracked" && !applied && !failed:
		case op.Status == "skipped" && failed:
		default:
			return ErrInvalid
		}
		if tx.Kind == "reveal" && i == 0 && tx.Destination == "" && tx.Amount == "" && tx.Parameters == nil && op.Target.Address == "" && op.Amount == 0 {
			continue
		}
		if tx.Kind != "transaction" || tx.Destination != op.Target.Address || op.Amount <= 0 || want[tx.Destination] != op.Amount ||
			tx.Amount != strconv.FormatInt(op.Amount, 10) || tx.Parameters != nil && (tx.Parameters.Entrypoint != "default" || tx.Parameters.Value.Prim != "Unit") {
			return ErrInvalid
		}
		delete(want, tx.Destination)
	}
	if len(want) != 0 || !applied && !failed {
		return ErrInvalid
	}
	if failed {
		return ErrFailed
	}
	return nil
}
