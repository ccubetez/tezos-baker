// Package account читает публичные данные бейкера из локальной ноды выбранной сети.
package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"baker/internal/chain"
	"baker/internal/octez"
)

const (
	base58  = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	horizon = 16
)

// Report.Ready характеризует только допуск адреса по протоколу на момент
// проверки. О правах в этом цикле и готовности подписанта он не говорит.
type Report struct {
	Address         string    `json:"address"`
	Balance         string    `json:"balance"`
	Staked          string    `json:"staked"`
	Power           string    `json:"power"`
	MinimumPower    string    `json:"minimumPower"`
	MinimumStake    string    `json:"minimumStake"`
	Delegate        string    `json:"delegate"`
	Consensus       string    `json:"consensus"`
	Pending         string    `json:"pending"`
	PendingCycle    int64     `json:"pendingCycle"`
	PendingCount    int       `json:"pendingCount"`
	Cycle           int64     `json:"cycle"`
	CyclePosition   int64     `json:"cyclePosition"`
	BlocksPerCycle  int64     `json:"blocksPerCycle"`
	BlockDelay      int64     `json:"blockDelay"`
	ActivationDelay int64     `json:"activationDelay"`
	ActivationLevel int64     `json:"activationLevel"`
	HeadTime        time.Time `json:"headTime"`
	EvidenceLevel   int64     `json:"evidenceLevel"`
	Forbidden       bool      `json:"forbidden"`
	Companion       string    `json:"companion"`
	Next            string    `json:"next"`
	NextKind        string    `json:"nextKind"` // attestation, baking, reserve, none; "" if unavailable
	NextLevel       int64     `json:"nextLevel"`
	NextRound       int64     `json:"nextRound"`
	NextTime        int64     `json:"nextTime"` // Estimated Unix seconds, 0 if unavailable.
	Attestation     Duty      `json:"-"`
	Baking          Duty      `json:"-"`
	Reserve         Duty      `json:"-"`
	Evidence        string    `json:"evidence"`
	Hint            string    `json:"hint"`
	Level           int64     `json:"level"`
	Ready           bool      `json:"ready"`
	Missed          int64     `json:"missed"` // -1, если нет данных
	DAL             string    `json:"dal"`
	DALAttested     int64     `json:"dalAttested"` // -1 if unavailable
	DALAttestable   int64     `json:"dalAttestable"`
	snapshotHash    string

	Policy *StakingPolicy `json:"policy"`
}

func checked58(s string, size int) []byte {
	var v big.Int
	for _, ch := range s {
		i := strings.IndexRune(base58, ch)
		if i < 0 {
			return nil
		}
		v.Mul(&v, big.NewInt(58))
		v.Add(&v, big.NewInt(int64(i)))
	}
	b := v.Bytes()
	if len(b) != size+4 {
		return nil
	}
	sum := sha256.Sum256(b[:size])
	sum = sha256.Sum256(sum[:])
	if !bytes.Equal(b[size:], sum[:4]) {
		return nil
	}
	return b[:size]
}

func Valid(s string) bool {
	if len(s) != 36 || s[:2] != "tz" {
		return false
	}
	b := checked58(s, 23)
	if len(b) == 0 || b[0] != 6 || b[1] != 161 {
		return false
	}
	switch b[2] {
	case 159, 161, 164, 166:
		return true
	}
	return false
}

type localRPC string

var notFound = errors.New("RPC не нашёл запись")
var invalidNetwork = errors.New("Локальная нода не подтвердила выбранную сеть")
var httpLocal = http.Client{
	Transport:     &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4, IdleConnTimeout: 15 * time.Second, MaxResponseHeaderBytes: 32768},
	Timeout:       3 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func endpoint(port int) localRPC { return localRPC("http://127.0.0.1:" + strconv.Itoa(port)) }
