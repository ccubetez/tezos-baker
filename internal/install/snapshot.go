package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"baker/internal/chain"
)

var blockHash = regexp.MustCompile(`^B[1-9A-HJ-NP-Za-km-z]{50}$`)

func readJSON(ctx context.Context, url string, v any) error {
	res, err := request(ctx, http.MethodGet, url, "", 0)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(data) > 65536 || json.Unmarshal(data, v) != nil {
		return errors.New("не удалось прочитать сведения о снимке или сети")
	}
	return nil
}

// Если узел не отвечает, повторяем проверку целиком у другого поставщика.
// Несовпадение сети или хеша всегда завершает проверку отказом.
func checkSnapshotBlock(ctx context.Context, level int64, expected string) error {
	n := chain.Current()
	for _, base := range []string{n.RPC, n.BackupRPC} {
		host := base + "/chains/main"
		part, cancel := context.WithTimeout(ctx, 15*time.Second)
		var id, hash string
		err := readJSON(part, host+"/chain_id", &id)
		if err == nil && id != n.ID {
			cancel()
			return errors.New("независимый узел подключён к другой сети")
		}
		if err == nil {
			err = readJSON(part, fmt.Sprintf("%s/blocks/%d/hash", host, level), &hash)
		}
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		if hash != expected {
			return fmt.Errorf("независимый узел %s не подтвердил хеш блока", n.Title)
		}
		return nil
	}
	return fmt.Errorf("не удалось проверить блок снимка через узлы %s. Повторите попытку позже", n.Title)
}

func PlanSnapshot(ctx context.Context) (Plan, error) {
	n := chain.Current()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var data struct {
		Header struct {
			Chain string `json:"chain_name"`
			Hash  string `json:"block_hash"`
			Level int64  `json:"level"`
			Mode  string `json:"mode"`
		} `json:"snapshot_header"`
	}
	if err := readJSON(ctx, n.Snapshot+".json", &data); err != nil {
		return Plan{}, err
	}
	h := data.Header
	if h.Chain != n.ChainName || h.Level <= 0 || h.Mode != "rolling" || !blockHash.MatchString(h.Hash) {
		return Plan{}, errors.New("нет корректного снимка rolling для " + n.Title)
	}
	// Доверие к источнику снимка не заменяет проверку по независимому узлу.
	if err := checkSnapshotBlock(ctx, h.Level, h.Hash); err != nil {
		return Plan{}, err
	}
	res, err := request(ctx, http.MethodHead, n.Snapshot, "", 0)
	if err != nil {
		return Plan{}, err
	}
	defer res.Body.Close()
	tag, crc := res.Header.Get("ETag"), crcHeader(res.Header)
	if res.ContentLength < 1 || res.ContentLength > 128<<30 || tag == "" || crc == "" {
		return Plan{}, errors.New("источник не указал допустимый размер, ETag или CRC32C. Попробуйте позже")
	}
	return Plan{Title: fmt.Sprintf("%s · снимок блока %d", n.Title, h.Level), networkID: n.ID, Size: res.ContentLength, Hash: h.Hash, level: h.Level, etag: tag, crc: crc}, nil
}

// FetchSnapshot проверяет передачу. Содержимое блоков проверяет Octez при импорте с --block plan.Hash.
func FetchSnapshot(ctx context.Context, p Plan, file string, progress func(int64)) error {
	n := chain.Current()
	if p.networkID != n.ID || p.level < 1 || p.Size < 1 || p.crc == "" || p.etag == "" || !blockHash.MatchString(p.Hash) {
		return errors.New("сначала проверьте снимок " + n.Title)
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		return errors.New("путь для загрузки снимка занят")
	}
	tmp, err := tempDir(filepath.Dir(file))
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, "rolling")
	if err := download(ctx, asset{url: n.Snapshot, size: p.Size}, src, p.etag, p.crc, &meter{progress: progress}); err != nil {
		return err
	}
	return publish(src, file)
}
