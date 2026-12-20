package control

import (
	"context"
	"crypto/rand"
	"errors"
	"strconv"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
)

// Сеанс Temple разрешает только выбор, сделанный в основном окне.
// Подписание идёт ключом делегата, доступ к ключу консенсуса не нужен.
type voteSession struct {
	choice               account.VoteChoice
	plan                 account.VotePlan
	status, hash         string
	maxTTL               int64
	consumed, submitting bool
}
type WalletVote struct {
	account.VoteChoice
	Status, Hash, ID, Branch, Payload string
	Level                             int64
}

func (c *Controller) startVoteLocked(id, intent string) error {
	p := strings.Split(intent, ":")
	if id == "" || len(p) != 7 || p[0] != "governance" || p[1] != c.s.Config.Network || p[2] != c.s.Config.Address || c.s.Wallet.Busy || !c.walletReadyForLocked("governance") {
		return voteChanged
	}
	period, err := strconv.ParseInt(p[3], 10, 32)
	if err != nil || strconv.FormatInt(period, 10) != p[3] {
		return voteChanged
	}
	choice := account.VoteChoice{Period: period, Phase: p[4], Proposal: p[5], Choice: p[6]}
	state := c.governanceViewLocked()
	if !state.CanVote || state.Data == nil || !choice.Allowed(*state.Data) {
		return voteChanged
	}
	c.wallet = walletSession{id: id, intent: "governance", manager: p[2], key: c.s.LocalKey.Address, expires: time.Now().Add(WalletTTL), vote: voteSession{choice: choice, status: "draft", maxTTL: state.Data.MaxTTL}}
	c.s.Wallet = WalletStatus{Address: p[2]}
	return nil
}
func (c *Controller) voteViewLocked(prepared bool) WalletView {
	w := &c.wallet
	v := w.vote
	info := &WalletVote{VoteChoice: v.choice, ID: w.request, Branch: v.plan.Branch, Level: v.plan.Level, Status: v.status, Hash: v.hash}
	if prepared {
		info.Payload = v.plan.Payload
	}
	n := chain.Current()
	return WalletView{WalletStatus: c.s.Wallet, Intent: "governance", Chain: n.ID, RPC: n.RPC, Language: c.s.Language, Vote: info}
}

func (c *Controller) voteLiveLocked(id string) bool {
	return c.wallet.intent == "governance" && c.walletValidLocked(id) && c.wallet.manager == c.s.Wallet.Address && c.walletSettledLocked()
}

