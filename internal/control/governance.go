package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/platform"
)

// Снимок голосования запрашивается только для открытой вкладки. Опрос не
// запускает подписант, не обращается к TzKT и не меняет голос Liquidity Baking.
type governanceService struct {
	cache   *governanceCache
	read    func(context.Context, int, string) (account.Governance, error)
	prepare func(context.Context, int, string, account.VoteChoice) (account.VotePlan, error)
	inject  func(context.Context, int, string, account.VotePlan, string, func(string) bool) (string, error)
}
type governanceCache struct {
	network, address string
	cancel           context.CancelFunc
	next             time.Time
	data             *account.Governance
	failed           bool
}

type GovernanceState struct {
	Status, Problem string
	Busy, CanVote   bool
	Data            *account.Governance
	Pending         *VotePending
}
type VotePending struct {
	account.VoteChoice
	Status, Hash string
	CanReset     bool
}

var (
	voteChanged        = errors.New("Данные голосования изменились. Обновите раздел «Голосования» и проверьте выбор заново")
	voteLedgerError    = errors.New("Не удалось проверить журнал голосований. Отправка заблокирована")
	voteVerifyError    = errors.New("Не удалось сверить операцию голосования с узлом. Голос не отправлен")
	voteSignatureError = errors.New("Подпись или предварительная проверка голоса не прошла. Голос не отправлен")
	voteUnknown        = errors.New("Узел не подтвердил отправку. Проверьте голос в разделе «Голосования» перед повторной попыткой")
	voteExpired        = errors.New("Сеанс голосования истёк. Откройте раздел «Голосования» ещё раз")
)

func (c *Controller) clearGovernanceLocked() {
	if p := c.governance.cache; p != nil && p.cancel != nil {
		p.cancel()
	}
	c.governance.cache = nil
	if c.wallet.intent == "governance" {
		c.clearWalletLocked()
	}
}
func voteFresh(now, stamp time.Time) bool {
	age := now.Sub(stamp)
	return age >= -15*time.Second && age <= time.Minute
}
func (c *Controller) votingNodeLocked(now time.Time) bool {
	s := &c.s
	n := chain.Current()
	return c.ctx.Err() == nil && !c.switching && s.Config.Network == n.Name && s.NetworkName == n.Name && s.NetworkID == n.ID && s.Node.ChainID == n.ID && s.Task == "node" && s.Phase == "ready" && s.Node.Synced && voteFresh(now, s.Node.HeadTime)
}

func (c *Controller) refreshGovernanceLocked(now time.Time, manual bool) {
	if !c.votingNodeLocked(now) {
		return
	}
	cfg := c.s.Config
	p := c.governance.cache
	if p == nil || p.address != cfg.Address || p.network != cfg.Network {
		c.clearGovernanceLocked()
		p = &governanceCache{network: cfg.Network, address: cfg.Address}
		c.governance.cache = p
	}
	if p.cancel != nil || !manual && now.Before(p.next) {
		return
	}
	read := c.governance.read
	if read == nil {
		read = account.InspectGovernance
	}
	ctx, cancel := context.WithTimeout(c.ctx, 12*time.Second)
	p.cancel = cancel
	c.spawn(func() {
		defer cancel()
		snapshot, err := read(ctx, rpcPort, p.address)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.governance.cache != p {
			return
		}
		p.cancel = nil
		now := time.Now()
		p.next = now.Add(6 * time.Second)
		if err != nil || ctx.Err() != nil || !c.votingNodeLocked(now) || snapshot.Address != p.address || snapshot.Protocol != c.s.Node.Protocol ||
			!voteFresh(now, snapshot.HeadTime) || snapshot.Level < 1 || p.data != nil && snapshot.Level < p.data.Level {
			p.failed = true
			return
		}
		p.data = &snapshot
		p.failed = false
		if snapshot.Remaining > 10 {
			p.next = now.Add(15 * time.Second)
		}
	})
}
func (c *Controller) governanceViewLocked() *GovernanceState {
	now := time.Now()
	c.refreshGovernanceLocked(now, false)
	v := &GovernanceState{Status: "waiting"}
	p := c.governance.cache
	if p == nil || p.network != c.s.Config.Network || p.address != c.s.Config.Address {
		return v
	}
	v.Data = p.data
	g := v.Data
	switch {
	case !c.votingNodeLocked(now):
		if g != nil {
			v.Status = "stale"
		}
	case g == nil:
		if p.cancel != nil {
			v.Status = "loading"
		} else {
			v.Status = "error"
		}
	case p.failed || !voteFresh(now, g.HeadTime) || g.Protocol != c.s.Node.Protocol:
		v.Status = "stale"
	default:
		v.Status = "ready"
	}
	v.Busy = p.cancel != nil && (p.failed || g == nil)
	if v.Status != "ready" {
		return v
	}
	if g.Address != "" {
		pending, err := c.votePendingLocked(*g)
		if err != nil {
			v.Problem = "storage"
			return v
		}
		v.Pending = pending
	}
	switch {
	case c.s.Config.WatchOnly:
		v.Problem = "watch"
	case g.Address == "":
		v.Problem = "address"
	case !strings.HasPrefix(g.Address, "tz1") || g.Protocol != account.BindProtocol:
		v.Problem = "unsupported"
	case v.Pending != nil && v.Pending.Status != "confirmed":
		v.Problem = "pending"
	case c.s.Wallet.Busy || c.launch != nil || c.updatingLocked() || !c.walletSettledLocked():
		v.Problem = "busy"
	case !c.walletReadyForLocked("governance") || g.Power == "0" || g.Power == "":
		v.Problem = "ineligible"
	case g.Remaining <= 1:
		v.Problem = "closing"
	case g.Phase == "proposal":
		v.CanVote = g.ProposalsLeft > 0 && len(g.Proposals) > len(g.Supported)
	case g.Phase == "exploration" || g.Phase == "promotion":
		v.CanVote = g.Ballot == "" && account.ValidProtocolHash(g.Proposal)
	}
	return v
}

