package control

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
	"baker/internal/payouts"
	"baker/internal/platform"
)

// В Chrome отдаём отдельный набор публичных полей. У вкладки нет прав на API рабочего стола.
type WalletStatus struct {
	Connected, Busy           bool
	Address, Message, Pending string
	Cycle, PendingCycle       int64
}
type WalletView struct {
	Vote                  *WalletVote   `json:",omitempty"`
	Payout                *WalletPayout `json:",omitempty"`
	PayoutReadOnly        bool          `json:",omitempty"`
	PolicyReadOnly        bool          `json:",omitempty"`
	Policy                *PolicyDraft  `json:",omitempty"`
	Language, Intent, RPC string
	WalletStatus
	Chain, KeyAddress, PublicKey string
	Info                         account.WalletInfo
	Attempt                      *WalletAttempt
	Bind                         *account.BindPlan `json:",omitempty"`
	CanReset                     bool
}
type WalletAction struct {
	Vote                                            *account.VoteChoice `json:",omitempty"`
	Policy                                          *PolicyDraft        `json:",omitempty"`
	MainnetConfirmed                                bool
	Cmd, Manager, Kind, Amount, ID, Hash, Signature string
	// Защита от изменения показанного пользователю состояния до нажатия кнопки.
	Active, Balance, Staked, KeyAddress string
	Cycle                               int64
}
type walletSession struct {
	vote                      voteSession
	payout                    *payouts.Batch
	policy                    PolicyDraft
	recovery                  bool
	intent                    string
	id, manager, key, request string
	expires, signingUntil     time.Time
	plan                      account.BindPlan
	expected                  account.WalletInfo
}
type WalletAttempt struct {
	Policy                                             *PolicyDraft `json:",omitempty"`
	ID, Kind, Amount, Before, KeyAddress, Hash, Status string
	Level, Created                                     int64
}

var walletExpired = errors.New("Сеанс завершён. Откройте Temple из раздела «Бейкер» ещё раз")
var notReady = errors.New("Дождитесь синхронизации Shadownet и проверки зарегистрированного делегата с отдельным локальным ключом")
var attemptError = errors.New("Не удалось проверить журнал операций Temple. Проверьте историю адреса в Shadownet перед повторной попыткой")
var wrongRPC = errors.New("RPC кошелька не подтвердил сеть Shadownet. Операции заблокированы")

const WalletTTL = 30 * time.Minute

func (c *Controller) clearWalletLocked() {
	c.wallet = walletSession{}
	c.s.Wallet = WalletStatus{}
}
func (c *Controller) walletReadyLocked() bool { return c.walletReadyForLocked(c.wallet.intent) }
func (c *Controller) walletReadyForLocked(intent string) bool {
	st := &c.s
	rep := st.Report
	age := time.Since(st.Node.HeadTime)
	if c.launch != nil || c.switching || st.Config.WatchOnly || c.ctx.Err() != nil || st.Task != "node" || st.Phase != "ready" || !st.Node.Synced ||
		st.Node.ChainID != octez.ChainID || age >= time.Minute || age <= -30*time.Second {
		return false
	}
	if intent == "connect" {
		return st.Config.Address == "" || account.Valid(st.Config.Address)
	}
	if chain.Current().Name == "mainnet" && st.Node.Protocol != account.BindProtocol {
		return false
	}
	if rep == nil || rep.Address != st.Config.Address || !account.Valid(rep.Address) || rep.Delegate != "active" || rep.Forbidden {
		return false
	}
	if intent == "governance" {
		return c.policyReadyLocked() && strings.HasPrefix(st.Config.Address, "tz1") && !c.updatingLocked()
	}
	if intent == "policy" || intent == "payout" {
		return c.policyReadyLocked()
	}
	if intent == "stake" && st.LocalKey.Address == "" && st.LocalKey.PublicKey == "" && st.LocalKey.State == "none" {
		return true
	}
	return st.LocalKey.State == "ready" && st.LocalKey.Address != rep.Address && account.Valid(st.LocalKey.Address)
}
func (c *Controller) StartWallet(id string) error { return c.StartWalletFor(id, "") }
func (c *Controller) StartWalletFor(id, intent string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireSigningLocked()
	c.expireLedgerLocked()
	if c.ledgerActiveLocked() || (c.s.Wallet.Busy && c.wallet.intent == "governance") {
		return busy
	}
	if strings.HasPrefix(intent, "governance:") {
		return c.startVoteLocked(id, intent)
	}
	if strings.HasPrefix(intent, "payout:") {
		return c.startPayoutLocked(id, strings.TrimPrefix(intent, "payout:"))
	}
	var draft PolicyDraft
	var recovery bool
	if intent == "policy" || strings.HasPrefix(intent, "policy:") {
		var err error
		draft, recovery, err = c.policySessionLocked(intent)
		if err != nil {
			return err
		}
		intent = "policy"
	}
	switch intent {
	case "", "stake", "bind", "connect", "policy":
	default:
		return notReady
	}
	if id == "" || !c.walletReadyForLocked(intent) || intent == "connect" && c.s.Config.Address != "" {
		return notReady
	}
	if c.s.Wallet.Busy && time.Now().Before(c.wallet.signingUntil) {
		return errors.New("Завершите открытый запрос Temple")
	}
	if intent != "connect" && intent != "policy" {
		if a, err := c.attemptLocked(); err == nil && a != nil && a.Kind == "policy" {
			return attemptError
		}
	}
	c.wallet = walletSession{id: id, intent: intent, policy: draft, recovery: recovery, manager: c.s.Config.Address, key: c.s.LocalKey.Address, expires: time.Now().Add(WalletTTL)}
	c.s.Wallet = WalletStatus{Address: c.wallet.manager, Message: "В Chrome выберите «Подключить Temple» и проверьте адрес."}
	if rep := c.s.Report; rep != nil {
		c.s.Wallet.Pending = rep.Pending
		c.s.Wallet.PendingCycle = rep.PendingCycle
		c.s.Wallet.Cycle = rep.Cycle
	}
	return nil
}

