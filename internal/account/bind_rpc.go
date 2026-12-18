package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// Octez может закрыть соединение сразу после ответа forge. Не используем
// пул GET-запросов, чтобы каждый POST шёл по отдельному соединению.
var bindHTTP = http.Client{
	Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true, MaxResponseHeaderBytes: 32768},
	Timeout:   httpLocal.Timeout, CheckRedirect: httpLocal.CheckRedirect,
}

// На этом пути возможна подпись. Передаём данные только локальному Octez.
// Без прокси, редиректов, журналирования и автоматического повтора запроса.
func (r localRPC) postBind(ctx context.Context, path string, body, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return errors.New("Не удалось подготовить запрос к Octez")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, string(r)+path, bytes.NewReader(data))
	if err != nil {
		return errors.New("Неверный запрос к Octez")
	}
	req.GetBody = nil
	req.Close = true
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := bindHTTP.Do(req)
	if err != nil {
		return errors.New("Локальный RPC недоступен")
	}
	defer res.Body.Close()
	const max = 128 << 10
	answer, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(answer) > max || res.StatusCode < 200 || res.StatusCode >= 300 || json.Unmarshal(answer, out) != nil {
		return errors.New("Локальный узел не подтвердил операцию")
	}
	return nil
}