// Журнал содержит только намерение и ожидаемый хеш. Записывается до
// единственной попытки отправки. Подпись и байты операции сюда не попадают.
type voteRecord struct {
	account.VoteChoice
	Network, Manager, Hash, Status string
	Level, MaxTTL                  int64
}

func (c *Controller) voteFile() string {
	return "governance-" + c.s.Config.Network + "-" + c.s.Config.Address + ".json"
}
func (c *Controller) voteRecordLocked() (*voteRecord, error) {
	cfg := c.s.Config
	if !account.Valid(cfg.Address) || cfg.Network != chain.Current().Name || platform.PrivateDir(c.home) != nil {
		return nil, voteLedgerError
	}
	f, err := os.OpenFile(filepath.Join(c.home, c.voteFile()), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, voteLedgerError
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 2048 {
		return nil, voteLedgerError
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink != 1 || st.Uid != uint32(os.Getuid()) {
		return nil, voteLedgerError
	}
	var r voteRecord
	d := json.NewDecoder(io.LimitReader(f, 2049))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF || r.Network != cfg.Network || r.Manager != cfg.Address || !r.Valid() ||
		!account.ValidOperationHash(r.Hash) || r.Level < 1 || r.Level > 1<<31-1 || r.MaxTTL < 0 || r.MaxTTL > 32767 ||
		(r.Status != "unknown" && r.Status != "submitted" && r.Status != "cleared") {
		return nil, voteLedgerError
	}
	if r.Status == "cleared" {
		return nil, nil
	}
	return &r, nil
}
func (c *Controller) saveVoteLocked(r voteRecord) error {
	if r.Manager != c.s.Config.Address || r.Network != c.s.Config.Network || platform.PrivateDir(c.home) != nil || platform.Store(c.home, c.voteFile(), r) != nil {
		return voteLedgerError
	}
	return nil
}
func (r voteRecord) reflected(g account.Governance) bool {
	if g.Address != r.Manager || g.Period != r.Period || g.Phase != r.Phase || g.Level <= r.Level {
		return false
	}
	if r.Choice == "support" {
		return slices.Contains(g.Supported, r.Proposal)
	}
	return g.Proposal == r.Proposal && g.Ballot == r.Choice
}
func (c *Controller) votePendingLocked(g account.Governance) (*VotePending, error) {
	r, err := c.voteRecordLocked()
	if err != nil {
		return nil, err
	}
	if r != nil && r.Period > g.Period {
		return nil, voteLedgerError
	}
	var pending *VotePending
	if r != nil && r.Period == g.Period {
		if r.Phase != g.Phase {
			return nil, voteLedgerError
		}
		pending = &VotePending{VoteChoice: r.VoteChoice, Hash: r.Hash, Status: r.Status}
		if r.reflected(g) {
			pending.Status = "confirmed"
		} else {
			// Ждём, пока ветка гарантированно выйдет за срок жизни операции.
			pending.CanReset = !c.s.Wallet.Busy && c.walletReadyForLocked("governance") && r.MaxTTL > 0 && g.MaxTTL > 0 && g.Level > r.Level+max(r.MaxTTL, g.MaxTTL)+2 && r.Allowed(g)
			return pending, nil
		}
	}
	if c.wallet.intent == "governance" && c.s.Wallet.Busy && c.wallet.manager == g.Address && c.wallet.vote.choice.Period == g.Period {
		return &VotePending{VoteChoice: c.wallet.vote.choice, Status: "review"}, nil
	}
	return pending, nil
}
func (c *Controller) governanceCommandLocked(cmd, value string) error {
	switch cmd {
	case "governanceRefresh":
		if value != "" {
			return voteChanged
		}
		c.refreshGovernanceLocked(time.Now(), true)
		return nil
	case "governanceReset":
		s := c.governanceViewLocked()
		if s.Status != "ready" || s.Pending == nil || !s.Pending.CanReset || c.s.Config.WatchOnly || !c.walletReadyForLocked("governance") {
			return voteChanged
		}
		p := s.Pending
		if value != strings.Join([]string{c.s.Config.Network, c.s.Config.Address, strconv.FormatInt(p.Period, 10), p.Hash}, ":") {
			return voteChanged
		}
		r, err := c.voteRecordLocked()
		if err != nil || r == nil || p.Hash != r.Hash || p.VoteChoice != r.VoteChoice {
			return voteChanged
		}
		r.Status = "cleared"
		if err := c.saveVoteLocked(*r); err != nil {
			return err
		}
		if c.wallet.intent == "governance" {
			c.clearWalletLocked()
		}
		return nil
	}
	return voteChanged
}
