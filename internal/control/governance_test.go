package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
)

const sampleProposal = "PsViennaAZVMmEM7Fm8VfaY6fyRkyLiN7Cv96jM2yJywf24zK1N"
const voteIntent = "governance:shadownet:" + walletManager + ":4:promotion:" + sampleProposal + ":nay"

func votingFixture(t *testing.T) (*Controller, account.Governance, account.VoteChoice) {
	t.Helper()
	c := newLaunchRig(t).Controller
	c.s.LocalKey = account.LocalKey{State: "none"}
	g := account.Governance{Branch: "BLFRwB1hEyYxqmVTNFKi3ZmEV8bWPr18qUnHDxLTsJaRMnUF7ES", Protocol: account.BindProtocol, Address: walletManager, Level: 500, Period: 4, Phase: "promotion", Proposal: sampleProposal, Model: "full", Remaining: 500, HeadTime: time.Now(), Power: "5000", Total: "1000000", MaxTTL: 600}
	v := account.VoteChoice{Period: 4, Phase: g.Phase, Proposal: g.Proposal, Choice: "nay"}
	c.governance.cache = &governanceCache{network: "shadownet", address: walletManager, data: &g, next: time.Now().Add(time.Hour)}
	c.governance.read = func(_ context.Context, port int, m string) (account.Governance, error) {
		if port != rpcPort || m != walletManager {
			t.Error("неверный адрес или порт")
		}
		return g, nil
	}
	c.governance.prepare = func(_ context.Context, port int, m string, x account.VoteChoice) (account.VotePlan, error) {
		if port != rpcPort || m != walletManager || x != v {
			t.Error("выбор изменился")
		}
		return account.VotePlan{VoteChoice: x, Branch: g.Branch, Level: g.Level, Payload: "03-test", ManagerPK: "not-visible"}, nil
	}
	c.governance.inject = func(_ context.Context, port int, m string, p account.VotePlan, sig string, approve func(string) bool) (string, error) {
		if port != rpcPort || m != walletManager || p.VoteChoice != v || sig != "test-signature" {
			t.Error("подмена при отправке")
		}
		if approve(walletHash) {
			return walletHash, nil
		}
		return "", account.ErrVoteStale
	}
	return c, g, v
}

func beginVote(t *testing.T, c *Controller, v account.VoteChoice) WalletAction {
	t.Helper()
	if err := c.StartWalletFor("tab", voteIntent); err != nil {
		t.Fatal(err)
	}
	x := walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	if x.Vote == nil || x.Vote.VoteChoice != v || x.Vote.Status != "draft" || x.Vote.Payload != "" || x.Intent != "governance" {
		t.Fatal(x)
	}
	return WalletAction{Cmd: "prepareVote", Manager: walletManager, Vote: &v}
}
func reviewVote(t *testing.T, c *Controller, v account.VoteChoice) WalletAction {
	t.Helper()
	x := walletOK(t, c, beginVote(t, c, v))
	if x.Vote.Status != "review" || x.Vote.Payload != "03-test" || x.Vote.ID == "" || !x.Busy {
		t.Fatal(x)
	}
	return WalletAction{Cmd: "injectVote", ID: x.Vote.ID, Signature: "test-signature", Manager: walletManager}
}

func TestGovernanceOnDemandAndStale(t *testing.T) {
	c, g, _ := votingFixture(t)
	c.governance.cache = nil
	if c.ReadState(false).Governance != nil || c.governance.cache != nil {
		t.Fatal("запрос за пределами раздела")
	}
	if s := c.ReadTabs(false, true).Governance; s.Status != "loading" || !s.Busy || s.CanVote {
		t.Fatal(s)
	}
	c.wg.Wait()
	if s := c.ReadTabs(false, true).Governance; s.Status != "ready" || !s.CanVote || s.Data.Level != 500 {
		t.Fatal(s)
	}
	c.governance.read = func(context.Context, int, string) (account.Governance, error) { g.Level--; return g, nil }
	if err := c.Do("governanceRefresh", ""); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	if s := c.ReadTabs(false, true).Governance; s.Status != "stale" || s.CanVote || s.Data.Level != 500 {
		t.Fatal(s)
	}
	c.s.Node.Synced = false
	if err := c.StartWalletFor("tab", voteIntent); err == nil {
		t.Fatal("нет синхронизации")
	}
}

