package services

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
)

// Строку запуска печатает протокольная служба после загрузки параметров.
// Раннее "baker for protocol ... is now running" ещё не означает готовность.
var startupLine = regexp.MustCompile(`(?m)^(Baker|Accuser) 26\.[0-9]+(?:\.[0-9]+)? \([^\r\n)]{1,80}\) for [[:alnum:]]+ started\.\r?$`)

const outputLimit = 16 << 10

type childOutput struct {
	name  string
	ready chan struct{}
	tail  []byte
}

func observe(name string) *childOutput {
	return &childOutput{name: name, ready: make(chan struct{})}
}

// os/exec передаёт stdout и stderr одному Writer последовательно.
// Хвост нужен только для классификации. Запрещено публиковать его в журнале.
func (o *childOutput) Write(p []byte) (int, error) {
	n := len(p)
	if n >= outputLimit {
		o.tail = append(o.tail[:0], p[n-outputLimit:]...)
	} else {
		if excess := len(o.tail) + n - outputLimit; excess > 0 {
			o.tail = o.tail[:copy(o.tail, o.tail[excess:])]
		}
		o.tail = append(o.tail, p...)
	}
	select {
	case <-o.ready:
	default:
		for _, m := range startupLine.FindAllSubmatch(o.tail, -1) {
			if strings.EqualFold("octez-"+string(m[1]), o.name) {
				close(o.ready)
				break
			}
		}
	}
	return n, nil
}

func (o *childOutput) failure(err error) error {
	var exit *exec.ExitError
	status := "код 0"
	if errors.As(err, &exit) {
		status = fmt.Sprintf("код %d", exit.ExitCode())
		if w, ok := exit.Sys().(syscall.WaitStatus); ok && w.Signaled() {
			status = fmt.Sprintf("сигнал %d", w.Signal())
		}
	} else if err != nil {
		return fmt.Errorf("Не удалось запустить %s", o.name)
	}
	if detail := o.diagnostic(); detail != "" {
		status += " · " + detail
	}
	reason, network := o.reason()
	failure := fmt.Errorf("Процесс %s остановился (%s). %s", o.name, status, reason)
	if network {
		select {
		case <-o.ready:
			return connectionLoss{failure}
		default:
		}
	}
	return failure
}

// Передаём только константы из списка. Имена файлов, параметры команд,
// текст исключений и ответы RPC остаются за пределами интерфейса.
func (o *childOutput) diagnostic() string {
	tail := bytes.ToLower(o.tail)
	var tags []string
	for _, step := range []struct{ pattern, code string }{
		{"initializing brassaia context", "Brassaia"},
		{"baker will run with the following", "client_daemon"},
		{"node is bootstrapped", "bootstrapped"},
		{"read liquidity baking toggle vote", "liquidity_baking"},
		{"starting baker for protocol", "starting_agent"},
		{"starting baker daemon", "starting_daemon"},
	} {
		if bytes.Contains(tail, []byte(step.pattern)) {
			tags = append(tags, step.code)
			break
		}
	}
	for _, code := range []string{"EACCES", "EPERM", "ENOSPC", "ENOENT", "EMFILE", "EADDRINUSE", "ECONNREFUSED", "ECONNRESET", "ENAMETOOLONG", "EINVAL", "SIGABRT", "SIGSEGV", "Out_of_memory", "Stack_overflow", "Invalid_argument", "Sys_error", "Unix_error", "Assert_failure", "Failure(", "Fatal error", "dyld["} {
		if bytes.Contains(tail, bytes.ToLower([]byte(code))) {
			tags = append(tags, strings.TrimRight(code, "(["))
			break
		}
	}
	return strings.Join(tags, " / ")
}

func (o *childOutput) reason() (string, bool) {
	tail := bytes.ToLower(o.tail)
	has := func(words ...string) bool {
		for _, word := range words {
			if bytes.Contains(tail, []byte(word)) {
				return true
			}
		}
		return false
	}
	switch {
	case has("high watermark", "high_watermark", "previously signed", "already signed", "double signing", "double baking", "previously baked", "level too low"):
		return "Проверьте историю подписи и второй экземпляр бейкера. Не удаляйте защитные файлы", false
	case has("no space left", "enospc", "disk quota exceeded"):
		return "Освободите место на диске с данными узла", false
	case has("too many open files", "emfile", "enfile:"):
		return "Достигнут лимит открытых файлов. Проверьте лимиты системы", false
	case has("permission denied", "operation not permitted", "read-only file system", "eacces", "eperm"):
		return "Проверьте права на чтение и запись в папке профиля и доступ к данным узла", false
	case has("library not loaded", "dyld[", "symbol not found", "error while loading shared libraries"):
		return "Проверьте библиотеки Octez в разделе «Компьютер»", false
	case has("zcash params", "zcash-params", "sapling-spend.params", "sapling-output.params", "sapling parameters"):
		return "Проверьте установку параметров Sapling рядом с узлом Octez", false
	case has("node version is octez", "incompatible node version", "unsupported protocol", "unknown protocol", "no protocol plugin", "unrecognized option", "unknown option", "invalid option", "unrecognized command"):
		return "Сверьте протокол сети и версии узла, бейкера и Accuser", false
	case has("wallet is locked", "already locked", "lock held", "failed to acquire lock", "unable to lock", "resource temporarily unavailable", "address already in use", "failed to create the pidfile"):
		return "Проверьте, не занят ли профиль или порт другой копией Octez", false
	case has("cannot find key", "no public key", "no secret key", "unknown secret key", "no matching key", "failed to sign", "signing failed", "remote signer", "signer error", "unknown alias", "cannot find a matching key", "cannot find a corresponding key", "failed to decrypt", "127.0.0.1:6732/keys/"):
		return "Проверьте подписант и соответствие активному ключу консенсуса", false
	case has("failed to register profiles", "dal node is not reachable", "cannot connect to the dal", "dal node is unreachable"):
		return "Проверьте доступность RPC и профиль узла DAL", true
	case has("connection refused", "econnrefused", "econnreset", "failed to connect", "cannot connect", "connection failed", "connection reset", "lost connection", "connection closed"):
		return "Проверьте локальные соединения с узлом, DAL и подписантом", true
	case has("cannot open context", "failed to load context", "cannot load context", "invalid context", "context hash mismatch", "cannot open store", "no such file or directory", "enoent", "directory doesn't exist", "enametoolong", "file name too long"):
		return "Проверьте пути к данным узла и профилю Octez", false
	}
	select {
	case <-o.ready:
		return "Служба завершилась после старта. Проверьте журнал Octez", false
	default:
		return "Octez не подтвердил запуск. Проверьте журнал службы", false
	}
}
