package services

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/install"
	"baker/internal/platform"
)

var (
	errLocalProfile   = errors.New("Локальный ключ изменился или недоступен. Проверьте профиль подписанта и перезапустите приложение.")
	errManagedExit    = errors.New("Octez Signer завершил работу или перестал подтверждать ключ. Проверьте журнал подписанта.")
	errManagedNetwork = errors.New("Не удалось подтвердить состояние узла и делегата. Проверьте синхронизацию.")
)

// CheckManaged выполняется до запроса пароля и повторно перед запуском.
// Существующий TCP-сервер не останавливаем и не считаем своим.
func CheckManaged(home string, expected account.LocalKey) error {
	if !filepath.IsAbs(home) || !install.VerifiedSigner(filepath.Join(home, "bin", "octez-signer")) {
		return errors.New("Не удалось проверить Octez Signer 26.0. Проверьте установку служб бейкера.")
	}
	if expected.State != "ready" || account.ReadLocalKey(filepath.Join(home, chain.Current().Name+"-signer")) != expected {
		return errLocalProfile
	}
	if chain.Current().Name == "mainnet" {
		if filepath.Base(home) != "mainnet" || filepath.Base(filepath.Dir(home)) != "profiles" {
			return errLocalProfile
		}
		return checkSocketPath(socketPath(expected.Address))
	}
	l, err := net.Listen("tcp4", "127.0.0.1:6732")
	if err != nil {
		return errors.New("Порт 127.0.0.1:6732 занят или недоступен. Проверьте, запущен ли другой подписант.")
	}
	l.Close()
	return nil
}

// RunManaged запускает только существующий профиль выбранной сети. valid(false)
// перепроверяет условия запуска, valid(true) сообщает о проверенной готовности.
func RunManaged(ctx context.Context, home string, expected account.LocalKey, input *os.File, valid func(bool) bool) error {
	if err := CheckManaged(home, expected); err != nil {
		return err
	}
	dir := filepath.Join(home, chain.Current().Name+"-signer")
	guards := filepath.Join(home, "guards")
	if platform.PrivateDir(guards) != nil {
		return errManagedJournal
	}
	lock, err := reserve(guards, chain.Current().Name+"-signer")
	if err != nil {
		return errors.New("Профиль занят или недоступен. Проверьте, нет ли другой копии подписанта.")
	}
	defer lock.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !valid(false) {
		return errManagedNetwork
	}
	if input == nil || account.ReadLocalKey(dir) != expected {
		return errLocalProfile
	}
	if err = beginManagedJournal(guards, dir, expected.Address); err != nil {
		return err
	}

	run, stop := context.WithCancel(ctx)
	defer stop()
	// Фильтр magic-bytes разрешает только консенсусные сообщения.
	// Он не ограничивает сеть, поэтому каждой сети выделен свой профиль.
	args := managedArgs(expected.Address)
	cmd := command(run, filepath.Join(home, "bin", "octez-signer"), dir, args...)
	cmd.Stdin = input
	cmd.ExtraFiles = []*os.File{lock}
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	// stdout и stderr не перехватываются. В stdin ровно один ответ и EOF.
	err = cmd.Start()
	input.Close()
	finish := func() error { return finishManagedJournal(guards, dir, expected.Address) }
	if err != nil {
		if finish() != nil {
			return errManagedJournal
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("Не удалось запустить Octez Signer. Проверьте установку служб бейкера.")
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	started := false
	var sock *managedSocket
	if chain.Current().Name == "mainnet" {
		sock = &managedSocket{k: key{Alias: "consensus", Address: expected.Address, Public: expected.PublicKey}, pid: cmd.Process.Pid}
	}
	ready := func() bool {
		if sock != nil {
			return sock.check(run) == nil
		}
		if signerMode(run, signer) != nil {
			return false
		}
		_, e := readSigner(run, signer, key{Address: expected.Address, Public: expected.PublicKey})
		return e == nil
	}
	check := func() error {
		timer := time.NewTimer(150 * time.Millisecond)
		defer timer.Stop()
		deadline := time.Now().Add(20 * time.Second)
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-done:
				if !started {
					return errors.New("Octez Signer не смог открыть ключ. Проверьте пароль ключа и доступность локального соединения.")
				}
				return errManagedExit
			case <-timer.C:
				if account.ReadLocalKey(dir) != expected {
					return errLocalProfile
				}
				if !valid(false) {
					return errManagedNetwork
				}
				if ready() {
					select {
					case <-done:
						return errManagedExit
					default:
					}
					if !started && sock != nil && !activeSocket.CompareAndSwap(nil, sock) {
						return errManagedExit
					}
					if !started && !valid(true) {
						return errManagedNetwork
					}
					started = true
					timer.Reset(3 * time.Second)
				} else if started || time.Now().After(deadline) {
					return errManagedExit
				} else {
					timer.Reset(150 * time.Millisecond)
				}
			}
		}
	}
	err = check()
	if sock != nil {
		activeSocket.CompareAndSwap(sock, nil)
	}
	stop()
	<-done
	// Octez 26 завершает штатную обработку SIGINT с кодом 127.
	// После аварии активной службы не считаем журнал проверенным.
	if started && cmd.ProcessState.ExitCode() != 0 && cmd.ProcessState.ExitCode() != 127 {
		return errManagedJournal
	}
	if finish() != nil {
		return errManagedJournal
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func managedArgs(address string) []string {
	args := []string{"--base-dir", ".", "launch"}
	if chain.Current().Name == "mainnet" {
		args = append(args, "local", "signer", "--socket", socketPath(address))
	} else {
		args = append(args, "http", "signer", "--address", "127.0.0.1", "--port", "6732")
	}
	return append(args, "--check-high-watermark", "--magic-bytes", "0x11,0x12,0x13")
}