func (r localRPC) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, string(r)+path, nil)
	if err != nil {
		return err
	}
	res, err := httpLocal.Do(req)
	if err != nil {
		return errors.New("Локальный RPC недоступен")
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return notFound
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("Ошибка локального RPC (HTTP %d)", res.StatusCode)
	}
	const capBytes = 8 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, capBytes+1))
	if err != nil || len(body) > capBytes || json.Unmarshal(body, out) != nil {
		return errors.New("Неполный ответ локального RPC")
	}
	return nil
}

func (r localRPC) verify(ctx context.Context) error {
	var id string
	if err := r.get(ctx, "/chains/main/chain_id", &id); err != nil {
		return err
	}
	if id != octez.ChainID {
		return invalidNetwork
	}
	var genesis string
	if err := r.get(ctx, "/chains/main/blocks/genesis/hash", &genesis); err != nil {
		return err
	}
	if genesis != octez.Genesis {
		return invalidNetwork
	}
	return nil
}

type key struct {
	Active *struct {
		PKH string `json:"pkh"`
		PK  string `json:"pk"`
	} `json:"active"`
	Pendings json.RawMessage `json:"pendings"`
}

// Если схема ключей изменилась, нельзя считать очередь пустой или ключ активным.
func (k *key) UnmarshalJSON(data []byte) error {
	type wire key
	var decoded wire
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&decoded) != nil || decoded.Active != nil && !walletKeyValid(decoded.Active.PKH, decoded.Active.PK) {
		return walletDataError
	}
	*k = key(decoded)
	return nil
}

func (k key) address() string {
	if k.Active != nil && Valid(k.Active.PKH) {
		return k.Active.PKH
	}
	return ""
}

type delegate struct {
	policySnapshot
	Deactivated   *bool  `json:"deactivated"`
	IsForbidden   *bool  `json:"is_forbidden"`
	Staked        string `json:"own_staked"`
	Power         string `json:"baking_power"`
	Consensus     key    `json:"consensus_key"`
	Companion     key    `json:"companion_key"`
	Participation struct {
		Missed *int64 `json:"missed_levels"`
	} `json:"participation"`
	DAL struct {
		Attested  *int64 `json:"delegate_attested_dal_slots"`
		Available *int64 `json:"delegate_attestable_dal_slots"`
	} `json:"dal_participation"`
}

// Значения RPC в микротезах. Не округляем через float64.
func amount(s string) (int64, string) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 || strings.HasPrefix(s, "+") {
		return -1, ""
	}
	text := fmt.Sprintf("%d.%06d", n/1_000_000, n%1_000_000)
	return n, strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}

func (block localRPC) checkManager(ctx context.Context, address string) error {
	if chain.Current().Name != "mainnet" {
		return nil
	}
	var manager string
	if err := block.get(ctx, "/context/contracts/"+address+"/manager_key", &manager); err != nil {
		return err
	}
	if !walletKeyValid(address, manager) {
		return walletDataError
	}
	return nil
}

