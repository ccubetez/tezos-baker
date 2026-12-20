package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/platform"
)

// В Mainnet нет HTTP-подписанта. Локатор Octez должен быть стабильным
// между запусками и помещаться в ограничение sockaddr_un на macOS.
// В /tmp хранится только сокет. Ключ и уровни подписи остаются в профиле.
func socketPath(address string) string {
	id := sha256.Sum256([]byte(chain.Current().Name + "/" + address))
	return fmt.Sprintf("/tmp/tezos-baker-%d-%x/signer.sock", os.Geteuid(), id[:16])
}

type ledgerContext struct{}

// WithLedger фиксирует выбор аппаратного подписанта для Check и Run.
// Даже если сокет исчезнет до проверки, HTTP-подписант не подойдёт.
func WithLedger(ctx context.Context) context.Context {
	return context.WithValue(ctx, ledgerContext{}, true)
}

func wantsLedger(ctx context.Context) bool {
	return ctx.Value(ledgerContext{}) == true
}

func needSocket(ctx context.Context) bool {
	return wantsLedger(ctx) || chain.Current().Name == "mainnet"
}

func signerBase(ctx context.Context, address string) string {
	if needSocket(ctx) {
		return "unix://" + socketPath(address)
	}
	return signer
}

// В Octez 26 Unix-бэкенд принимает pkh только в query. Путь
// /<адрес> работает для HTTP, а в Unix считается частью имени сокета.
func signerLocator(ctx context.Context, address string) string {
	if needSocket(ctx) {
		return signerBase(ctx, address) + "?pkh=" + address
	}
	return signerBase(ctx, address) + "/" + address
}

func checkSocketPath(path string) error {
	if platform.PrivateDir(filepath.Dir(path)) != nil {
		return errors.New("Не удалось создать защищённую папку соединения с Octez Signer.")
	}
	// Не удаляем чужой сокет даже при отсутствии ответа.
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("Путь к локальному сокету Octez Signer уже занят. Проверьте другой экземпляр подписанта.")
	}
	return nil
}

type managedSocket struct {
	k      key
	pid    int
	ledger bool
}

var activeSocket atomic.Pointer[managedSocket]

// Обращаемся только к запущенной нами службе с нужным PID. Ответ на
// запрос публичного ключа сам по себе не подтверждает личность процесса.
func (s *managedSocket) check(ctx context.Context) error {
	path := socketPath(s.k.Address)
	if platform.PrivateDir(filepath.Dir(path)) != nil {
		return errSigner
	}
	st, err := os.Lstat(path)
	if err != nil || st.Mode()&os.ModeSocket == 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errSigner
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return errSigner
	}
	defer c.Close()
	raw, err := c.(*net.UnixConn).SyscallConn()
	if err != nil {
		return errSigner
	}
	owned := false
	if err := raw.Control(func(fd uintptr) { owned = peerMatches(int(fd), s.pid) }); err != nil || !owned {
		return errSigner
	}
	deadline, _ := ctx.Deadline()
	if c.SetDeadline(deadline) != nil {
		return errSigner
	}
	return checkPublicFrame(c, s.k)
}

// Octez 26, Signer_messages.Request.Public_key. Длина кадра в двух байтах
// big-endian. Запрашиваем только публичный ключ Ed25519 (tag 1, tz1 = 0).
// Ответ должен быть ровно Ok (tag 0), Ed25519 (tag 0) и 32 байта ключа.
func checkPublicFrame(c io.ReadWriter, k key) error {
	hash, pub, ok := account.Ed25519Public(k.Address, k.Public)
	if !ok {
		return errSigner
	}
	req := append([]byte{0, 22, 1, 0}, hash...)
	if n, err := c.Write(req); err != nil || n != len(req) {
		return errSigner
	}
	var reply [36]byte
	if _, err := io.ReadFull(c, reply[:]); err != nil || !bytes.Equal(reply[:4], []byte{0, 34, 0, 0}) || !bytes.Equal(reply[4:], pub) {
		return errSigner
	}
	return nil
}

func socketSigner(ctx context.Context, keys []key) (*managedSocket, error) {
	s := activeSocket.Load()
	if s == nil || s.ledger != wantsLedger(ctx) || len(keys) != 1 || keys[0].Address != s.k.Address || (keys[0].Public != "" && keys[0].Public != s.k.Public) {
		return nil, errSigner
	}
	return s, nil
}
