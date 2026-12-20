// Package services подключает подготовленный подписант к Octez в выбранной сети.
package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
	"baker/internal/platform"
)

const signer = "http://127.0.0.1:6732"

var (
	errSigner = errors.New("Подписант не подтвердил публичный ключ. Проверьте Octez Signer")
	errState  = errors.New("Невозможно подтвердить состояние бейкера. Проверьте журнал подписи и отсутствие другой копии")
	errBinary = errors.New("Нужны совместимые octez-client, octez-baker и octez-accuser из одного выпуска Octez 26")
	versionRE = regexp.MustCompile(`\bOctez (26\.\d+(?:\.\d+)?)[ )]`)
	publicRE  = regexp.MustCompile(`^(edpk|sppk|p2pk|BLpk)[1-9A-HJ-NP-Za-km-z]{50,80}$`)
	local     = http.Client{
		Timeout:       1500 * time.Millisecond,
		Transport:     &http.Transport{DisableCompression: true, MaxResponseHeaderBytes: 8192, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

type key struct{ Alias, Address, Public string }
type tools struct{ Client, Baker, Accuser, NodeShare string }
type item struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func endpoints(consensus, companion string) ([]key, error) {
	if !account.Valid(consensus) {
		return nil, errSigner
	}
	keys := []key{{Alias: "consensus", Address: consensus}}
	if strings.HasPrefix(consensus, "tz4") {
		if !account.Valid(companion) || !strings.HasPrefix(companion, "tz4") || companion == consensus {
			return nil, errors.New("Для DAL нужен второй активный ключ tz4")
		}
		keys = append(keys, key{Alias: "companion", Address: companion})
	}
	return keys, nil
}

func fetch(ctx context.Context, url string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errSigner
	}
	req.Header.Set("Accept", "application/json")
	r, err := local.Do(req)
	if err != nil {
		return errSigner
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 1025))
	if err != nil || len(b) > 1024 || r.StatusCode != http.StatusOK || json.Unmarshal(b, result) != nil {
		return errSigner
	}
	return nil
}

// Служба не получает ключей авторизации. Если подписант их требует,
// не выдаём доступность его публичных ключей за готовность к работе.
func signerMode(ctx context.Context, base string) error {
	var status map[string]json.RawMessage
	if err := fetch(ctx, base+"/authorized_keys", &status); err != nil || status == nil {
		return errSigner
	}
	if len(status) > 0 {
		return errors.New("Подписант требует отдельную авторизацию. Эта конфигурация пока не поддерживается")
	}
	return nil
}

func readSigner(ctx context.Context, base string, k key) (string, error) {
	var reply struct {
		Public string `json:"public_key"`
	}
	if fetch(ctx, base+"/keys/"+k.Address, &reply) != nil || !publicRE.MatchString(reply.Public) {
		return "", errSigner
	}
	if k.Public != "" && reply.Public != k.Public {
		return "", errSigner
	}
	return reply.Public, nil
}

func executable(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0111 != 0 && fi.Mode().Perm()&0022 == 0
}

func discover(node string) (tools, error) {
	if !filepath.IsAbs(node) || filepath.Base(node) != "octez-node" || !executable(node) {
		return tools{}, errBinary
	}
	dirs := []string{filepath.Dir(node)}
	if chain.Current().Name == "shadownet" {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin")
	}
	for _, base := range dirs {
		t := tools{
			Client: filepath.Join(base, "octez-client"), Baker: filepath.Join(base, "octez-baker"),
			Accuser: filepath.Join(base, "octez-accuser"), NodeShare: filepath.Join(filepath.Dir(node), "share"),
		}
		if executable(t.Client) && executable(t.Baker) && executable(t.Accuser) {
			return t, nil
		}
	}
	return tools{}, errBinary
}

func command(ctx context.Context, exe, base string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = base
	// Не наследуем настройки кошелька, прокси и заголовки от внешней сессии.
	cmd.Env = []string{"HOME=" + base, "PATH=/usr/bin:/bin", "XDG_DATA_DIRS=" + filepath.Join(filepath.Dir(exe), "share") + ":/opt/homebrew/share:/usr/local/share:/usr/share"}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func global(base string, port int) []string {
	return []string{"--base-dir", base, "--endpoint", "http://127.0.0.1:" + strconv.Itoa(port), "--chain", octez.ChainID}
}

// Временный профиль Octez вычисляет хеш полученного публичного ключа.
// Проверка не запрашивает подпись и не загружает кошелёк владельца.
func verifyPublic(ctx context.Context, client, dir string, port int, k key) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	scratch, err := os.MkdirTemp(dir, ".verify-")
	if err != nil {
		return errState
	}
	defer os.RemoveAll(scratch)
	args := append(global(scratch, port), "import", "public", "key", k.Alias, "unencrypted:"+k.Public)
	if command(ctx, client, scratch, args...).Run() != nil {
		return errSigner
	}
	b, err := os.ReadFile(filepath.Join(scratch, "public_key_hashs"))
	var ids []item
	if err != nil || json.Unmarshal(b, &ids) != nil || len(ids) != 1 || ids[0] != (item{k.Alias, k.Address}) {
		return errSigner
	}
	return nil
}

// Повторная проверка не запускает клиент каждые несколько секунд.
// Кэшируется только результат вычисления хеша неизменного публичного ключа.
var known sync.Map

func readyNode(st octez.Status) bool {
	if !st.Synced {
		return false
	}
	if chain.Current().Name == "mainnet" {
		age := time.Since(st.HeadTime)
		return st.ChainID == chain.Current().ID && st.Protocol == account.BindProtocol && st.Peers > 0 && age >= -15*time.Second && age <= time.Minute
	}
	return true
}

func inspect(ctx context.Context, node, dir, consensus, companion string, port int) (tools, []key, error) {
	if port <= 0 || port > 65535 || port == 6732 || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || filepath.Base(dir) != "baker" {
		return tools{}, nil, errState
	}
	keys, err := endpoints(consensus, companion)
	if err != nil {
		return tools{}, nil, err
	}
	st, err := octez.Probe(ctx, port)
	if err != nil {
		return tools{}, nil, err
	}
	if !readyNode(st) {
		return tools{}, nil, errors.New("Проверьте синхронизацию, подключения узла и версию протокола")
	}
	t, err := discover(node)
	if err != nil {
		return tools{}, nil, err
	}
	if platform.PrivateDir(dir) != nil {
		return tools{}, nil, errState
	}
	if err := confirmKeys(ctx, signerBase(ctx, consensus), keys); err != nil {
		return tools{}, nil, err
	}
	for i := range keys {
		if _, ok := known.Load(keys[i]); !ok {
			if err = verifyPublic(ctx, t.Client, dir, port, keys[i]); err != nil {
				return tools{}, nil, err
			}
			known.Store(keys[i], true)
		}
	}
	return t, keys, nil
}

// Check принимает порт проверенного локального узла L1.
func Check(ctx context.Context, nodeExe, dir, consensus, companion string, port int) error {
	_, _, err := inspect(ctx, nodeExe, dir, consensus, companion, port)
	return err
}

func versions(ctx context.Context, dir string, paths ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	results := make([]string, len(paths))
	for i, p := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := command(ctx, p, dir, "--version").Output()
			if m := versionRE.FindSubmatch(out); err == nil && m != nil {
				results[i] = string(m[1])
			}
		}()
	}
	wg.Wait()
	for _, v := range results {
		if v == "" || v != results[0] {
			return errBinary
		}
	}
	return nil
}

