// Package platform проверяет ресурсы независимо от состояния Octez.
package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"baker/internal/chain"
)

type Machine struct {
	OS        string
	Arch      string
	CPU       int
	Memory    int64
	Disk      int64
	Directory string
	Network   string
	Clock     string
}

func Free(dir string) int64 {
	var s syscall.Statfs_t
	if syscall.Statfs(dir, &s) != nil {
		return -1
	}
	return int64(s.Bavail) * int64(s.Bsize)
}
func Local(dir string) Machine {
	m := Machine{OS: runtime.GOOS, Arch: runtime.GOARCH, CPU: runtime.NumCPU(), Directory: dir, Disk: Free(dir), Network: "unknown", Clock: "unknown"}
	if runtime.GOOS == "linux" {
		if b, err := os.ReadFile("/proc/meminfo"); err == nil {
			var kb int64
			fmt.Sscanf(string(b), "MemTotal: %d", &kb)
			m.Memory = kb * 1024
		}
	} else if runtime.GOOS == "darwin" {
		out, _ := exec.Command("/usr/sbin/sysctl", "-n", "hw.memsize").Output()
		m.Memory, _ = strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	}
	return m
}

// Доступность публичного RPC и состояние локального узла показываются отдельно.
func Connection(ctx context.Context, chainID string) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, publicRPCTimeout)
	defer cancel()
	net := chain.Current()
	if chainID != net.ID {
		return "error", "unknown"
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", net.RPC+"/chains/main/chain_id", nil)
	cl := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cl.Do(req)
	if err != nil {
		return "offline", "unknown"
	}
	defer res.Body.Close()
	var id string
	body, err := io.ReadAll(io.LimitReader(res.Body, 513))
	if err != nil || len(body) > 512 || res.StatusCode != 200 || json.Unmarshal(body, &id) != nil || id != chainID {
		return "error", "unknown"
	}
	// Прокси может отдавать кэшированную дату, не делаем выводов о часах по старому ответу.
	if res.Header.Get("Age") != "" && res.Header.Get("Age") != "0" {
		return "ok", "unknown"
	}
	if t, e := http.ParseTime(res.Header.Get("Date")); e == nil {
		if time.Since(t).Abs() < 10*time.Second {
			return "ok", "ok"
		}
		return "ok", "check"
	}
	return "ok", "unknown"
}

func PrivateDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	s, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !s.IsDir() || s.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) || s.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("Требуется личная папка владельца без доступа для остальных пользователей")
	}
	return nil
}
func Store(dir string, name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cl := f.Close(); err == nil {
		err = cl
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
