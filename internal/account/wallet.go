package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"

	"golang.org/x/crypto/blake2b"
)

// WalletInfo — публичное состояние одного блока. Все суммы в микротезах.
// Для нового назначения ожидаемый цикл активации равен Cycle + Delay + 1.
type WalletInfo struct {
	Policy                                               *StakingPolicy
	Level, Cycle, Delay, PendingCycle                    int64
	Active, Pending, Balance, Staked, MinPower, MinStake string
}

// ValidOperationHash проверяет префикс и контрольную сумму хеша операции Tezos.
func ValidOperationHash(hash string) bool {
	return len(hash) == 51 && hash[0] == 'o' && bytes.HasPrefix(checked58(hash, 34), []byte{5, 116})
}

var walletDataError = errors.New("Узел вернул неполные данные делегата или сети. Обновите состояние узла")

func walletAmount(s string, positive bool) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n >= 0 && (!positive || n > 0) && strconv.FormatInt(n, 10) == s
}

// Octez 26 возвращает pk и pkh вместе. Адрес должен соответствовать публичному ключу.
func walletKeyValid(pkh, pk string) bool {
	if !Valid(pkh) || len(pk) < 54 || len(pk) > 76 || pk[0] == '1' {
		return false
	}
	var prefix []byte
	var size int
	switch pkh[:3] {
	case "tz1":
		prefix, size = []byte{13, 15, 37, 217}, 32
	case "tz2":
		prefix, size = []byte{3, 254, 226, 86}, 33
	case "tz3":
		prefix, size = []byte{3, 178, 139, 127}, 33
	case "tz4":
		prefix, size = []byte{6, 149, 135, 204}, 48
	default:
		return false
	}
	raw := checked58(pk, size+len(prefix))
	if !bytes.HasPrefix(raw, prefix) {
		return false
	}
	h, _ := blake2b.New(20, nil)
	h.Write(raw[len(prefix):])
	return bytes.Equal(checked58(pkh, 23)[3:], h.Sum(nil))
}

// ValidPublicKey проверяет контрольные суммы, тип и точный хеш публичного ключа.
func ValidPublicKey(pkh, pk string) bool { return walletKeyValid(pkh, pk) }

// Ed25519Public возвращает только проверенные публичные байты ключа tz1.
func Ed25519Public(pkh, pk string) (hash, public []byte, ok bool) {
	if !walletKeyValid(pkh, pk) || pkh[:3] != "tz1" {
		return nil, nil, false
	}
	return checked58(pkh, 23)[3:], checked58(pk, 36)[4:], true
}

// Схема /context/delegates/<адрес>/consensus_key. Отсутствие pendings штатно.
// Неизвестная схема или повреждённый элемент не должны выглядеть как пустая очередь.
func (k key) nextPending(cycle int64) (string, int64, int, error) {
	if len(k.Pendings) == 0 {
		return "", 0, 0, nil
	}
	var changes []struct {
		Cycle   int64 `json:"cycle"`
		PK, PKH string
	}
	d := json.NewDecoder(bytes.NewReader(k.Pendings))
	d.DisallowUnknownFields()
	if d.Decode(&changes) != nil || changes == nil {
		return "", 0, 0, walletDataError
	}
	var upcoming string
	var next int64
	seen := make(map[int64]bool)
	for _, change := range changes {
		if change.Cycle <= cycle || change.Cycle > math.MaxInt32 || seen[change.Cycle] || !walletKeyValid(change.PKH, change.PK) {
			return "", 0, 0, walletDataError
		}
		seen[change.Cycle] = true
		if next == 0 || change.Cycle < next {
			next = change.Cycle
			upcoming = change.PKH
		}
	}
	return upcoming, next, len(changes), nil
}

// InspectWallet читает только локальный RPC. Перед операцией контроллер отдельно
// проверяет готовность управляемого узла. Все запросы контекста закреплены за одним блоком.
func InspectWallet(ctx context.Context, port int, address string) (WalletInfo, error) {
	var empty WalletInfo
	if port < 1 || port > 65535 || !Valid(address) {
		return empty, errors.New("Проверьте адрес делегата и порт локального RPC")
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	head, block, err := endpoint(port).verifiedHead(ctx)
	if err != nil {
		return empty, err
	}
	var constants parameters
	if err := block.get(ctx, "/context/constants", &constants); err != nil {
		return empty, err
	}
	report := Report{Level: head.Level, HeadTime: head.Timestamp}
	if err := report.loadClock(ctx, block, constants); err != nil {
		return empty, err
	}
	if !walletAmount(constants.Stake, true) || !walletAmount(constants.Power, true) {
		return empty, walletDataError
	}
	var contract struct {
		Delegate string `json:"delegate"`
		Balance  string `json:"balance"`
	}
	if err := block.get(ctx, "/context/contracts/"+address, &contract); err != nil {
		return empty, err
	}
	if contract.Delegate != address {
		return empty, errors.New("Выберите в Temple адрес, зарегистрированный как делегат выбранной сети")
	}
	if err := block.checkManager(ctx, address); err != nil {
		return empty, err
	}
	var d delegate
	if err := block.get(ctx, "/context/delegates/"+address, &d); err != nil {
		return empty, err
	}
	if d.Deactivated == nil || d.IsForbidden == nil || !walletAmount(contract.Balance, false) || !walletAmount(d.Staked, false) {
		return empty, walletDataError
	}
	if *d.Deactivated || *d.IsForbidden {
		return empty, errors.New("Участие делегата приостановлено")
	}
	if d.Consensus.Active == nil {
		return empty, walletDataError
	}
	if err := report.activation(d.Consensus); err != nil {
		return empty, err
	}
	info := WalletInfo{
		Policy: d.policy(constants.policyConstants, address, report.Cycle),
		Level:  head.Level, Cycle: report.Cycle, Delay: report.ActivationDelay,
		Balance: contract.Balance, Staked: d.Staked, MinStake: constants.Stake, MinPower: constants.Power,
		Active: d.Consensus.Active.PKH, Pending: report.Pending, PendingCycle: report.PendingCycle,
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return info, nil
}
