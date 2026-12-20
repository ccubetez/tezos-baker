package control

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/octez"
	"baker/internal/services"
)

// Пустой код означает, что проверка неприменима или результат неизвестен.
// Не передаём сюда произвольные сообщения служб, адреса и пути.
type healthProbeResult struct {
	RPC, DAL, Signer, Binary, P2P, NodeP2P string
	Node                                   octez.Status
	DALPeers                               int
}

// Подключение без отправки данных не занимает порт при одновременном запуске
// службы. Тайм-аут не доказывает, что порт занят или свободен.
func healthPort(ctx context.Context, port int) string {
	d := net.Dialer{Timeout: 250 * time.Millisecond}
	conn, err := d.DialContext(ctx, "tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err == nil {
		conn.Close()
		return "busy"
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return "free"
	}
	return ""
}

func healthDALPorts(ctx context.Context, primary, fallback int) string {
	a := healthPort(ctx, primary)
	if a == "free" {
		return "free"
	}
	b := healthPort(ctx, fallback)
	if b == "free" {
		return "free"
	}
	if a == "busy" && b == "busy" {
		return "busy"
	}
	return ""
}

// Отдельный активный ключ проверяет обычный адаптер подписанта. В Mainnet
// он работает только с локальным сокетом своего процесса. Подпись не нужна.
func healthSignerExpected(s State) bool {
	r := s.Report
	if s.Ledger.Busy || s.Ledger.Selected {
		return ledgerSignerExpected(&s, r)
	}
	if s.Config.WatchOnly || s.Phase != "ready" || !s.Node.Synced || s.Node.ChainID != s.NetworkID ||
		s.Config.Network != chain.Current().Name || s.NetworkID != octez.ChainID ||
		r == nil || !r.Ready || r.Forbidden || r.Delegate != "active" || r.Address != s.Config.Address ||
		!account.Valid(r.Address) || !account.Valid(r.Consensus) || r.Consensus == r.Address || r.Companion == r.Address {
		return false
	}
	for _, stamp := range []time.Time{r.HeadTime, s.Node.HeadTime} {
		if age := time.Since(stamp); age < -15*time.Second || age > time.Minute {
			return false
		}
	}
	if s.ManagedSigner == "ready" {
		return s.LocalKey.State == "ready" && s.LocalKey.Address == r.Consensus
	}
	return s.Config.Network == "shadownet" && s.ManagedSigner == "off" && s.Signer == "ready"
}

func probeHealth(ctx context.Context, s State, exe string) healthProbeResult {
	v := probeHealthAt(ctx, s, exe, rpcPort, dalPort, 11732, 11734)
	if s.Phase == "idle" && s.Task == "" {
		v.NodeP2P = healthPort(ctx, 19732)
	}
	return v
}

// Проверяем снимок вне блокировки контроллера. Версию Octez уже читает detect
// при запуске и обновлении. Фоновая проверка не запускает файлы из PATH.
func probeHealthAt(ctx context.Context, s State, exe string, rpc, dal, primary, fallback int) healthProbeResult {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	v := healthProbeResult{DALPeers: -1}
	if ctx.Err() != nil {
		return v
	}
	if exe != "" {
		v.Binary = "missing"
		if fi, err := os.Stat(exe); err == nil && fi.Mode().IsRegular() && fi.Mode()&0111 != 0 &&
			fi.Mode()&0002 == 0 && fi.Size() > 0 && filepath.IsAbs(exe) && filepath.Base(exe) == "octez-node" {
			v.Binary = "ok"
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		switch {
		case s.Task == "" && s.Phase == "idle":
			v.RPC = healthPort(ctx, rpc)
		case s.Task == "node" && (s.Phase == "ready" || s.Phase == "sync" || s.Phase == "reconnect"):
			st, err := octez.Probe(ctx, rpc)
			switch {
			case errors.Is(err, octez.ErrWrongChain):
				v.RPC = "wrong"
			case err != nil:
				v.RPC = "unavailable"
			default:
				v.RPC, v.Node = "ok", st
				if st.Synced && v.Binary == "ok" && healthSignerExpected(s) && ctx.Err() == nil {
					r := s.Report
					v.Signer = "unavailable"
					checkCtx := ctx
					if s.Ledger.Selected {
						checkCtx = services.WithLedger(ctx)
					}
					if services.Check(checkCtx, exe, filepath.Join(s.Config.Root, "baker"), r.Consensus, r.Companion, rpc) == nil {
						v.Signer = "ok"
					}
				}
			}
		}
	})
	switch s.DAL {
	case "off":
		v.DAL = healthPort(ctx, dal)
		v.P2P = healthDALPorts(ctx, primary, fallback)
	case "ready", "waiting":
		n, err := account.ProbeDAL(ctx, dal)
		if err != nil {
			v.DAL = "unavailable"
		} else {
			v.DAL, v.DALPeers = "ok", n
			if n == 0 {
				v.DAL = "offline"
			}
		}
	}
	wg.Wait()
	return v
}
