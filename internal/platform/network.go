package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"baker/internal/chain"
)

const (
	headPath    = "/chains/main/blocks/head/header"
	maxHeadSize = 16 << 10
	// При медленном соединении принимаем ответ вплоть до следующего замера.
	publicRPCTimeout = 12 * time.Second
)

// NetworkHead — ориентир для интерфейса. Готовность к подписи определяет локальный узел.
type NetworkHead struct {
	Level     int64
	Timestamp time.Time
	Source    string
}

// FetchNetworkHead возвращает первый свежий заголовок выбранной сети без локального кэша.
func FetchNetworkHead(ctx context.Context) (NetworkHead, error) {
	return fetchNetworkHead(ctx, http.DefaultTransport)
}

func fetchNetworkHead(ctx context.Context, transport http.RoundTripper) (NetworkHead, error) {
	if err := ctx.Err(); err != nil {
		return NetworkHead{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, publicRPCTimeout)
	defer cancel()
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	// Резервный RPC запускаем при ошибке или через секунду ожидания первого.
	net := chain.Current()
	results := make(chan NetworkHead, 2)
	request := func(base string) { results <- publicHead(ctx, client, base) }
	go request(net.RPC)
	backup := time.AfterFunc(time.Second, func() { request(net.BackupRPC) })
	defer backup.Stop()
	for range 2 {
		select {
		case <-ctx.Done():
			return NetworkHead{}, ctx.Err()
		case head := <-results:
			if err := ctx.Err(); err != nil {
				return NetworkHead{}, err
			}
			if head.Level > 0 {
				return head, nil
			}
			if backup.Stop() {
				go request(net.BackupRPC)
			}
		}
	}
	return NetworkHead{}, errors.New("не удалось получить свежий блок " + net.Title)
}

func publicHead(ctx context.Context, client *http.Client, base string) NetworkHead {
	// Меняем адрес запроса, если промежуточный кэш игнорирует Cache-Control.
	url := base + headPath + "?t=" + strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return NetworkHead{}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "TezosBaker")
	req.Header.Set("Cache-Control", "no-cache, no-store")
	resp, err := client.Do(req)
	if err != nil {
		return NetworkHead{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxHeadSize {
		return NetworkHead{}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxHeadSize+1))
	if err != nil || len(data) < 64 || len(data) > maxHeadSize {
		return NetworkHead{}
	}
	var header struct {
		ChainID   string    `json:"chain_id"`
		Level     int64     `json:"level"`
		Timestamp time.Time `json:"timestamp"`
	}
	if json.Unmarshal(data, &header) != nil || header.ChainID != chain.Current().ID ||
		header.Level <= 0 || header.Level > math.MaxInt32 {
		return NetworkHead{}
	}
	// Дата ответа прокси не подтверждает свежесть самого блока.
	if age := time.Since(header.Timestamp); age > time.Minute || age < -15*time.Second {
		return NetworkHead{}
	}
	return NetworkHead{Level: header.Level, Timestamp: header.Timestamp, Source: req.URL.Hostname()}
}