// Сеанс подбора адреса не имеет команд для операций или подписи.
func (c *Controller) connectAddress(ctx context.Context, id string, d WalletAction) (WalletView, error) {
	var empty WalletView
	if d != (WalletAction{Cmd: d.Cmd, Manager: d.Manager}) {
		return empty, notReady
	}
	switch d.Cmd {
	case "info", "disconnect":
	case "connected":
		if !account.Valid(d.Manager) {
			return empty, notReady
		}
		if err := c.verifyWalletRPC(ctx); err != nil {
			return empty, err
		}
	default:
		return empty, notReady
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil || !c.walletValidLocked(id) || c.wallet.intent != "connect" {
		return empty, walletExpired
	}
	if d.Cmd == "connected" {
		if c.wallet.manager != "" && c.wallet.manager != d.Manager {
			return empty, walletExpired
		}
		cfg := c.s.Config
		cfg.Address = d.Manager
		if err := c.save(cfg); err != nil {
			return empty, err
		}
		c.wallet.manager = d.Manager
		c.s.Wallet = WalletStatus{Connected: true, Address: d.Manager}
	}
	if d.Cmd == "disconnect" {
		c.s.Wallet.Connected = false
	}
	return WalletView{WalletStatus: c.s.Wallet, Chain: octez.ChainID}, nil
}

func (c *Controller) CloseWallet(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.wallet.id == id {
		c.clearWalletLocked()
	}
}
func (c *Controller) walletValidLocked(id string) bool {
	w := c.wallet
	return id != "" && w.id == id && time.Now().Before(w.expires) &&
		w.manager == c.s.Config.Address && w.key == c.s.LocalKey.Address && c.walletReadyLocked()
}

// Внешнему RPC передаём только запрос идентификатора сети. Данные делегата читаем локально.
func verifyTempleRPC(ctx context.Context) error {
	return verifyTempleNetwork(ctx, nil)
}
func verifyTempleNetwork(ctx context.Context, transport http.RoundTripper) error {
	req, err := http.NewRequestWithContext(ctx, "GET", chain.Current().RPC+"/chains/main/chain_id", nil)
	if err != nil {
		return wrongRPC
	}
	cl := &http.Client{Transport: transport, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cl.Do(req)
	if err != nil {
		return wrongRPC
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 129))
	var chain string
	if err != nil || len(body) > 128 || res.StatusCode != 200 || json.Unmarshal(body, &chain) != nil || chain != octez.ChainID {
		return wrongRPC
	}
	return nil
}

func (c *Controller) attemptName() string {
	return "temple-" + chain.Current().Name + "-" + c.s.Config.Address + ".json"
}
func (c *Controller) attemptLocked() (*WalletAttempt, error) {
	path := filepath.Join(c.home, c.attemptName())
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 2048 {
		return nil, attemptError
	}
	var a WalletAttempt
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &a) != nil {
		return nil, attemptError
	}
	if a.Status == "cleared" {
		return nil, nil
	}
	switch a.Kind {
	case "policy":
		if a.KeyAddress != "" || a.Amount != "" || a.Policy == nil || !a.Policy.valid() {
			return nil, attemptError
		}
	case "bind", "stake":
		if a.Policy != nil || (!account.Valid(a.KeyAddress) && !(a.Kind == "stake" && a.KeyAddress == "")) {
			return nil, attemptError
		}
	default:
		return nil, attemptError
	}
	if len(a.ID) != 26 || a.Created <= 0 || a.Level < 1 ||
		(a.Status != "review" && a.Status != "unknown" && a.Status != "submitted") || (a.Hash != "" && !account.ValidOperationHash(a.Hash)) {
		return nil, attemptError
	}
	amount, ok := parseMutez(a.Amount)
	_, beforeOK := parseMutez(a.Before)
	if !beforeOK || (a.Kind == "stake" && (!ok || amount == 0 || amount > 9007199254740991)) ||
		(a.Kind == "bind" && a.Amount != "") || (a.Hash == "" && a.Status == "submitted") ||
		(a.Hash != "" && a.Status != "submitted" && !(a.Kind == "bind" && a.Status == "unknown")) {
		return nil, attemptError
	}
	return &a, nil
}
func (c *Controller) recordLocked(a WalletAttempt) error {
	if platform.Store(c.home, c.attemptName(), a) != nil {
		return attemptError
	}
	return nil
}

