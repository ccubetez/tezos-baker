package control

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
)

// Пользователь только выбирает публичный адрес. Даже уже подключённая
// вкладка не должна получать план, проверять стейк или менять ключ.
func TestWallet18ConnectOnly(t *testing.T) {
	c, _ := walletFixture(t, false)
	c.SetLanguage("ja")
	if c.StartWalletFor("tab", "connect") == nil {
		t.Fatal("перезапись выбранного адреса")
	}
	if err := c.Do("address", ""); err != nil {
		t.Fatal(err)
	}
	c.inspectWallet = func(context.Context, int, string) (account.WalletInfo, error) {
		t.Fatal("сеанс подключения запросил данные делегата")
		return account.WalletInfo{}, notReady
	}
	if err := c.StartWalletFor("tab", "connect"); err != nil {
		t.Fatal(err)
	}
	v := walletOK(t, c, WalletAction{Cmd: "info"})
	if v.Intent != "connect" || v.Language != "ja" || v.RPC != chain.Current().RPC || v.Chain != octez.ChainID ||
		v.Connected || v.Address != "" || v.PublicKey != "" || v.KeyAddress != "" || v.Bind != nil || v.Attempt != nil || v.Info != (account.WalletInfo{}) {
		t.Fatalf("лишние данные в сеансе выбора адреса: %+v", v)
	}
	connect := WalletAction{Cmd: "connected", Manager: walletManager}
	walletBlocked(t, c, WalletAction{Cmd: "connected", Manager: "not-an-address"})
	walletBlocked(t, c, WalletAction{Cmd: "connected", Manager: walletManager, MainnetConfirmed: true})
	walletBlocked(t, c, WalletAction{Cmd: "connected", Manager: walletManager, Signature: "unused"})
	c.verifyWalletRPC = func(context.Context) error { return wrongRPC }
	walletBlocked(t, c, connect)
	if c.Read().Config.Address != "" {
		t.Fatal("сохранён адрес из другой сети")
	}
	c.verifyWalletRPC = func(context.Context) error { return nil }
	v = walletOK(t, c, connect)
	if !v.Connected || v.Address != walletManager || v.Intent != "connect" || v.KeyAddress != "" || v.PublicKey != "" {
		t.Fatal(v)
	}
	for _, cmd := range []string{"prepare", "injectBind", "submitted", "rejected", "unknown", "reset"} {
		walletBlocked(t, c, WalletAction{Cmd: cmd, Manager: walletManager})
	}
	walletBlocked(t, c, WalletAction{Cmd: "connected", Manager: walletOther})
	if walletOK(t, c, WalletAction{Cmd: "disconnect", Manager: walletManager}).Connected {
		t.Fatal("кошелёк не отключён")
	}
	c.CloseWallet("tab")
	walletBlocked(t, c, connect)
	cfg, err := loadConfig(c.home, chain.Current().Name)
	if err != nil || cfg.Address != walletManager || c.Read().Config.Address != walletManager {
		t.Fatal("не сохранился адрес", err)
	}
	if a, err := c.attemptLocked(); err != nil || a != nil {
		t.Fatal("сеанс выбора адреса создал запрос", a, err)
	}
}

