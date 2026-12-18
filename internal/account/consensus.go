package account

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/blake2b"
	"golang.org/x/sys/unix"
)

// LocalKey содержит только данные для показа. Активный ключ берём отдельно из RPC.
type LocalKey struct {
	State, Address, PublicKey, Message string
}

const readFlags = unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK

// Не следуем по ссылкам, включая ссылки внутри хранилища. Не читаем файлы
// чужих пользователей, доступные группе, общедоступные или с жёсткими ссылками.
func walletValue(dir int, name string) string {
	fd, err := unix.Openat(dir, name, readFlags, 0)
	if err != nil {
		return ""
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG ||
		st.Mode&0077 != 0 || st.Uid != uint32(os.Geteuid()) || st.Nlink != 1 || st.Size > 4096 {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	defer clear(raw)
	if err != nil || len(raw) > 4096 {
		return ""
	}
	var items []struct {
		Name  string
		Value json.RawMessage
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&items) != nil || dec.Decode(new(any)) != io.EOF || len(items) != 1 || items[0].Name != "consensus" {
		return ""
	}
	v := items[0].Value
	defer clear(v)
	var value string
	if json.Unmarshal(v, &value) == nil {
		return value
	}
	// После show address Octez 26 кеширует полученный публичный ключ
	// вместе с локатором. Убеждаемся, что в них один и тот же edpk.
	if name == "public_keys" {
		var cached struct{ Locator, Key string }
		d := json.NewDecoder(bytes.NewReader(v))
		d.DisallowUnknownFields()
		if d.Decode(&cached) == nil && cached.Locator == "unencrypted:"+cached.Key {
			return cached.Locator
		}
	}
	return ""
}

func validLocalKey(address, public, encrypted string) bool {
	if len(public) != 54 || !strings.HasPrefix(public, "edpk") ||
		len(encrypted) != 88 || !strings.HasPrefix(encrypted, "edesk") ||
		!Valid(address) || !strings.HasPrefix(address, "tz1") {
		return false
	}
	// Tezos Base58Check. У edpk 32 байта ключа, у edesk 56 байт шифротекста с солью.
	pk := checked58(public, 36)
	sk := checked58(encrypted, 61)
	if !bytes.HasPrefix(pk, []byte{13, 15, 37, 217}) || !bytes.HasPrefix(sk, []byte{7, 90, 60, 179, 41}) {
		return false
	}
	h, _ := blake2b.New(20, nil)
	h.Write(pk[4:])
	return bytes.Equal(checked58(address, 23)[3:], h.Sum(nil))
}

// ReadLocalKey обрабатывает один выделенный профиль Octez Signer. Любое
// неизвестное содержимое блокирует создание, даже если папка кажется пустой.
func ReadLocalKey(path string) LocalKey {
	blocked := LocalKey{State: "blocked", Message: "Не удалось проверить существующую папку подписанта. Файлы сохранены. Проверьте права доступа и профиль подписанта перед повторным запуском."}
	fd, err := unix.Open(path, readFlags|unix.O_DIRECTORY, 0)
	if errors.Is(err, unix.ENOENT) {
		return LocalKey{State: "none"}
	}
	if err != nil {
		return blocked
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != uint32(os.Geteuid()) || st.Mode&0077 != 0 {
		return blocked
	}
	address := walletValue(fd, "public_key_hashs")
	pk, ok := strings.CutPrefix(walletValue(fd, "public_keys"), "unencrypted:")
	if !ok {
		return blocked
	}
	enc, ok := strings.CutPrefix(walletValue(fd, "secret_keys"), "encrypted:")
	if !ok || !validLocalKey(address, pk, enc) {
		return blocked
	}
	return LocalKey{State: "ready", Address: address, PublicKey: pk}
}
