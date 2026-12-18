// Package octez запускает один управляемый узел выбранной сети и читает локальный RPC.
package octez

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"baker/internal/chain"
)

// Значения для старых вызовов. Устанавливаются один раз, до запуска служб.
var (
	ChainID = chain.Current().ID
	Genesis = chain.Current().Genesis
)

func SelectNetwork(name string) error {
	if err := chain.Select(name); err != nil {
		return err
	}
	n := chain.Current()
	ChainID, Genesis = n.ID, n.Genesis
	return nil
}

var (
	ErrWrongChain = errors.New("сеть узла не совпадает с выбранной. Запуск заблокирован")
	errRPC        = errors.New("нет ответа от локального узла Octez")
	errInvalidRPC = errors.New("не удалось проверить данные локального узла")
)

type Status struct {
	ChainID  string
	Level    int64
	HeadTime time.Time
	Synced   bool
	Peers    int // -1, если метод /network/connections недоступен
	Protocol string
}

// Прямой доступ только к loopback, без системного HTTP-прокси и переходов по ссылкам.
var client = &http.Client{
	Transport:     &http.Transport{MaxIdleConnsPerHost: 2, IdleConnTimeout: 15 * time.Second, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func rpc(ctx context.Context, port int, path string, out any) error {
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errRPC
	}
	req.Header.Set("Accept", "application/json")
	r, err := client.Do(req)
	if err != nil {
		return errRPC
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return errRPC
	}
	const maxSize = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r.Body, maxSize+1))
	if err != nil || len(data) > maxSize || json.Unmarshal(data, out) != nil {
		return errInvalidRPC
	}
	return nil
}

// Probe независимо проверяет сеть, свежесть головы и признак синхронизации Octez.
func Probe(ctx context.Context, port int) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var st Status
	if port < 1 || port > 65535 {
		return st, errRPC
	}
	if err := rpc(ctx, port, "/chains/main/chain_id", &st.ChainID); err != nil {
		return st, err
	}
	if st.ChainID != ChainID {
		return st, ErrWrongChain
	}
	var hash string
	if err := rpc(ctx, port, "/chains/main/blocks/genesis/hash", &hash); err != nil {
		return st, err
	}
	if hash != Genesis {
		return st, ErrWrongChain
	}
	var head struct {
		ChainID   string    `json:"chain_id"`
		Level     *int64    `json:"level"`
		Timestamp time.Time `json:"timestamp"`
		Protocol  string    `json:"protocol"`
	}
	if err := rpc(ctx, port, "/chains/main/blocks/head/header", &head); err != nil {
		return st, err
	}
	if head.ChainID != ChainID {
		return st, ErrWrongChain
	}
	if head.Level == nil || *head.Level < 0 || head.Timestamp.IsZero() || head.Protocol == "" {
		return st, errInvalidRPC
	}
	var sync struct {
		Bootstrapped bool   `json:"bootstrapped"`
		State        string `json:"sync_state"`
	}
	if err := rpc(ctx, port, "/chains/main/is_bootstrapped", &sync); err != nil {
		return st, err
	}
	st.Level, st.HeadTime, st.Protocol = *head.Level, head.Timestamp, head.Protocol
	var peers []json.RawMessage
	st.Peers = -1
	if rpc(ctx, port, "/network/connections", &peers) == nil && peers != nil {
		st.Peers = len(peers)
	}
	// При застывшей цепочке Octez может остаться bootstrapped.
	age := time.Since(head.Timestamp)
	st.Synced = sync.Bootstrapped && sync.State == "synced" && st.Level > 0 && st.Peers != 0 && age > -30*time.Second && age < 90*time.Second
	return st, nil
}
