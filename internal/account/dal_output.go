package account

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// В интерфейс передаём только известные этапы, без сырых строк от пиров,
// локальных путей, адресов кошельков или содержимого файлов.
type DALProgress struct {
	Port int
	Info string
}

var errDALPort = errors.New("DAL не смог занять порт P2P")

const dalTailLimit = 16 << 10

type dalOutput struct {
	port   int
	update func(DALProgress)
	tail   []byte
	stage  int
	dns    bool
}

var dalStages = []struct{ match, message, name string }{
	{"configuration loaded successfully", "Проверяем связь с узлом Tezos", "настройки прочитаны"},
	{"starting the dal node", "Получаем параметры сети", "связь с узлом Tezos установлена"},
	{"generating an identity file", "Создаём сетевой идентификатор DAL. Это может занять несколько минут", "создание идентификатора"},
	{"waiting for a block with a known protocol plugin", "Проверяем протокол сети", "проверка протокола"},
	{"running profiles:", "Открываем хранилище DAL", "загрузка профиля"},
	{"the dal node store is ready", "Проверяем параметры блоков", "хранилище открыто"},
	{"rpc server is listening on", "Подключаемся к сети DAL", "локальный RPC запущен"},
	{"the dal node is ready", "Ожидаем подключения к другим узлам DAL", "служба запущена"},
}

func (d *dalOutput) emit(msg string) {
	if d.update != nil {
		d.update(DALProgress{d.port, msg})
	}
}

func (d *dalOutput) Write(p []byte) (int, error) {
	n := len(p)
	if n >= dalTailLimit {
		d.tail = append(d.tail[:0], p[n-dalTailLimit:]...)
	} else {
		if excess := len(d.tail) + n - dalTailLimit; excess > 0 {
			d.tail = d.tail[:copy(d.tail, d.tail[excess:])]
		}
		d.tail = append(d.tail, p...)
	}
	if d.stage < len(dalStages) {
		// В одном фрагменте может быть часть строки или несколько этапов.
		start := max(0, len(d.tail)-n-96)
		part := bytes.ToLower(d.tail[start:])
		if !d.dns && bytes.Contains(part, []byte("dns resolution returned no bootstrap ip address")) {
			d.dns = true
			d.emit("DNS не вернул адреса узлов DAL. Проверьте подключение к интернету и настройки DNS")
		}
		for i := d.stage; i < len(dalStages); i++ {
			if bytes.Contains(part, []byte(dalStages[i].match)) {
				d.stage = i + 1
				if d.dns && d.stage == len(dalStages) {
					d.emit("Ждём адреса узлов DAL. Проверьте DNS и подключение к интернету")
				} else {
					d.emit(dalStages[i].message)
				}
			}
		}
	}
	return n, nil
}

func (d *dalOutput) failure(err error) error {
	var exit *exec.ExitError
	status := "код 0"
	if errors.As(err, &exit) {
		status = fmt.Sprintf("код %d", exit.ExitCode())
		if w, ok := exit.Sys().(syscall.WaitStatus); ok && w.Signaled() {
			status = fmt.Sprintf("сигнал %d", w.Signal())
		}
	} else if err != nil {
		switch {
		case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
			return errors.New("Система запретила запуск octez-dal-node. Проверьте права на запуск и доступ к папке DAL")
		case errors.Is(err, syscall.ENOEXEC):
			return errors.New("Файл octez-dal-node не подходит для этой системы. Проверьте версию и архитектуру Octez")
		default:
			return errors.New("Не удалось запустить octez-dal-node. Проверьте установку служб бейкера и доступ к папке DAL")
		}
	}
	s := strings.ToLower(string(d.tail))
	has := func(values ...string) bool {
		for _, v := range values {
			if strings.Contains(s, v) {
				return true
			}
		}
		return false
	}
	inUse := has("address in use", "address already in use", "eaddrinuse")
	bindTarget := fmt.Sprintf("p2p server on this address: 0.0.0.0:%d", d.port)
	stage := "запуск процесса"
	if d.stage > 0 {
		stage = dalStages[d.stage-1].name
	}
	why := "Причина не распознана. Откройте журнал и проверьте последний этап запуска"
	switch {
	case inUse && has("initializing "+bindTarget, "initialising "+bindTarget) && d.stage < len(dalStages) && exit != nil && exit.ExitCode() > 0:
		return fmt.Errorf("%w %d (%s). Проверьте, работает ли другой узел DAL", errDALPort, d.port, status)
	case inUse:
		why = "Не удалось открыть слушающий порт. Проверьте, не запущена ли вторая копия DAL"
	case has("library not loaded", "error while loading shared libraries", "dyld:", "symbol not found"):
		why = "Не загружается системная библиотека Octez. Проверьте зависимости в разделе «Компьютер»"
	case has("data directory is locked", "already locked", "locked by another", "database is locked"):
		why = "Папка DAL занята другим процессом. Дождитесь его остановки. Не удаляйте файлы блокировки"
	case has("no space left", "enospc", "disk is full", "disk quota exceeded"):
		why = "На диске с данными DAL закончилось место. Освободите место и повторите запуск"
	case has("permission denied", "operation not permitted", "read-only file system", "eacces", "eperm", "erofs"):
		why = "Нет прав на запись. Проверьте доступ приложения к папке данных DAL"
	case has("too many open files", "emfile", "enfile"):
		why = "Система исчерпала лимит открытых файлов. Закройте лишние приложения и повторите запуск"
	case has("file name too long", "enametoolong"):
		why = "Путь к папке DAL слишком длинный"
	case has("not_enough_l1_history", "the l1 node's history mode stores block data"):
		why = "Узел Tezos хранит недостаточно истории для DAL. Проверьте режим хранения узла"
	case has("wrong_chain_id", "wrong chain id", "incompatible network"):
		why = "Профиль DAL относится к другой сети. Проверьте папку выбранной сети"
	case has("loading configuration failed", "invalid configuration", "configuration file is invalid", "failed to load configuration", "error while reading the configuration"):
		why = "Не удалось прочитать настройки DAL. Проверьте config.json в папке DAL"
	case has("sqlite", "corrupt database", "cannot open database"):
		why = "Ошибка базы данных DAL. Проверьте доступ к диску и свободное место. Сохраните текущую папку"
	case has("unknown option", "unrecognized option", "unrecognised option", "invalid option"):
		why = "Установленная версия DAL не поддерживает параметры запуска. Проверьте, что узел и DAL используют Octez 26.0"
	case has("no such file or directory", "enoent", "not a directory", "enotdir"):
		why = "Не найден файл или каталог DAL. Проверьте, доступен ли диск с данными"
	case has("failed to load identity", "invalid identity", "identity file is corrupted"):
		why = "Не удалось прочитать сетевой идентификатор DAL. Проверьте доступ к файлу identity.json"
	case has("connection refused", "econnrefused", "failed to connect to the l1"):
		why = "Сбой подключения к узлу Tezos. Проверьте его синхронизацию и повторите запуск"
	case has("out of memory", "cannot allocate memory", "enomem"):
		why = "Недостаточно памяти. Освободите память и повторите запуск"
	}
	return fmt.Errorf("DAL остановлен (%s, %s). %s", status, stage, why)
}