// Run вызывается только после явного разового подтверждения владельца.
func Run(ctx context.Context, nodeExe, dir, nodeDir, consensus, companion, vote string, port, dalPort int, log func(string)) error {
	folder := filepath.Base(nodeDir)
	if !filepath.IsAbs(nodeDir) || !octez.ValidNodeFolder(folder) || nodeDir != filepath.Join(filepath.Dir(dir), folder) || dalPort < 1 || dalPort > 65535 || dalPort == port || dalPort == 6732 || (vote != "on" && vote != "off" && vote != "pass") {
		return errors.New("Неверные параметры запуска бейкера")
	}
	fi, err := os.Lstat(nodeDir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0022 != 0 || fi.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return errState
	}
	t, keys, err := inspect(ctx, nodeExe, dir, consensus, companion, port)
	if err != nil {
		return err
	}
	if err = versions(ctx, dir, nodeExe, t.Client, t.Baker, t.Accuser); err != nil {
		return err
	}
	guard, err := guards()
	if err != nil {
		return err
	}
	lock, err := reserve(guard, consensus)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = validateJournal(guard, filepath.Join(dir, consensus)); err != nil {
		return err
	}
	if count, e := account.ProbeDAL(ctx, dalPort); e != nil || count <= 0 {
		return errors.New("Нет соединений DAL")
	}
	base := signerBase(ctx, consensus)
	if err = healthy(ctx, base, keys, port); err != nil {
		return err
	}
	wallet, err := profile(ctx, dir, keys)
	if err != nil {
		return err
	}
	if err = saveJournal(guard, wallet, true); err != nil {
		return err
	}
	err = supervise(ctx, t, keys, base, wallet, nodeDir, vote, port, dalPort, lock, log)
	if e := saveJournal(guard, wallet, false); e != nil {
		return e
	}
	return err
}

