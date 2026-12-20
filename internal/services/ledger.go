package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/platform"
)

var ledgerURI = regexp.MustCompile(`^ledger://[a-z]{1,32}(-[a-z]{1,32}){3}/ed25519/([1-9][0-9]?|100)h/0h$`)

func ledgerDir(home string, k account.LocalKey, uri string) (string, bool) {
	mainnet := filepath.Base(home) == "mainnet" && filepath.Base(filepath.Dir(home)) == "profiles"
	if !filepath.IsAbs(home) || filepath.Clean(home) != home || mainnet != (chain.Current().Name == "mainnet") ||
		k.State != "ready" || k.Message != "" || !ledgerURI.MatchString(uri) {
		return "", false
	}
	if _, _, ok := account.Ed25519Public(k.Address, k.PublicKey); !ok {
		return "", false
	}
	return filepath.Join(home, chain.Current().Name+"-ledger", k.Address), true
}

// Octez 26 читает открытый ключ из кэша. В secret_keys записывается
// исключительно ссылка на устройство, по которой Octez запрашивает подпись.
func ledgerFiles(k account.LocalKey, uri string) map[string]any {
	return map[string]any{
		"public_key_hashs": []item{{"consensus", k.Address}},
		"public_keys": []any{map[string]any{"name": "consensus", "value": map[string]string{
			"locator": "unencrypted:" + k.PublicKey, "key": k.PublicKey,
		}}},
		"secret_keys": []item{{"consensus", uri}},
	}
}

// PrepareLedger публикует только новый профиль. Повторное подключение
// допускается исключительно для тех же публичных данных и устройства.
func PrepareLedger(home string, k account.LocalKey, uri string) error {
	dir, ok := ledgerDir(home, k, uri)
	if !ok || platform.PrivateDir(home) != nil || platform.PrivateDir(filepath.Dir(dir)) != nil {
		return errLocalProfile
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		if LedgerMatches(home, k, uri) {
			return nil
		}
		return errLocalProfile
	}
	// Потерю существующего кошелька нельзя принимать за первую настройку.
	if _, err := os.Lstat(filepath.Join(home, "guards", "signer-"+k.Address+".json")); !os.IsNotExist(err) {
		return errManagedJournal
	}
	scratch, err := os.MkdirTemp(filepath.Dir(dir), ".ledger-")
	if err != nil {
		return errLocalProfile
	}
	defer os.RemoveAll(scratch)
	for name, value := range ledgerFiles(k, uri) {
		if platform.Store(scratch, name, value) != nil {
			return errLocalProfile
		}
	}
	if publishLedger(scratch, dir) != nil || !LedgerMatches(home, k, uri) {
		return errLocalProfile
	}
	return nil
}

func ledgerFileMatches(path string, value any) bool {
	expect, err := json.Marshal(value)
	if err != nil {
		return false
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Mode() != 0600 || st.Size() != int64(len(expect)) ||
		st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || st.Sys().(*syscall.Stat_t).Nlink != 1 {
		return false
	}
	got, err := io.ReadAll(io.LimitReader(f, int64(len(expect))+1))
	return err == nil && bytes.Equal(got, expect)
}

// LedgerMatches ничего не создаёт и не опрашивает USB. Состояние устройства
// и авторизацию подписи контроллер проверяет отдельно от публичного кэша.
func LedgerMatches(home string, k account.LocalKey, uri string) bool {
	dir, ok := ledgerDir(home, k, uri)
	if !ok {
		return false
	}
	for _, path := range []string{home, filepath.Dir(dir), dir} {
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return false
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, f := range files {
		if f.Type()&os.ModeSymlink != 0 || f.Name() == "config" || f.Name() == "config.json" || f.Name() == "authorized_keys" {
			return false
		}
	}
	for name, value := range ledgerFiles(k, uri) {
		if !ledgerFileMatches(filepath.Join(dir, name), value) {
			return false
		}
	}
	return true
}

// RunLedger запускает проверенный Octez Signer без пароля и без HTTP
// в обеих сетях. Состояние устройства по USB проверяется вызывающей стороной.
func RunLedger(ctx context.Context, home string, k account.LocalKey, uri string, valid func(bool) bool) error {
	dir, ok := ledgerDir(home, k, uri)
	matches := func() bool { return LedgerMatches(home, k, uri) }
	if !ok || !matches() {
		return errLocalProfile
	}
	if !install.VerifiedSigner(filepath.Join(home, "bin", "octez-signer")) {
		return errSignerBinary
	}
	if err := checkSocketPath(socketPath(k.Address)); err != nil {
		return err
	}
	return runManaged(ctx, home, dir, k, nil, true, matches, valid)
}