func Inspect(ctx context.Context, port int, address string) (Report, error) {
	report := Report{Missed: -1, DALAttested: -1, DALAttestable: -1, Delegate: "unknown"}
	if !Valid(address) {
		return report, errors.New("Укажите публичный адрес Tezos формата tz1–tz4")
	}
	if port <= 0 || port > 65535 {
		return report, errors.New("Некорректный порт RPC")
	}
	report.Address = address
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	head, block, err := endpoint(port).verifiedHead(ctx)
	if err != nil {
		return report, err
	}
	report.Level, report.HeadTime, report.snapshotHash = head.Level, head.Timestamp, head.Hash
	var constants parameters
	if err := block.get(ctx, "/context/constants", &constants); err != nil {
		return report, err
	}
	if err := report.loadClock(ctx, block, constants); err != nil {
		return report, err
	}
	minStake, stakeText := amount(constants.Stake)
	minPower, powerText := amount(constants.Power)
	report.MinimumStake, report.MinimumPower = stakeText, powerText

	var c struct {
		Balance  string `json:"balance"`
		Delegate string `json:"delegate"`
	}
	contract := "/context/contracts/" + address
	if err := block.get(ctx, contract, &c); err != nil {
		if errors.Is(err, notFound) {
			report.Hint = "Адрес не найден. Проверьте адрес и выбранную сеть."
			return report, nil
		}
		return report, err
	}
	_, report.Balance = amount(c.Balance)
	if report.Balance == "" || c.Delegate != "" && !Valid(c.Delegate) {
		return report, errors.New("Узел вернул неполные данные адреса")
	}
	if c.Delegate != address {
		report.Delegate = "none"
		var stake string
		if block.get(ctx, contract+"/staked_balance", &stake) == nil {
			_, report.Staked = amount(stake)
		}
		switch {
		case report.Balance == "0" && chain.Current().Name == "shadownet":
			report.Hint = "Получите тестовые XTZ в кране Shadownet."
		case c.Delegate != "":
			report.Hint = "Адрес делегирован другому бейкеру. Проверьте существующий стейк перед регистрацией."
		default:
			report.Hint = "Адрес не зарегистрирован как делегат. Для регистрации нужен кошелёк выбранной сети."
		}
		return report, nil
	}
	if err := block.checkManager(ctx, address); err != nil {
		return report, err
	}
	var d delegate
	if err := block.get(ctx, "/context/delegates/"+address, &d); err != nil {
		return report, err
	}
	if d.Deactivated != nil {
		report.Delegate = "active"
		if *d.Deactivated {
			report.Delegate = "inactive"
		}
	}
	report.Consensus, report.Companion = d.Consensus.address(), d.Companion.address()
	report.Forbidden = d.IsForbidden != nil && *d.IsForbidden
	if err := report.activation(d.Consensus); err != nil {
		return report, err
	}
	if _, _, _, err := d.Companion.nextPending(report.Cycle); err != nil {
		return report, err
	}
	if d.Participation.Missed != nil && *d.Participation.Missed >= 0 {
		report.Missed = *d.Participation.Missed
	}
	if d.DAL.Attested != nil && d.DAL.Available != nil && *d.DAL.Attested >= 0 && *d.DAL.Attested <= *d.DAL.Available {
		report.DALAttested, report.DALAttestable = *d.DAL.Attested, *d.DAL.Available
		report.DAL = fmt.Sprintf("%d из %d слотов за цикл", *d.DAL.Attested, *d.DAL.Available)
	}
	stake, staked := amount(d.Staked)
	power, powered := amount(d.Power)
	report.Staked, report.Power = staked, powered
	switch {
	case d.Deactivated == nil || d.IsForbidden == nil || minStake <= 0 || minPower <= 0 || stake < 0 || power < 0:
		report.Hint = "Недостаточно данных протокола для проверки допуска."
	case *d.Deactivated:
		report.Hint = "Делегат неактивен. Проверьте возможность повторной регистрации."
	case *d.IsForbidden:
		report.Hint = "Участие делегата временно ограничено протоколом."
	case stake < minStake:
		report.Hint = "Собственный стейк ниже минимального. Оставьте свободные XTZ на комиссии."
	case power < minPower:
		report.Hint = "Вес для распределения заданий ниже порога сети."
	default:
		report.Ready = true
		switch {
		case report.Consensus == "":
			report.Ready = false
			report.Hint = "Не удалось проверить рабочий ключ."
		case strings.HasPrefix(report.Consensus, "tz4") && !strings.HasPrefix(report.Companion, "tz4"):
			report.Hint = "Для участия в DAL с рабочим ключом tz4 нужен дополнительный активный ключ tz4."
		default:
			report.Hint = "Адрес соответствует порогам сети. Это не подтверждает работу подписанта."
		}
	}
	report.Policy = d.policy(constants.policyConstants, address, report.Cycle)
	report.loadUpcoming(ctx, block)
	report.Evidence, report.EvidenceLevel = evidence(ctx, block, address, head.Level)
	if err := ctx.Err(); err != nil {
		report.Ready = false
		return report, errors.New("Проверка адреса прервана. Обновите данные узла")
	}
	return report, nil
}