func confirmKeys(ctx context.Context, base string, keys []key) error {
	if needSocket(ctx) {
		s, err := socketSigner(ctx, keys)
		if err != nil || base != signerBase(ctx, s.k.Address) || s.check(ctx) != nil || activeSocket.Load() != s {
			return errSigner
		}
		keys[0].Public = s.k.Public
		return nil
	}
	if activeSocket.Load() != nil {
		return errSigner
	}
	if err := signerMode(ctx, base); err != nil {
		return err
	}
	for i, k := range keys {
		pk, err := readSigner(ctx, base, k)
		if err != nil {
			return err
		}
		keys[i].Public = pk
	}
	return nil
}

// Восстанавливаем только подтверждённые сбои связи. Не используем
// строки локализованных ошибок для решения о повторной подписи.
type connectionLoss struct{ error }

func (e connectionLoss) Unwrap() error { return e.error }
func Recoverable(err error) bool {
	var lost connectionLoss
	return errors.As(err, &lost) && !errors.Is(err, octez.ErrWrongChain)
}
func healthy(ctx context.Context, base string, keys []key, port int) error {
	if err := confirmKeys(ctx, base, keys); err != nil {
		return err
	}
	st, err := octez.Probe(ctx, port)
	if err != nil {
		return connectionLoss{err}
	}
	if !readyNode(st) {
		return connectionLoss{errors.New("Потеряно подтверждение состояния сети. Подписание остановлено")}
	}
	return nil
}

// Дочерние процессы наследуют дескриптор блокировки. После аварии контроллера
// второй экземпляр не запустится, пока предыдущие процессы не завершены.
func reserve(dir, id string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(dir, id+".lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, errState
	}
	if syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		file.Close()
		return nil, errState
	}
	return file, nil
}

// Сохранённые ссылки на подписанта сверяются перед каждым запуском.
// Ключи и nonces никогда не заменяются автоматически.
func profile(ctx context.Context, dir string, keys []key) (string, error) {
	if len(keys) == 0 || (!needSocket(ctx) && activeSocket.Load() != nil) {
		return "", errSigner
	}
	if needSocket(ctx) {
		if s, err := socketSigner(ctx, keys); err != nil || keys[0] != s.k {
			return "", errSigner
		}
	}
	wallet := filepath.Join(dir, keys[0].Address)
	var ids, locators []item
	var pubs []any
	for _, k := range keys {
		uri := signerLocator(ctx, k.Address)
		ids = append(ids, item{k.Alias, k.Address})
		locators = append(locators, item{k.Alias, uri})
		pubs = append(pubs, map[string]any{"name": k.Alias, "value": map[string]string{"locator": uri, "key": k.Public}})
	}
	files := map[string]any{"public_key_hashs": ids, "public_keys": pubs, "secret_keys": locators}
	if _, err := os.Lstat(wallet); os.IsNotExist(err) {
		scratch, e := os.MkdirTemp(dir, ".profile-")
		if e != nil {
			return "", errState
		}
		defer os.RemoveAll(scratch)
		for n, data := range files {
			if platform.Store(scratch, n, data) != nil {
				return "", errState
			}
		}
		if os.Rename(scratch, wallet) != nil {
			return "", errState
		}
	}
	if platform.PrivateDir(wallet) != nil {
		return "", errState
	}
	list, err := os.ReadDir(wallet)
	if err != nil {
		return "", errState
	}
	for _, f := range list {
		if f.Type()&os.ModeSymlink != 0 || f.Name() == "config" || f.Name() == "config.json" || f.Name() == "per_block_votes.json" {
			return "", errState
		}
	}
	for n, v := range files {
		expect, _ := json.Marshal(v)
		path := filepath.Join(wallet, n)
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Size() != int64(len(expect)) {
			return "", errState
		}
		have, err := os.ReadFile(path)
		if err != nil || string(have) != string(expect) {
			return "", errState
		}
	}
	return wallet, nil
}

