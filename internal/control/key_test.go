package control

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/desktop"
	"baker/internal/install"
)

func newKeyController(t *testing.T, live bool) *Controller {
	t.Helper()
	home := filepath.Join(t.TempDir(), "Application Support", "Тест", "TezosBaker")
	c, err := New(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	bin := filepath.Join(home, "bin")
	if err = os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"octez-accuser", "octez-client", "octez-baker", "octez-dal-node", "octez-signer"} {
		if err = os.WriteFile(filepath.Join(bin, name), nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if live {
		src := os.Getenv("OCTEZ_SIGNER_BIN")
		if src == "" {
			t.Skip("укажите путь к проверенному Octez Signer 26.0")
		}
		if !install.VerifiedSigner(src) {
			t.Fatal("не прошла проверка Octez Signer")
		}
		in, err := os.Open(src)
		if err != nil {
			t.Fatal(err)
		}
		defer in.Close()
		out, err := os.OpenFile(filepath.Join(bin, "octez-signer"), os.O_WRONLY, 0700)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(out, in)
		if err = errors.Join(err, out.Close()); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestKeyRefusesToReplace(t *testing.T) {
	c := newKeyController(t, false)
	if c.Read().LocalKey.State != "none" {
		t.Fatal("ожидался новый профиль")
	}
	if c.Do("createConsensusKey", "untrusted") == nil {
		t.Fatal("параметры не допускаются")
	}
	c.keyPrompt = func(context.Context) (*os.File, error) {
		t.Error("непроверенному подписанту нельзя передавать пароль")
		return nil, nil
	}
	if err := c.Do("createConsensusKey", ""); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait()
	if c.Read().LocalKey.State != "failed" {
		t.Fatal("не распознан подменённый исполняемый файл")
	}
	dir := c.keyDir()
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := c.Do("createConsensusKey", ""); err != nil {
		t.Fatal(err)
	}
	if c.Read().LocalKey.State != "blocked" {
		t.Fatal("нельзя использовать существующий каталог")
	}
	src := filepath.Join(c.home, "other")
	if err := os.Mkdir(src, 0700); err != nil {
		t.Fatal(err)
	}
	if err := publishKey(src, dir); err == nil {
		t.Fatal("заменён существующий каталог")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, dir); err != nil {
		t.Fatal(err)
	}
	if account.ReadLocalKey(dir).State != "blocked" {
		t.Fatal("принята символьная ссылка")
	}
	if err := publishKey(src, dir); err == nil {
		t.Fatal("заменена ссылка")
	}
}

func TestNoKeyWithoutServices(t *testing.T) {
	c := newKeyController(t, false)
	if err := os.Remove(filepath.Join(c.home, "bin", "octez-signer")); err != nil {
		t.Fatal(err)
	}
	if c.Do("createConsensusKey", "") == nil || c.Read().LocalKey.State != "none" {
		t.Fatal("недоступный подписант")
	}
}

func testPipe(content string) (*os.File, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	_, err = io.WriteString(w, content)
	w.Close()
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

func TestPromptFailure(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{desktop.ErrPasswordCancelled, "Создание ключа отменено"},
		{context.DeadlineExceeded, "K02"},
		{nil, "K03"},
		{desktop.ErrPasswordEmpty, "K03"},
		{desktop.ErrPasswordProtocol, "K04"},
		{errors.New("do-not-log-this"), "K05"},
	} {
		result := promptFailure(tc.err)
		if !strings.HasPrefix(result.Message, tc.code) || strings.Contains(result.Message, "do-not-log-this") ||
			(result.State == "none") != (tc.err == desktop.ErrPasswordCancelled) || result.Address != "" || result.PublicKey != "" {
			t.Fatal("неверный статус диалога", tc.code)
		}
	}
}

// Реальный подписант работает только с временной папкой и одноразовым паролем.
func TestRealConsensusKey(t *testing.T) {
	c := newKeyController(t, true)
	if err := c.Do("address", "tz1burnburnburnburnburnburnburjAYjjX"); err != nil {
		t.Fatal(err)
	}
	before := c.Read()
	// В журнал пишем безопасный итог, а не технический ответ системного окна.
	const marker = "do-not-forward-native-error"
	for _, tc := range []struct {
		err   error
		state string
	}{{desktop.ErrPasswordCancelled, "none"}, {nil, "failed"}, {desktop.ErrPasswordEmpty, "failed"}, {errors.New(marker), "failed"}} {
		c.keyPrompt = func(context.Context) (*os.File, error) { return nil, tc.err }
		if err := c.Do("createConsensusKey", ""); err != nil {
			t.Fatal(err)
		}
		c.wg.Wait()
		if current := c.Read(); current.LocalKey.State != tc.state || current.LocalKey.Message == "" || len(current.Events) == 0 || current.Events[len(current.Events)-1].Message != current.LocalKey.Message {
			t.Fatal("неверная реакция на отмену или сбой")
		}
		if _, err := os.Stat(c.keyDir()); !os.IsNotExist(err) {
			t.Fatal("остался незавершенный профиль")
		}
	}
	var buf [16]byte
	rand.Read(buf[:])
	pass := "пароль-🧪" + hex.EncodeToString(buf[:])
	var prompts atomic.Int32
	started, release := make(chan struct{}, 1), make(chan struct{})
	c.keyPrompt = func(ctx context.Context) (*os.File, error) {
		prompts.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
		}
		return testPipe(strings.Repeat(pass+"\n", 2))
	}
	if err := c.Do("createConsensusKey", ""); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("пропущен диалог")
	}
	if err := c.Do("createConsensusKey", ""); err != nil {
		t.Fatal(err)
	}
	if c.Read().LocalKey.State != "creating" {
		t.Fatal("диалог не отображается")
	}
	close(release)
	c.wg.Wait()
	state := c.Read()
	key := state.LocalKey
	if key.State != "ready" || !account.Valid(key.Address) || !strings.HasPrefix(key.PublicKey, "edpk") || prompts.Load() != 1 {
		t.Fatal("ошибка создания ключа", key.State, key.Message)
	}
	if state.Config != before.Config || state.Signer != before.Signer || state.Baker != before.Baker || state.DAL != before.DAL || state.Report != nil {
		t.Fatal("создание не должно менять настройки и запускать службы")
	}
	cmd := exec.Command(filepath.Join(c.home, "bin", "octez-signer"), "--base-dir", ".", "show", "address", "consensus")
	cmd.Dir = c.keyDir()
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + cmd.Dir}
	public, err := cmd.Output()
	if err != nil || !bytes.Contains(public, []byte(key.Address)) || !bytes.Contains(public, []byte(key.PublicKey)) {
		t.Fatal("публичные данные не подтверждены Octez Signer")
	}
	data, _ := json.Marshal(state)
	for _, bad := range []string{marker, pass, "edesk", "edsk", "secret_keys", "encrypted:"} {
		if bytes.Contains(data, []byte(bad)) {
			t.Fatal("непубличные данные в API или журнале")
		}
	}
	err = filepath.WalkDir(c.home, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if strings.HasPrefix(d.Name(), ".new-shadownet-signer-") {
			t.Error("остался временный профиль")
		}
		if d.IsDir() || filepath.Dir(path) == filepath.Join(c.home, "bin") {
			return nil
		}
		b, e := os.ReadFile(path)
		if bytes.Contains(b, []byte(pass)) {
			t.Error("пароль сохранён на диск")
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := New(c.home)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if got := other.Read().LocalKey; got != key {
		t.Fatalf("повторный запуск: %s %s", got.State, got.Message)
	}
	if other.Do("createConsensusKey", "") == nil {
		t.Fatal("не разрешать замену")
	}
	if got := account.ReadLocalKey(c.keyDir()); got != key {
		t.Fatalf("профиль изменился: %s", got.State)
	}
	for _, filename := range []string{"secret_keys", "public_keys", "public_key_hashs"} {
		name := filepath.Join(c.keyDir(), filename)
		old, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range [][]byte{
			[]byte(`[{"name":"consensus","value":"unencrypted:INVALID"}]`),
			[]byte(`[{"name":"consensus","value":"tz1burnburnburnburnburnburnburjAYjjX"}]`),
			[]byte(strings.Repeat("x", 4200))} {
			if err = os.WriteFile(name, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if k := account.ReadLocalKey(c.keyDir()); k.State != "blocked" || k.PublicKey != "" || k.Address != "" {
				t.Fatal("принят неверный профиль", filename)
			}
		}
		if err = os.WriteFile(name, old, 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.Chmod(name, 0644); err != nil {
			t.Fatal(err)
		}
		if account.ReadLocalKey(c.keyDir()).State != "blocked" {
			t.Fatal("приняты небезопасные права")
		}
		if err = os.Chmod(name, 0600); err != nil {
			t.Fatal(err)
		}
		alt := name + ".bak"
		if os.Rename(name, alt) != nil || os.Symlink(alt, name) != nil {
			t.Fatal("создание тестовой ссылки")
		}
		if account.ReadLocalKey(c.keyDir()).State != "blocked" {
			t.Fatal("принята ссылка")
		}
		if os.Remove(name) != nil || os.Rename(alt, name) != nil {
			t.Fatal("восстановление тестового файла")
		}
	}
	if account.ReadLocalKey(c.keyDir()) != key {
		t.Fatal("проверка восстановления")
	}
}
