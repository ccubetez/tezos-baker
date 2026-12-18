// Package chain задаёт параметры одной сети на весь срок жизни процесса.
// Профиль выбирается до создания контроллера. Для смены нужен новый процесс.
package chain

import (
	"errors"
	"sync/atomic"
)

type Network struct {
	Name, Title, ID, Genesis string
	RPC, BackupRPC           string
	ChainName, Snapshot      string
}

// Точки RPC сверены со списком https://docs.tezos.com/architecture/nodes.
// Вызывающему возвращается копия, чтобы параметры нельзя было изменить.
func Lookup(name string) (Network, error) {
	switch name {
	case "shadownet":
		return Network{
			Name: "shadownet", Title: "Shadownet",
			ID: "NetXsqzbfFenSTS", Genesis: "BMJTFWBgqGUzsvW4JLS1XuCYnpH18pBsLb5UvPCv2eiNC5vUeps",
			RPC: "https://rpc.shadownet.teztnets.com", BackupRPC: "https://tezos-shadownet.octez.io",
			ChainName: "TEZOS_SHADOWNET_2025-08-07T20:00:00Z", Snapshot: "https://snapshots.tzinit.org/shadownet/rolling",
		}, nil
	case "mainnet":
		return Network{
			Name: "mainnet", Title: "Mainnet",
			ID: "NetXdQprcVkpaWU", Genesis: "BLockGenesisGenesisGenesisGenesisGenesisf79b5d1CoW2",
			RPC: "https://rpc.tzkt.io/mainnet", BackupRPC: "https://rpc.tzbeta.net",
			ChainName: "TEZOS_MAINNET", Snapshot: "https://snapshots.tzinit.org/mainnet/rolling",
		}, nil
	default:
		return Network{}, errors.New("Неизвестная сеть Tezos")
	}
}

var active atomic.Pointer[Network]

func Current() Network {
	if p := active.Load(); p != nil {
		return *p
	}
	// Существующие профили до 0.1.8 использовали только Shadownet.
	n, _ := Lookup("shadownet")
	return n
}

// Select вызывается из octez.SelectNetwork при запуске.
func Select(name string) error {
	n, err := Lookup(name)
	if err != nil {
		return err
	}
	if !active.CompareAndSwap(nil, &n) && active.Load().Name != name {
		return errors.New("Смена сети требует перезапуска приложения")
	}
	return nil
}