func supervise(ctx context.Context, t tools, keys []key, base, wallet, nodeDir, vote string, port, dalPort int, lock *os.File, log func(string)) error {
	stopCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 2)
	count := 0
	defer func() {
		cancel()
		for count > 0 {
			<-done
			count--
		}
	}()
	start := func(exe string, args []string, out *childOutput) error {
		cmd := command(stopCtx, exe, wallet, args...)
		// Для системного бейкера также ищем Sapling в комплекте локального узла.
		if t.NodeShare != "" && t.NodeShare != filepath.Join(filepath.Dir(exe), "share") {
			for i, val := range cmd.Env {
				if old, ok := strings.CutPrefix(val, "XDG_DATA_DIRS="); ok {
					cmd.Env[i] = "XDG_DATA_DIRS=" + t.NodeShare + ":" + old
				}
			}
		}
		cmd.Stdout, cmd.Stderr = out, out
		cmd.ExtraFiles = []*os.File{lock}
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("Не удалось запустить %s", out.name)
		}
		count++
		go func() { err := cmd.Wait(); done <- out.failure(err) }()
		return nil
	}
	// cmd.Dir указывает на проверенный профиль. С абсолютным путём Octez
	// пишет логи в соседнюю Application%20Support при наличии пробела.
	accuser, baker := observe("octez-accuser"), observe("octez-baker")
	if err := start(t.Accuser, append(global(".", port), "run"), accuser); err != nil {
		return err
	}
	args := append(global(".", port), "run", "with", "local", "node", nodeDir)
	for _, k := range keys {
		args = append(args, k.Alias)
	}
	args = append(args, "--liquidity-baking-toggle-vote", vote, "--dal-node", "http://127.0.0.1:"+strconv.Itoa(dalPort), "--record-state")
	if err := start(t.Baker, args, baker); err != nil {
		return err
	}
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	deadline := time.NewTimer(60 * time.Second)
	defer deadline.Stop()
	var stable <-chan time.Time
	waitBaker, waitAccuser := baker.ready, accuser.ready
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-done:
			count--
			return err
		case <-waitBaker:
			waitBaker = nil
			if waitAccuser == nil {
				deadline.Stop()
				stable = time.After(3 * time.Second)
			}
		case <-waitAccuser:
			waitAccuser = nil
			if waitBaker == nil {
				deadline.Stop()
				stable = time.After(3 * time.Second)
			}
		case <-deadline.C:
			name := "octez-baker"
			if waitBaker == nil {
				name = "octez-accuser"
			}
			return fmt.Errorf("Нет подтверждения запуска %s за 60 секунд. Проверьте журнал Octez", name)
		case <-stable:
			stable = nil
			if err := healthy(stopCtx, base, keys, port); err != nil {
				return err
			}
			select {
			case err := <-done:
				count--
				return err
			case <-ctx.Done():
				return ctx.Err()
			default:
				if log != nil {
					log("Запущены процессы Octez Baker и Accuser. Участие проверяется отдельно.")
				}
			}
		case <-tick.C:
			if err := healthy(stopCtx, base, keys, port); err != nil {
				return err
			}
		}
	}
}