func parseMutez(v string) (int64, bool) {
	n, err := strconv.ParseInt(v, 10, 64)
	return n, err == nil && n >= 0 && strconv.FormatInt(n, 10) == v
}
func reflects(w account.WalletInfo, a *WalletAttempt) bool {
	if a == nil || w.Level <= a.Level {
		return false
	}
	if a.Kind == "policy" {
		return a.Policy != nil && a.Policy.reflected(w.Policy)
	}
	if a.Kind == "bind" {
		return w.Active == a.KeyAddress || w.Pending == a.KeyAddress
	}
	now, ok1 := parseMutez(w.Staked)
	before, ok2 := parseMutez(a.Before)
	amount, ok3 := parseMutez(a.Amount)
	return ok1 && ok2 && ok3 && amount > 0 && now >= before && now-before >= amount
}
func validatePrepare(w account.WalletInfo, d WalletAction, key string) error {
	if chain.Current().Name == "mainnet" && !d.MainnetConfirmed {
		return errors.New("Подтвердите операцию с реальными XTZ в Mainnet")
	}
	if d.Active != w.Active || d.Cycle != w.Cycle || d.Staked != w.Staked || d.Balance != w.Balance || d.KeyAddress != key {
		return errors.New("Данные делегата изменились. Нажмите «Обновить» и заново проверьте параметры")
	}
	balance, ok := parseMutez(w.Balance)
	if !ok || balance <= 0 {
		return errors.New("Не хватает свободных тестовых XTZ на комиссию")
	}
	if d.Policy != nil && d.Kind != "policy" {
		return policyChanged
	}
	switch d.Kind {
	case "policy":
		if key != "" || d.Amount != "" || d.Policy == nil || !d.Policy.matches(w.Policy) {
			return policyChanged
		}
	case "bind":
		if !strings.HasPrefix(d.Manager, "tz1") {
			return errors.New("Назначение ключа доступно для делегатов tz1")
		}
		fee, _ := parseMutez(account.BindFee)
		if balance <= fee {
			return errors.New("Для комиссии нужно больше 0,002 свободных тестовых XTZ")
		}
		if d.Amount != "" || w.Pending != "" || w.Active == key {
			return errors.New("Ключ уже активен или смена ключа ожидает активации. Повторный запрос заблокирован")
		}
	case "stake":
		n, ok := parseMutez(d.Amount)
		if !ok || n <= 0 || n >= balance || n > 9007199254740991 {
			return errors.New("Введите положительную сумму и оставьте свободные XTZ на комиссию")
		}
	default:
		return errors.New("Неизвестный тип операции")
	}
	return nil
}

