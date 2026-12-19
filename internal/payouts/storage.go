package payouts

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/platform"
	"baker/internal/rewards"
)

const (
	journalName = "journal.json"
	maxJournal  = 32 << 20
	maxCycle    = 8 << 20
	maxHistory  = 512 << 20
)

// Снимки циклов неизменяемы. При подтверждении пакета достаточно
// атомарно заменить только список снимков и историю пакетов.
type record struct {
	Cycle    int64
	Size     int64
	Checksum string
	stamp    os.FileInfo
}

func (r record) name() string { return "cycle-" + strconv.FormatInt(r.Cycle, 10) + ".json" }

type journal struct {
	Version          int
	Network, Address string
	Cycles           []record
	Batches          []Batch
	Checksum         string `json:",omitempty"`
}

func (b *Book) directory() string {
	return filepath.Join(b.home, "payouts-"+b.network+"-"+b.address)
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Контрольная сумма обнаруживает случайное повреждение. Она не защищает
// от владельца компьютера с доступом на запись ко всему профилю.
func (b *Book) encode() ([]byte, bool) {
	j := journal{1, b.network, b.address, b.records, b.Batches, ""}
	payload, err := json.Marshal(j)
	if err != nil {
		return nil, false
	}
	j.Checksum = digest(payload)
	raw, err := json.Marshal(j)
	return raw, err == nil && len(raw) <= maxJournal
}

func privateFile(path string, limit int64) (os.FileInfo, error) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() < 1 || st.Size() > limit {
		return nil, ErrStorage
	}
	sys := st.Sys().(*syscall.Stat_t)
	if sys.Uid != uint32(os.Getuid()) || sys.Nlink != 1 {
		return nil, ErrStorage
	}
	return st, nil
}

func readFile(path string, limit int64) ([]byte, error) {
	st, err := privateFile(path, limit)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrStorage
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(st, actual) || actual.Size() != st.Size() {
		return nil, ErrStorage
	}
	raw := make([]byte, st.Size())
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, ErrStorage
	}
	return raw, nil
}

// Отдельная отметка в профиле обнаруживает удаление всей подпапки.
// При первом запуске отсутствуют и папка, и отметка.
func (b *Book) read() ([]byte, error) {
	if b.home == "" || platform.PrivateDir(b.home) != nil {
		return nil, ErrStorage
	}
	dir := b.directory()
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		if _, e := os.Lstat(dir + ".started"); os.IsNotExist(e) {
			return nil, nil
		}
		return nil, ErrStorage
	}
	if err != nil || !info.IsDir() || platform.PrivateDir(dir) != nil {
		return nil, ErrStorage
	}
	if err := publishMarker(dir); err != nil {
		return nil, ErrStorage
	}
	return readFile(filepath.Join(dir, journalName), maxJournal)
}

// Первая запись устанавливает целую папку одним rename. Если приложение
// закрылось до перемещения отметки, завершаем этот шаг при следующем запуске.
func publishMarker(dir string) error {
	dest := dir + ".started"
	if _, err := os.Lstat(dest); os.IsNotExist(err) {
		src := filepath.Join(dir, ".started")
		if _, err := privateFile(src, 1); err != nil || os.Rename(src, dest) != nil || syncDir(filepath.Dir(dir)) != nil || syncDir(dir) != nil {
			return ErrStorage
		}
	}
	data, err := readFile(dest, 1)
	if err != nil || string(data) != "1" {
		return ErrStorage
	}
	return nil
}