func TestGovernanceRejectsUnsafeReview(t *testing.T) {
	c, _, v := votingFixture(t)
	for _, arg := range []string{voteIntent + ":extra", strings.Replace(voteIntent, "shadownet", "mainnet", 1), strings.Replace(voteIntent, ":4:", ":5:", 1), strings.Replace(voteIntent, walletManager, walletOther, 1), strings.TrimSuffix(voteIntent, "nay")} {
		if err := c.StartWalletFor("tab", arg); err == nil {
			t.Fatal(arg)
		}
	}
	prep := beginVote(t, c, v)
	changed := v
	changed.Choice = "yay"
	for _, d := range []WalletAction{{Cmd: "connected", Manager: walletOther}, {Cmd: "prepare", Manager: walletManager, Kind: "bind"}, {Cmd: "prepareVote", Vote: &changed, Manager: walletManager}, {Cmd: "prepareVote", Manager: walletManager, Vote: &v, MainnetConfirmed: true}, {Cmd: "prepareVote", Manager: walletManager, Vote: &v, Signature: "bad"}} {
		walletBlocked(t, c, d)
	}
	x := walletOK(t, c, prep)
	walletBlocked(t, c, prep)
	if c.StartWallet("other") == nil {
		t.Fatal("сеанс заменён")
	}
	if b, _ := json.Marshal(walletOK(t, c, WalletAction{Cmd: "info"})); strings.Contains(string(b), "03-test") || strings.Contains(string(b), "not-visible") {
		t.Fatal("данные подписи в info")
	}
	if s := c.ReadTabs(false, true).Governance; s.Pending == nil || s.Pending.Status != "review" || s.CanVote {
		t.Fatal(s)
	}
	walletOK(t, c, WalletAction{Cmd: "cancelVote", ID: x.Vote.ID, Manager: walletManager})
	walletBlocked(t, c, prep)
	walletBlocked(t, c, WalletAction{Cmd: "injectVote", ID: x.Vote.ID, Manager: walletManager, Signature: "test-signature"})
	if r, err := c.voteRecordLocked(); err != nil || r != nil {
		t.Fatal(r, err)
	}
}

func TestGovernanceSubmissionAndNewHead(t *testing.T) {
	c, g, v := votingFixture(t)
	send := reviewVote(t, c, v)
	x := walletOK(t, c, send)
	c.wg.Wait()
	if x.Vote.Status != "submitted" || x.Vote.Hash != walletHash || x.Vote.Payload != "" || x.Busy {
		t.Fatal(x)
	}
	walletBlocked(t, c, send)
	if c.StartWalletFor("other", voteIntent) == nil {
		t.Fatal("повторная отправка")
	}
	name := filepath.Join(c.home, c.voteFile())
	b, err := os.ReadFile(name)
	if err != nil || !strings.Contains(string(b), walletHash) || strings.Contains(string(b), "03-test") || strings.Contains(string(b), "test-signature") {
		t.Fatal("небезопасный журнал", err)
	}
	g.Ballot = "nay"
	g.Level++
	c.governance.cache.data = &g
	if s := c.ReadTabs(false, true).Governance; s.Pending == nil || s.Pending.Status != "confirmed" || s.CanVote || s.Pending.CanReset {
		t.Fatal(s)
	}
	g.Period++
	g.Ballot = ""
	if s := c.ReadTabs(false, true).Governance; s.Pending != nil || !s.CanVote {
		t.Fatal(s)
	}
}

func TestGovernanceUnknownSurvivesRestart(t *testing.T) {
	c, g, v := votingFixture(t)
	c.governance.inject = func(_ context.Context, _ int, _ string, _ account.VotePlan, _ string, save func(string) bool) (string, error) {
		if !save(walletHash) || save(walletHash) {
			t.Error("число отправок")
		}
		if r, err := c.voteRecordLocked(); err != nil || r == nil || r.Status != "unknown" {
			t.Error("нет записи до отправки")
		}
		return "", context.DeadlineExceeded
	}
	send := reviewVote(t, c, v)
	x := walletOK(t, c, send)
	c.wg.Wait()
	if x.Vote.Status != "unknown" {
		t.Fatal(x)
	}
	c.clearWalletLocked()
	g.Level += g.MaxTTL + 2
	c.governance.cache.data = &g
	key := "shadownet:" + walletManager + ":4:" + walletHash
	if s := c.ReadTabs(false, true).Governance; s.CanVote || s.Pending == nil || s.Pending.CanReset {
		t.Fatal(s)
	}
	if c.Do("governanceReset", key) == nil {
		t.Fatal("операция ещё жива")
	}
	g.Level++
	if s := c.ReadTabs(false, true).Governance; s.CanVote || !s.Pending.CanReset {
		t.Fatal(s)
	}
	if c.Do("governanceReset", strings.Replace(key, "shadownet", "mainnet", 1)) == nil {
		t.Fatal("другая сеть")
	}
	if err := c.Do("governanceReset", key); err != nil {
		t.Fatal(err)
	}
	if s := c.ReadTabs(false, true).Governance; s.Pending != nil || !s.CanVote {
		t.Fatal(s)
	}
}

func TestGovernanceDoubleClickAndDisconnect(t *testing.T) {
	c, _, v := votingFixture(t)
	in, exit := make(chan struct{}), make(chan struct{})
	c.governance.inject = func(_ context.Context, _ int, _ string, _ account.VotePlan, _ string, save func(string) bool) (string, error) {
		close(in)
		<-exit
		if save(walletHash) {
			t.Error("отправка после отключения")
		}
		return "", account.ErrVoteStale
	}
	send := reviewVote(t, c, v)
	done := make(chan error, 1)
	go func() { _, err := c.WalletCall(t.Context(), "tab", send); done <- err }()
	<-in
	walletBlocked(t, c, send)
	walletBlocked(t, c, WalletAction{Cmd: "cancelVote", ID: send.ID, Manager: walletManager})
	if x := walletOK(t, c, WalletAction{Cmd: "disconnect", Manager: walletManager}); x.Connected || !x.Busy || x.Vote.ID != send.ID {
		t.Error(x)
	}
	close(exit)
	if err := <-done; !errors.Is(err, voteChanged) || c.s.Wallet.Busy {
		t.Fatal(err)
	}
	if r, err := c.voteRecordLocked(); err != nil || r != nil {
		t.Fatal(r, err)
	}
}