// Сначала сохраняем намерение, потом передаём управление расширению. При сбое
// или закрытии вкладки ничего не отправляется повторно без сверки с сетью.
func (c *Controller) WalletCall(ctx context.Context, id string, d WalletAction) (WalletView, error) {
	c.mu.Lock()
	intent, lang, draft := c.wallet.intent, c.s.Language, c.wallet.policy
	if intent == "governance" {
		c.mu.Unlock()
		return c.voteCall(ctx, id, d)
	}
	if d.Vote != nil || d.Kind == "governance" {
		c.mu.Unlock()
		return WalletView{}, voteChanged
	}
	if intent == "payout" {
		c.mu.Unlock()
		return c.payoutCall(ctx, id, d)
	}
	live := c.walletValidLocked(id)
	c.mu.Unlock()
	if !live {
		return WalletView{}, walletExpired
	}
	var view WalletView
	var err error
	if d.Kind == "payout" {
		return WalletView{}, payoutChanged
	}
	if intent == "connect" {
		view, err = c.connectAddress(ctx, id, d)
	} else {
		if d.Cmd == "prepare" && intent == "policy" {
			if d.Kind != "policy" || d.Policy == nil || *d.Policy != draft {
				return WalletView{}, policyChanged
			}
		} else if d.Policy != nil || d.Kind == "policy" || intent == "policy" && (d.Cmd == "injectBind" || d.Kind != "" || d.KeyAddress != "" || d.Amount != "") {
			return WalletView{}, policyChanged
		}
		if (d.Cmd == "prepare" && intent != "" && intent != d.Kind) || (d.Cmd == "injectBind" && intent == "stake") {
			return WalletView{}, notReady
		}
		view, err = c.walletOperation(ctx, id, d)
	}
	if err != nil {
		return WalletView{}, err
	}
	if intent == "policy" {
		view.Policy = &draft
		view.KeyAddress, view.PublicKey = "", ""
	}
	view.Intent = intent
	view.Language = lang
	view.RPC = chain.Current().RPC
	view.Message = networkText(view.Message)
	return view, nil
}
func (c *Controller) walletOperation(ctx context.Context, id string, d WalletAction) (WalletView, error) {
	var empty WalletView
	c.mu.Lock()
	if !c.walletValidLocked(id) {
		c.mu.Unlock()
		return empty, walletExpired
	}
	addr := c.wallet.manager
	c.mu.Unlock()
	if d.Cmd != "info" && d.Manager != addr {
		return empty, errors.New("В Temple выберите адрес делегата из Tezos Baker")
	}
	if d.Cmd == "injectBind" {
		return c.submitBind(ctx, id, d)
	}
	if d.Signature != "" {
		return empty, errors.New("Лишние параметры запроса")
	}
	switch d.Cmd {
	case "info", "connected", "disconnect", "prepare", "submitted", "rejected", "unknown", "reset":
	default:
		return empty, errors.New("Неизвестная команда кошелька")
	}
	if d.Cmd == "connected" || d.Cmd == "prepare" {
		if err := c.verifyWalletRPC(ctx); err != nil {
			return empty, err
		}
	}
	// Ответ уже запрошенной операции записываем даже при временной недоступности RPC.
	result := d.Cmd == "submitted" || d.Cmd == "rejected" || d.Cmd == "unknown"
	var w account.WalletInfo
	if !result && d.Cmd != "disconnect" {
		var err error
		w, err = c.inspectWallet(ctx, rpcPort, addr)
		if err != nil {
			return empty, errors.New("Не удалось проверить делегата через локальный узел Shadownet. Дождитесь синхронизации и повторите проверку")
		}
	}
	var plan *account.BindPlan
	if d.Cmd == "prepare" && d.Kind == "bind" {
		c.mu.Lock()
		key := c.s.LocalKey
		prior, readErr := c.attemptLocked()
		ready := c.walletValidLocked(id) && c.s.Wallet.Connected && !c.s.Wallet.Busy && c.stopSigning == nil && prior == nil && c.selectedKeyLocked() == key
		c.mu.Unlock()
		if readErr != nil {
			return empty, readErr
		}
		if !ready {
			return empty, errors.New("Подключите Temple, завершите открытые запросы и остановите бейкер перед сменой ключа")
		}
		if err := validatePrepare(w, d, key.Address); err != nil {
			return empty, err
		}
		prepared, err := c.prepareBind(ctx, rpcPort, addr, key, w)
		if err != nil {
			return empty, err
		}
		plan = &prepared
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.walletValidLocked(id) || ctx.Err() != nil {
		return empty, walletExpired
	}
	c.expireSigningLocked()
	st := &c.s.Wallet
	a, err := c.attemptLocked()
	if err != nil {
		return empty, err
	}
	if a != nil && (a.Kind == "policy") != (c.wallet.intent == "policy") {
		return empty, attemptError
	}
	if !result && d.Cmd != "disconnect" {
		st.Pending, st.PendingCycle, st.Cycle = w.Pending, w.PendingCycle, w.Cycle
		if reflects(w, a) && !st.Busy {
			if err = c.recordLocked(WalletAttempt{Status: "cleared"}); err != nil {
				return empty, err
			}
			if a.Kind == "policy" {
				c.wallet.recovery = true
			}
			st.Message = "Локальный узел подтвердил изменение состояния делегата."
			c.event(st.Message)
			a = nil
		}
	}
	canReset := a != nil && !st.Busy && time.Now().Unix()-a.Created >= 120 && w.Level > a.Level
	switch d.Cmd {
	case "connected":
		st.Connected = true
		st.Message = "Temple подключён к делегату Shadownet."
	case "disconnect":
		st.Connected = false
		st.Message = "Сеанс Temple отключён."
	case "prepare":
		if !st.Connected || a != nil || st.Busy {
			return empty, errors.New("Подключите Temple и проверьте предыдущий запрос в кошельке")
		}
		if c.stopSigning != nil && d.Kind == "bind" {
			return empty, errors.New("Перед сменой ключа остановите бейкер")
		}
		key := c.wallet.key
		var policy *PolicyDraft
		if d.Kind == "policy" {
			if c.wallet.intent != "policy" || c.wallet.recovery || w.Level < 1 || d.Policy == nil || *d.Policy != c.wallet.policy || !c.wallet.policy.matches(c.s.Report.Policy) {
				return empty, policyChanged
			}
			copyDraft := c.wallet.policy
			policy = &copyDraft
			key = ""
		} else if c.selectedKeyLocked() != c.s.LocalKey {
			return empty, errors.New("Профиль локального ключа изменился. Откройте Tezos Baker заново")
		}
		if err := validatePrepare(w, d, key); err != nil {
			return empty, err
		}
		a = &WalletAttempt{ID: rand.Text(), Kind: d.Kind, Amount: d.Amount, Before: w.Staked, Level: w.Level, KeyAddress: key, Policy: policy, Created: time.Now().Unix(), Status: "review"}
		if err = c.recordLocked(*a); err != nil {
			return empty, err
		}
		st.Busy = true
		if plan != nil {
			c.wallet.plan = *plan
			c.wallet.expected = w
		}
		c.wallet.request = a.ID
		c.wallet.signingUntil = time.Now().Add(3 * time.Minute)
		st.Message = "Проверьте сеть, адрес, параметры и комиссию в Temple."
		c.event("Ожидаем подтверждение операции в Temple.")
	case "submitted", "rejected", "unknown":
		if a == nil || d.ID != a.ID || c.wallet.request != a.ID || a.Status != "review" {
			return empty, errors.New("Запрос уже закрыт. Проверьте результат в сети")
		}
		switch d.Cmd {
		case "rejected":
			a.Status = "cleared"
			st.Message = "Запрос отклонён в Temple."
		case "submitted":
			if (a.Kind != "stake" && a.Kind != "policy") || !account.ValidOperationHash(d.Hash) {
				return empty, errors.New("Кошелёк вернул неизвестный формат хеша. Сверьте операцию в Temple")
			}
			a.Status = "submitted"
			a.Hash = d.Hash
			st.Message = "Temple вернул хеш. Ждём обновления делегата в Shadownet."
		case "unknown":
			a.Status = "unknown"
			st.Message = "Результат не подтверждён. Проверьте историю Temple до повторной попытки."
		}
		if err = c.recordLocked(*a); err != nil {
			return empty, err
		}
		if a.Kind == "policy" && d.Cmd != "rejected" {
			c.wallet.recovery = true
		}
		c.wallet.request = ""
		c.wallet.plan = account.BindPlan{}
		c.wallet.expected = account.WalletInfo{}
		st.Busy = false
		c.event(st.Message)
		if a.Status == "cleared" {
			a = nil
		}
	case "reset":
		if !canReset || d.ID != a.ID {
			return empty, errors.New("Сначала обновите данные узла и проверьте историю Temple")
		}
		if err = c.recordLocked(WalletAttempt{Status: "cleared"}); err != nil {
			return empty, err
		}
		if a.Kind == "policy" {
			c.wallet.recovery = true
		}
		st.Message = "Проверка завершена вручную. Новый запрос не отправлялся."
		c.event(st.Message)
		a = nil
	}
	return WalletView{PolicyReadOnly: c.wallet.recovery, WalletStatus: *st, Chain: octez.ChainID, KeyAddress: c.wallet.key, PublicKey: c.s.LocalKey.PublicKey, Info: w, Attempt: a, Bind: plan, CanReset: canReset && a != nil}, nil
}