func Load(home, network, address string) (*Book, error) {
	if _, err := chain.Lookup(network); err != nil || !account.Valid(address) {
		return nil, ErrInvalid
	}
	b := &Book{home: home, network: network, address: address}
	raw, err := b.read()
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return b, nil
	}
	var j journal
	if json.Unmarshal(raw, &j) != nil || j.Version != 1 || j.Network != network || j.Address != address || len(j.Cycles) == 0 {
		return nil, ErrStorage
	}
	b.records, b.Batches = j.Cycles, j.Batches
	canonical, ok := b.encode()
	if !ok || !bytes.Equal(raw, canonical) {
		return nil, ErrStorage
	}
	verified := map[string]bool{}
	var size int64
	for i, r := range b.records {
		if r.Size < 1 || r.Size > maxCycle || r.Size > maxHistory-size || i > 0 && r.Cycle != b.records[i-1].Cycle+1 {
			return nil, ErrStorage
		}
		name := filepath.Join(b.directory(), r.name())
		b.records[i].stamp, err = privateFile(name, r.Size)
		if err != nil {
			return nil, ErrStorage
		}
		data, err := readFile(name, r.Size)
		var s rewards.Split
		if err != nil || int64(len(data)) != r.Size || digest(data) != r.Checksum || json.Unmarshal(data, &s) != nil || r.Cycle != s.Cycle || !validSplit(s, address, verified) {
			return nil, ErrStorage
		}
		b.Cycles = append(b.Cycles, s)
		size += r.Size
	}
	if !b.replay() {
		return nil, ErrStorage
	}
	b.revision = sha256.Sum256(raw)
	return b, nil
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// Проверяем содержимое при изменении файла, не перечитывая всю базу
// при каждом подтверждении. При загрузке всегда сверяем каждую сумму.
func (r record) unchanged(dir string) bool {
	name := filepath.Join(dir, r.name())
	st, err := privateFile(name, r.Size)
	if err != nil || st.Size() != r.Size {
		return false
	}
	if r.stamp != nil && st.ModTime().Equal(r.stamp.ModTime()) && os.SameFile(st, r.stamp) {
		return true
	}
	data, err := readFile(name, r.Size)
	return err == nil && digest(data) == r.Checksum
}

func (b *Book) store(next *Book) (*Book, error) {
	if !next.replay() {
		return nil, ErrInvalid
	}
	dir := b.directory()
	old, err := b.read()
	if err != nil {
		return nil, err
	}
	if len(b.Cycles) == 0 {
		if old != nil || b.revision != ([32]byte{}) || len(b.Batches) != 0 {
			return nil, ErrStorage
		}
	} else {
		// В том числе не даём устаревшему снимку перезаписать новый журнал.
		before, ok := b.encode()
		if !ok || sha256.Sum256(old) != b.revision || !bytes.Equal(before, old) {
			return nil, ErrStorage
		}
	}
	var size int64
	for _, r := range b.records {
		if !r.unchanged(dir) {
			return nil, ErrStorage
		}
		size += r.Size
	}
	var entry record
	var data []byte
	if len(next.Cycles) > len(b.Cycles) {
		s := next.Cycles[len(next.Cycles)-1]
		data, err = json.Marshal(s)
		if err != nil || len(data) > maxCycle || int64(len(data)) > maxHistory-size {
			return nil, ErrStorage
		}
		entry = record{Cycle: s.Cycle, Size: int64(len(data)), Checksum: digest(data)}
		next.records = append(slices.Clone(b.records), entry)
	}
	raw, ok := next.encode()
	// Оставляем место для хеша и статуса уже зарезервированной операции.
	if !ok || (next.Pending() != nil && len(raw) > maxJournal-256 && next.Batches[len(next.Batches)-1].Hash == "") {
		return nil, ErrStorage
	}
	if old == nil {
		dir, err = os.MkdirTemp(b.home, ".payouts-")
		if err != nil {
			return nil, ErrStorage
		}
		defer os.RemoveAll(dir)
		if platform.Store(dir, ".started", 1) != nil {
			return nil, ErrStorage
		}
	}
	// Сначала сохраняем новый снимок, затем добавляем ссылку на него.
	if data != nil {
		path := filepath.Join(dir, entry.name())
		// После сбоя между двумя записями снимок можно использовать снова.
		if _, e := os.Lstat(path); os.IsNotExist(e) {
			if platform.Store(dir, entry.name(), json.RawMessage(data)) != nil {
				return nil, ErrStorage
			}
		} else if !entry.unchanged(dir) {
			return nil, ErrStorage
		}
		next.records[len(next.records)-1].stamp, err = privateFile(path, entry.Size)
		if err != nil || syncDir(dir) != nil {
			return nil, ErrStorage
		}
	}
	if platform.Store(dir, journalName, json.RawMessage(raw)) != nil || syncDir(dir) != nil {
		return nil, ErrStorage
	}
	if old == nil && (os.Rename(dir, b.directory()) != nil || syncDir(b.home) != nil || publishMarker(b.directory()) != nil) {
		return nil, ErrStorage
	}
	next.revision = sha256.Sum256(raw)
	return next, nil
}