// Параметры запроса сверяются целиком. В частности, голосование не может
// одновременно содержать перевод, параметры стейкинга или произвольные байты.
func (c *Controller) voteCall(ctx context.Context, id string, d WalletAction) (WalletView, error) {
	var empty WalletView
	c.mu.Lock()
	c.expireSigningLocked()
	if ctx.Err() != nil || !c.voteLiveLocked(id) {
		c.mu.Unlock()
		return empty, voteExpired
	}
	w := &c.wallet
	if d.Cmd == "info" && d == (WalletAction{Cmd: "info"}) {
		view := c.voteViewLocked(false)
		c.mu.Unlock()
		return view, nil
	}
	if d.Manager != w.manager {
		c.mu.Unlock()
		return empty, voteChanged
	}
	base := WalletAction{Cmd: d.Cmd, Manager: d.Manager}
	switch d.Cmd {
	case "connected":
		if d != base || w.vote.consumed || c.s.Wallet.Busy {
			break
		}
		c.mu.Unlock()
		if err := c.verifyWalletRPC(ctx); err != nil {
			return empty, err
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() != nil || !c.voteLiveLocked(id) || w.vote.consumed || c.s.Wallet.Busy {
			return empty, voteExpired
		}
		c.s.Wallet.Connected = true
		return c.voteViewLocked(false), nil
	case "disconnect":
		if d != base {
			break
		}
		c.s.Wallet.Connected = false
		if w.vote.status == "review" && !w.vote.submitting {
			c.s.Wallet.Busy = false
			w.vote.plan = account.VotePlan{}
			w.vote.status = "draft"
			w.request = ""
		}
		view := c.voteViewLocked(false)
		c.mu.Unlock()
		return view, nil
	case "prepareVote":
		base.Vote = d.Vote
		base.MainnetConfirmed = chain.Current().Name == "mainnet"
		if d != base || d.Vote == nil || *d.Vote != w.vote.choice || !c.s.Wallet.Connected || w.vote.consumed || w.vote.status != "draft" || c.s.Wallet.Busy {
			break
		}
		// На вкладке всегда только одна попытка. При отмене нужен новый выбор.
		w.vote.consumed = true
		c.s.Wallet.Busy = true
		w.signingUntil = time.Now().Add(25 * time.Second)
		choice := w.vote.choice
		c.mu.Unlock()
		return c.prepareVoteSession(ctx, id, d.Manager, choice)
	case "cancelVote", "injectVote":
		base.ID = d.ID
		if w.vote.submitting || d.ID == "" || d.ID != w.request || !c.s.Wallet.Connected || !c.s.Wallet.Busy || w.vote.status != "review" || !time.Now().Before(w.signingUntil) {
			break
		}
		if d.Cmd == "cancelVote" && d == base {
			w.request = ""
			w.vote.status = "draft"
			w.vote.plan = account.VotePlan{}
			c.s.Wallet.Busy = false
			view := c.voteViewLocked(false)
			c.mu.Unlock()
			return view, nil
		}
		base.Signature = d.Signature
		if d.Cmd != "injectVote" || d != base || len(d.Signature) == 0 || len(d.Signature) > 99 {
			break
		}
		plan := w.vote.plan
		// Погашаем запрос под блокировкой до первого обращения к узлу.
		w.vote.plan.Payload = ""
		w.vote.plan.ManagerPK = ""
		w.signingUntil = time.Now().Add(25 * time.Second)
		w.vote.submitting = true
		c.mu.Unlock()
		return c.submitVoteSession(ctx, id, d, plan)
	}
	c.mu.Unlock()
	return empty, voteChanged
}

func (c *Controller) prepareVoteSession(ctx context.Context, id, manager string, choice account.VoteChoice) (WalletView, error) {
	var empty WalletView
	prepare := c.governance.prepare
	if prepare == nil {
		prepare = account.PrepareVote
	}
	err := c.verifyWalletRPC(ctx)
	var plan account.VotePlan
	if err == nil {
		plan, err = prepare(ctx, rpcPort, manager, choice)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.wallet.id != id || c.wallet.intent != "governance" {
		return empty, voteExpired
	}
	if err != nil || ctx.Err() != nil || !c.voteLiveLocked(id) || !c.s.Wallet.Connected || !c.s.Wallet.Busy ||
		!time.Now().Before(c.wallet.signingUntil) || plan.VoteChoice != choice || plan.Payload == "" || plan.Level < 1 || plan.Branch == "" {
		c.s.Wallet.Busy = false
		if errors.Is(err, wrongRPC) {
			return empty, wrongRPC
		}
		if errors.Is(err, account.ErrVoteStale) {
			return empty, voteChanged
		}
		return empty, voteVerifyError
	}
	c.wallet.vote.plan = plan
	c.wallet.vote.status = "review"
	c.wallet.request = rand.Text()
	c.wallet.signingUntil = time.Now().Add(2 * time.Minute)
	return c.voteViewLocked(true), nil
}

func (c *Controller) submitVoteSession(ctx context.Context, id string, d WalletAction, plan account.VotePlan) (WalletView, error) {
	var empty WalletView
	inject := c.governance.inject
	if inject == nil {
		inject = account.InjectVote
	}
	var record *voteRecord
	var storeErr error
	// Без сохранённого хеша отправки нет. Это также защищает от закрытия
	// окна и потери ответа между приёмом операции и обновлением интерфейса.
	beforeSend := func(hash string) bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		w := &c.wallet
		if record != nil || ctx.Err() != nil || !c.voteLiveLocked(id) || !c.s.Wallet.Connected || !c.s.Wallet.Busy ||
			w.vote.status != "review" || !w.vote.submitting || w.request != d.ID || !time.Now().Before(w.signingUntil) || w.vote.choice != plan.VoteChoice ||
			!account.ValidOperationHash(hash) {
			return false
		}
		p := c.governance.cache
		if p == nil || p.data == nil || p.address != d.Manager || p.network != c.s.Config.Network || p.failed || !plan.Allowed(*p.data) {
			return false
		}
		prior, err := c.voteRecordLocked()
		if err != nil {
			storeErr = err
			return false
		}
		if prior != nil && (prior.Period > plan.Period || prior.Period == plan.Period && !prior.reflected(*p.data)) {
			return false
		}
		r := voteRecord{VoteChoice: plan.VoteChoice, Network: p.network, Manager: d.Manager, Level: plan.Level, MaxTTL: w.vote.maxTTL, Hash: hash, Status: "unknown"}
		if storeErr = c.saveVoteLocked(r); storeErr != nil {
			return false
		}
		record = &r
		return true
	}
	got, err := inject(ctx, rpcPort, d.Manager, plan, d.Signature, beforeSend)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.wallet.id != id || c.wallet.intent != "governance" || c.s.Config.Address != d.Manager {
		if record != nil {
			return empty, voteUnknown
		}
		return empty, voteExpired
	}
	w := &c.wallet
	c.s.Wallet.Busy = false
	w.vote.submitting = false
	if record == nil {
		w.request = ""
		w.vote.plan = account.VotePlan{}
		w.vote.status = "draft"
		if storeErr != nil {
			return empty, voteLedgerError
		}
		if errors.Is(err, account.ErrVoteStale) {
			return empty, voteChanged
		}
		return empty, voteSignatureError
	}
	w.request = d.ID
	w.vote.hash = record.Hash
	w.vote.status = "unknown"
	if err == nil && got == record.Hash {
		previous, readErr := c.voteRecordLocked()
		if readErr == nil && previous != nil && *previous == *record {
			record.Status = "submitted"
			if c.saveVoteLocked(*record) == nil {
				w.vote.status = "submitted"
			}
		}
	}
	c.refreshGovernanceLocked(time.Now(), true)
	return c.voteViewLocked(false), nil
}
