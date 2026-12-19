package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
)

// Суммы в XTZ не входят в параметры. Limit — миллионные доли
// собственного стейка, Edge — миллиардные доли наград стейкеров.
type PolicyDraft struct {
	Limit, Edge, PreviousLimit, PreviousEdge, MaxLimit, Delay int64
}

var policyChanged = errors.New("Параметры стейкинга изменились или недоступны. Проверьте их в разделе «Бейкер» и откройте Temple заново")
var invalidPayout = errors.New("Проверьте адрес и укажите комиссию от 0 до 100% с точностью до двух знаков")
var localPercent = regexp.MustCompile(`^(?:0|[1-9][0-9]?)(?:\.[0-9]{1,2})?$|^100(?:\.0{1,2})?$`)

// Нулевые значения допустимы только при явном выборе. Проверяем и
// входящий запрос, и повторное чтение незавершённой операции с диска.
func (p *PolicyDraft) UnmarshalJSON(b []byte) error {
	var fields struct{ Limit, Edge, PreviousLimit, PreviousEdge, MaxLimit, Delay *int64 }
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&fields) != nil || fields.Limit == nil || fields.Edge == nil || fields.PreviousLimit == nil || fields.PreviousEdge == nil || fields.MaxLimit == nil || fields.Delay == nil {
		return policyChanged
	}
	*p = PolicyDraft{Limit: *fields.Limit, Edge: *fields.Edge, PreviousLimit: *fields.PreviousLimit, PreviousEdge: *fields.PreviousEdge, MaxLimit: *fields.MaxLimit, Delay: *fields.Delay}
	if !p.valid() {
		return policyChanged
	}
	return nil
}
func (p PolicyDraft) valid() bool {
	return p.Delay >= 0 && p.Delay < math.MaxInt32 && p.MaxLimit > 0 && p.MaxLimit <= math.MaxInt32 &&
		p.Limit >= 0 && p.Limit <= p.MaxLimit && p.Edge >= 0 && p.Edge <= 1_000_000_000 &&
		p.PreviousLimit >= 0 && p.PreviousLimit <= math.MaxInt32 && p.PreviousEdge >= 0 && p.PreviousEdge <= 1_000_000_000 &&
		(p.Limit != p.PreviousLimit || p.Edge != p.PreviousEdge)
}
func (p PolicyDraft) matches(current *account.StakingPolicy) bool {
	return current != nil && p.valid() && len(current.Pending) == 0 && current.Limit == p.PreviousLimit &&
		current.Edge == p.PreviousEdge && current.MaxLimit == p.MaxLimit && current.Delay == p.Delay
}
func (p PolicyDraft) reflected(current *account.StakingPolicy) bool {
	if current == nil || !p.valid() {
		return false
	}
	if current.Limit == p.Limit && current.Edge == p.Edge {
		return true
	}
	for _, change := range current.Pending {
		if change.Limit == p.Limit && change.Edge == p.Edge {
			return true
		}
	}
	return false
}

// Специальный сеанс не даёт прав на stake, смену ключа или перевод XTZ.
// Вкладка без черновика может только проверить запись журнала.
func (c *Controller) policySessionLocked(intent string) (PolicyDraft, bool, error) {
	var p PolicyDraft
	if !c.walletReadyForLocked("policy") {
		return p, false, policyChanged
	}
	a, err := c.attemptLocked()
	if err != nil {
		return p, false, err
	}
	if intent == "policy" {
		if a == nil || a.Kind != "policy" || a.Policy == nil {
			return p, false, policyChanged
		}
		return *a.Policy, true, nil
	}
	if a != nil {
		return p, false, attemptError
	}
	parts := strings.Split(intent, ":")
	if len(parts) != 9 || parts[0] != "policy" || parts[1] != c.s.Config.Network || parts[2] != c.s.Config.Address {
		return p, false, policyChanged
	}
	for i, field := range []*int64{&p.PreviousLimit, &p.PreviousEdge, &p.MaxLimit, &p.Delay, &p.Limit, &p.Edge} {
		v, e := strconv.ParseInt(parts[i+3], 10, 64)
		if e != nil || v < 0 || strconv.FormatInt(v, 10) != parts[i+3] {
			return p, false, policyChanged
		}
		*field = v
	}
	if !p.matches(c.s.Report.Policy) {
		return p, false, policyChanged
	}
	return p, false, nil
}

func (c *Controller) policyReadyLocked() bool {
	n := chain.Current()
	return c.s.Config.Network == n.Name && c.s.NetworkName == n.Name && c.s.NetworkID == n.ID &&
		c.s.Node.Protocol == account.BindProtocol && c.freshReportLocked(time.Now()) && !c.s.Report.Forbidden
}

func (c *Controller) setPayoutFeeLocked(value string) error {
	cfg := c.s.Config
	parts := strings.Split(value, ":")
	if cfg.WatchOnly || !account.Valid(cfg.Address) || len(parts) != 3 || parts[0] != cfg.Network || parts[1] != cfg.Address ||
		(parts[2] != "" && !localPercent.MatchString(parts[2])) {
		return invalidPayout
	}
	if c.s.Wallet.Busy {
		return busy
	}
	cfg.PayoutFee = parts[2]
	if cfg.PayoutFee == "" {
		cfg.Payments.Enabled = false
	}
	if err := c.save(cfg); err != nil {
		return err
	}
	c.refreshPayoutsLocked()
	return nil
}
