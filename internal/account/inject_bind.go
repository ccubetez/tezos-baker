package account

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"slices"
	"strings"

	"golang.org/x/crypto/blake2b"
)

// Temple возвращает edsig или универсальную sig. Не принимаем другие кривые.
func bindSignature(s string) []byte {
	var prefix []byte
	switch {
	case len(s) == 99 && strings.HasPrefix(s, "edsig"):
		prefix = []byte{9, 245, 205, 134, 18}
	case len(s) == 96 && strings.HasPrefix(s, "sig"):
		prefix = []byte{4, 130, 43}
	default:
		return nil
	}
	body := checked58(s, len(prefix)+ed25519.SignatureSize)
	if !bytes.HasPrefix(body, prefix) {
		return nil
	}
	return body[len(prefix):]
}

// Вычисляем хеш до передачи узлу, чтобы можно было сверить даже потерянный ответ.
func bindHash(signed []byte) string {
	h := blake2b.Sum256(signed)
	data := append([]byte{5, 116}, h[:]...)
	sum := sha256.Sum256(data)
	sum = sha256.Sum256(sum[:])
	n := new(big.Int).SetBytes(append(data, sum[:4]...))
	radix, mod := big.NewInt(58), new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.QuoRem(n, radix, mod)
		out = append(out, base58[mod.Int64()])
	}
	slices.Reverse(out)
	return string(out)
}

// Данные для отправки восстанавливаем из плана в памяти контроллера.
// От страницы принимается только подпись. До инъекции исключаем смену сеанса.
func InjectBind(ctx context.Context, port int, manager string, key LocalKey, p BindPlan, signature string, allowed func() bool) (string, error) {
	if allowed == nil || ctx.Err() != nil || !allowed() || !p.Matches(manager, key) {
		return "", errBindStale
	}
	sig := bindSignature(signature)
	payload, err := hex.DecodeString(p.Payload)
	if err != nil || len(payload) < 2 || payload[0] != 3 || len(sig) != ed25519.SignatureSize {
		return "", errors.New("Не удалось прочитать подпись Temple. Операция не отправлена")
	}
	digest := blake2b.Sum256(payload)
	if !ed25519.Verify(checked58(p.ManagerPK, 36)[4:], digest[:], sig) {
		return "", errors.New("Подпись Temple не соответствует делегату и выбранному ключу. Операция не отправлена")
	}
	if err := p.CheckFresh(ctx, port, manager); err != nil {
		return "", err
	}
	rpc := endpoint(port)
	content := bindContent(manager, key.PublicKey, p.Counter)
	op := map[string]any{"branch": p.Branch, "protocol": BindProtocol, "contents": []map[string]string{content}, "signature": signature}
	var reply []struct{ Contents []map[string]json.RawMessage }
	if !allowed() || ctx.Err() != nil {
		return "", errBindStale
	}
	if rpc.postBind(ctx, "/chains/main/blocks/head/helpers/preapply/operations", []any{op}, &reply) != nil ||
		len(reply) != 1 || len(reply[0].Contents) != 1 || !bindApplied(reply[0].Contents[0], content) {
		return "", errors.New("Предварительная проверка подписи в Octez не прошла. Операция не отправлена. Обновите состояние делегата")
	}
	// Байт 03 нужен только для подписи. Хеш и инъекция используют байты без него.
	signed := append(payload[1:], sig...)
	want := bindHash(signed)
	if !allowed() || ctx.Err() != nil {
		return "", errBindStale
	}
	var actual string
	if rpc.postBind(ctx, "/injection/operation?chain=main", hex.EncodeToString(signed), &actual) != nil || actual != want {
		return want, errors.New("Узел не подтвердил хеш. До проверки в выбранной сети не повторяйте операцию")
	}
	return want, nil
}