func TestWallet18ConnectRace(t *testing.T) {
	c, _ := walletFixture(t, false)
	if err := c.Do("address", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.StartWalletFor("tab", "connect"); err != nil {
		t.Fatal(err)
	}
	c.verifyWalletRPC = func(context.Context) error { return c.StartWalletFor("new", "connect") }
	walletBlocked(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
	if c.s.Config.Address != "" || c.wallet.id != "new" {
		t.Fatal("вкладка устарела во время проверки сети")
	}
	c.verifyWalletRPC = func(context.Context) error {
		t.Fatal("устаревшая вкладка отправила запрос RPC")
		return wrongRPC
	}
	d := WalletAction{Cmd: "connected", Manager: walletManager}
	walletBlocked(t, c, d)
	c.s.Config.WatchOnly = true
	if _, err := c.WalletCall(t.Context(), "new", d); !errors.Is(err, walletExpired) {
		t.Fatal("наблюдение", err)
	}
	c.s.Config.WatchOnly = false
	c.wallet.expires = time.Now().Add(-time.Minute)
	if _, err := c.WalletCall(t.Context(), "new", d); !errors.Is(err, walletExpired) {
		t.Fatal("истекла сессия", err)
	}
}

func TestWallet18GuardTransitions(t *testing.T) {
	c, _ := walletFixture(t, false)
	if c.StartWalletFor("tab", "transfer") == nil {
		t.Fatal("неизвестный сценарий")
	}
	for _, intent := range []string{"stake", "bind"} {
		original := c.s
		for _, change := range []func(){
			func() { c.s.Config.WatchOnly = true },
			func() { c.s.Report.Forbidden = true },
			func() { c.s.Node.HeadTime = time.Now().Add(-time.Minute) },
			func() { c.s.Phase = "syncing" },
			func() { c.switching = true },
		} {
			if err := c.StartWalletFor("tab", intent); err != nil {
				t.Fatal(err)
			}
			change()
			walletBlocked(t, c, WalletAction{Cmd: "info"})
			if c.StartWalletFor("new", intent) == nil {
				t.Fatal("запущен сеанс при смене состояния", intent)
			}
			c.switching = false
			c.s = original
			c.s.Report.Forbidden = false
		}
	}
	c.CloseWallet("tab")
	if err := c.Do("address", ""); err != nil {
		t.Fatal(err)
	}
	c.s.Config.WatchOnly = true
	if c.StartWalletFor("tab", "connect") == nil {
		t.Fatal("выбор адреса кошелька в режиме наблюдения")
	}
}

// Имитируем только формат файлов для проверки повторного чтения профиля.
// Внутри конверта 56 нулей. Это не ключ, подписать им ничего нельзя.
func wallet18Profile(t *testing.T, c *Controller) {
	t.Helper()
	data := append([]byte{7, 90, 60, 179, 41}, make([]byte, 56)...)
	h := sha256.Sum256(data)
	h = sha256.Sum256(h[:])
	n := new(big.Int).SetBytes(append(data, h[:4]...))
	mod := new(big.Int)
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	var envelope string
	for n.Sign() > 0 {
		n.QuoRem(n, big.NewInt(58), mod)
		envelope = string(alphabet[mod.Int64()]) + envelope
	}
	if err := os.Mkdir(c.keyDir(), 0700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"public_key_hashs": c.s.LocalKey.Address,
		"public_keys":      "unencrypted:" + c.s.LocalKey.PublicKey,
		"secret_keys":      "encrypted:" + envelope,
	} {
		raw := `[{"name":"consensus","value":` + strconv.Quote(value) + `}]`
		if err := os.WriteFile(filepath.Join(c.keyDir(), name), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if account.ReadLocalKey(c.keyDir()) != c.s.LocalKey {
		t.Fatal("синтетический профиль не прочитан")
	}
}

// Один и тот же сценарий выполняется в двух сетях. Никаких реальных
// подписей, инъекций, обращений к расширению и публичным узлам.
func wallet18Intents(t *testing.T, mainnet bool) {
	t.Helper()
	for _, intent := range []string{"stake", "bind"} {
		t.Run(intent, func(t *testing.T) {
			c, w := walletFixture(t, false)
			c.SetLanguage("fr")
			if intent == "stake" {
				c.s.LocalKey = account.ReadLocalKey(c.keyDir())
				if c.StartWalletFor("tab", "bind") == nil {
					t.Fatal("назначение отсутствующего ключа")
				}
			} else {
				wallet18Profile(t, c)
			}
			if mainnet && c.StartWalletFor("tab", intent) == nil {
				t.Fatal("сеанс Mainnet с неизвестным протоколом")
			}
			c.s.Node.Protocol = account.BindProtocol
			c.s.Report.Cycle = w.Cycle
			if err := c.StartWalletFor("tab", intent); err != nil {
				t.Fatal(err)
			}
			if c.s.Wallet.Cycle != w.Cycle {
				t.Fatal("цикл потерян при открытии вкладки")
			}
			v := walletOK(t, c, WalletAction{Cmd: "connected", Manager: walletManager})
			if v.Intent != intent || !v.Connected || v.RPC != chain.Current().RPC || v.Chain != octez.ChainID || v.Language != "fr" || v.Info != *w || v.Bind != nil {
				t.Fatal(v)
			}
			if mainnet && (strings.Contains(v.Message, "Shadownet") || !strings.Contains(v.Message, "Mainnet")) {
				t.Fatal(v.Message)
			}
			prepare := bindRequest(v)
			if intent == "stake" {
				prepare.Kind, prepare.Amount = "stake", "6000000000"
				if v.KeyAddress != "" || v.PublicKey != "" {
					t.Fatal("стейкинг требует ключ")
				}
			}
			other := prepare
			other.MainnetConfirmed = mainnet
			if intent == "stake" {
				other.Kind, other.Amount = "bind", ""
			} else {
				other.Kind, other.Amount = "stake", "1"
			}
			walletBlocked(t, c, other)
			if mainnet {
				walletBlocked(t, c, prepare)
				prepare.MainnetConfirmed = true
				c.s.Node.Protocol = "other"
				walletBlocked(t, c, prepare)
				c.s.Node.Protocol = account.BindProtocol
			}
			if a, err := c.attemptLocked(); err != nil || a != nil || c.s.Wallet.Busy {
				t.Fatal("отклонённый запрос оставил запись", a, err)
			}
			if intent == "bind" {
				w.Pending, w.PendingCycle = walletManager, w.Cycle+1
				walletBlocked(t, c, prepare)
				w.Pending, w.PendingCycle = "", 0
			}
			v = walletOK(t, c, prepare)
			if !v.Busy || v.Attempt == nil || v.Attempt.Kind != intent || v.Attempt.Status != "review" || (intent == "bind") != (v.Bind != nil) {
				t.Fatal(v)
			}
			if c.attemptName() != "temple-"+chain.Current().Name+"-"+walletManager+".json" {
				t.Fatal("общий журнал двух сетей")
			}
			walletBlocked(t, c, prepare)
			if c.StartWalletFor("new", intent) == nil {
				t.Fatal("вторая вкладка заменила запрос")
			}
			id := v.Attempt.ID
			if intent == "bind" {
				walletBlocked(t, c, WalletAction{Cmd: "submitted", Manager: walletManager, ID: id, Hash: walletHash})
				v = walletOK(t, c, WalletAction{Cmd: "rejected", Manager: walletManager, ID: id})
				if v.Busy || v.Attempt != nil {
					t.Fatal("отклонённая операция осталась активной")
				}
				return
			}
			if got, err := c.WalletCall(t.Context(), "tab", WalletAction{Cmd: "injectBind", Manager: walletManager, ID: id, Signature: "unused"}); !errors.Is(err, notReady) || got != (WalletView{}) {
				t.Fatal("сеанс стейкинга пропустил запрос смены ключа", err)
			}
			v = walletOK(t, c, WalletAction{Cmd: "submitted", Manager: walletManager, ID: id, Hash: walletHash})
			if v.Busy || v.Attempt == nil || v.Attempt.KeyAddress != "" || v.Attempt.Hash != walletHash {
				t.Fatal("не сохранён стейкинг до создания ключа")
			}
			c.CloseWallet("tab")
			if c.Read().PendingAction != "stake" {
				t.Fatal("закрытие вкладки потеряло отправленный запрос")
			}
			// Подтверждение после закрытия Chrome требует нового блока
			// и точного увеличения стейка в микротезах.
			r := account.Report{Address: walletManager, Level: w.Level, Staked: "6000.0001"}
			c.onDelegateLocked(r)
			if c.Read().PendingAction != "stake" {
				t.Fatal("тот же блок подтвердил операцию")
			}
			r.Level++
			r.Staked = "6000.000099"
			c.onDelegateLocked(r)
			if c.Read().PendingAction != "stake" {
				t.Fatal("одного микротеза не хватало")
			}
			r.Staked = "6000.0001"
			c.onDelegateLocked(r)
			if c.Read().PendingAction != "" {
				t.Fatal("не распознано увеличение стейка")
			}
		})
	}
}

func TestWallet18ShadownetIntents(t *testing.T) { wallet18Intents(t, false) }

func TestWallet18MainnetConsent(t *testing.T) {
	if os.Getenv("BAKER_CONTROL_MAINNET_WALLET_TEST") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestWallet18MainnetConsent$")
		cmd.Env = append(os.Environ(), "BAKER_CONTROL_MAINNET_WALLET_TEST=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Mainnet: %v %s", err, out)
		}
		return
	}
	shadow := chain.Current()
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{shadow.ID, octez.ChainID} {
		err := verifyTempleNetwork(t.Context(), walletRoundTrip(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != chain.Current().RPC+"/chains/main/chain_id" || req.URL.String() == shadow.RPC+"/chains/main/chain_id" ||
				req.Method != "GET" || req.Body != nil || req.Header.Get("Authorization") != "" {
				t.Fatal("запрос сети Temple")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strconv.Quote(id)))}, nil
		}))
		if id == shadow.ID && !errors.Is(err, wrongRPC) || id == octez.ChainID && err != nil {
			t.Fatal("неверная проверка сети", id, err)
		}
	}
	wallet18Intents(t, true)
}