func TestGovernanceReadOnly(t *testing.T) {
	for name, change := range map[string]func(*Controller, *account.Governance){
		"watch":     func(c *Controller, _ *account.Governance) { c.s.Config.WatchOnly = true },
		"protocol":  func(c *Controller, g *account.Governance) { g.Protocol = "other"; c.s.Node.Protocol = "other" },
		"no power":  func(_ *Controller, g *account.Governance) { g.Power = "0" },
		"voted":     func(_ *Controller, g *account.Governance) { g.Ballot = "yay" },
		"closing":   func(_ *Controller, g *account.Governance) { g.Remaining = 1 },
		"expired":   func(_ *Controller, g *account.Governance) { g.HeadTime = time.Now().Add(-2 * time.Minute) },
		"forbidden": func(c *Controller, _ *account.Governance) { c.s.Report.Forbidden = true },
		"bad storage": func(c *Controller, _ *account.Governance) {
			if err := os.WriteFile(filepath.Join(c.home, c.voteFile()), []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, g, _ := votingFixture(t)
			change(c, &g)
			c.governance.cache.data = &g
			if c.ReadTabs(false, true).Governance.CanVote || c.StartWalletFor("tab", voteIntent) == nil {
				t.Fatal("должен быть только просмотр")
			}
		})
	}
}

func TestGovernanceInvalidatedReview(t *testing.T) {
	for _, name := range []string{"expired", "old period", "stale snapshot", "read only"} {
		t.Run(name, func(t *testing.T) {
			c, g, v := votingFixture(t)
			send := reviewVote(t, c, v)
			switch name {
			case "expired":
				c.wallet.signingUntil = time.Now().Add(-time.Second)
			case "old period":
				g.Period++
				c.governance.cache.data = &g
			case "stale snapshot":
				c.governance.cache.failed = true
			case "read only":
				c.s.Config.WatchOnly = true
			}
			walletBlocked(t, c, send)
			if r, err := c.voteRecordLocked(); err != nil || r != nil {
				t.Fatal("неожиданная отправка", r, err)
			}
		})
	}
}

func TestGovernanceNextProposalRequiresConfirmation(t *testing.T) {
	c, g, _ := votingFixture(t)
	const second = "PtViennaBpBo7SqMhW2PbXBeBDnKS4QyyaBb3pQNkAx86WL8Ezc"
	g.Phase = "proposal"
	g.Proposal = ""
	g.ProposalsLeft = 20
	g.Proposals = []account.ProtocolProposal{{Hash: sampleProposal, Power: "10000"}, {Hash: second, Power: "15000"}}
	c.governance.cache.data = &g
	first := account.VoteChoice{Period: 4, Phase: "proposal", Proposal: sampleProposal, Choice: "support"}
	r := voteRecord{VoteChoice: first, Network: "shadownet", Manager: walletManager, Hash: walletHash, Status: "submitted", Level: g.Level, MaxTTL: g.MaxTTL}
	if err := c.saveVoteLocked(r); err != nil {
		t.Fatal(err)
	}
	intent := func(h string) string {
		return "governance:shadownet:" + walletManager + ":4:proposal:" + h + ":support"
	}
	if c.StartWalletFor("tab", intent(second)) == nil {
		t.Fatal("нет подтверждения первой операции")
	}
	g.Supported = []string{sampleProposal}
	g.ProposalsLeft--
	g.Level++
	if c.StartWalletFor("tab", intent(sampleProposal)) == nil {
		t.Fatal("повторная поддержка предложения")
	}
	if err := c.StartWalletFor("tab", intent(second)); err != nil {
		t.Fatal(err)
	}
	x := walletOK(t, c, WalletAction{Cmd: "info"})
	if x.Vote.Proposal != second || x.Vote.Choice != "support" || x.Vote.Status != "draft" || x.Vote.Payload != "" {
		t.Fatal(x)
	}
}

func TestGovernanceOldProfileCannotPopulateCache(t *testing.T) {
	c, g, _ := votingFixture(t)
	c.governance.cache = nil
	entered, release := make(chan struct{}), make(chan struct{})
	c.governance.read = func(ctx context.Context, _ int, _ string) (account.Governance, error) {
		close(entered)
		<-release
		if ctx.Err() == nil {
			t.Error("опрос не был отменён")
		}
		return g, nil
	}
	c.ReadTabs(false, true)
	<-entered
	c.mu.Lock()
	c.clearGovernanceLocked()
	c.s.Config.Address = walletOther
	c.mu.Unlock()
	close(release)
	c.wg.Wait()
	if c.governance.cache != nil {
		t.Fatal("использованы данные другого профиля")
	}
}
