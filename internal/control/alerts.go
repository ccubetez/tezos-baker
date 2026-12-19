package control

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"baker/internal/chain"
	"baker/internal/telegram"
)

// В config.json хранится только случайная ссылка. Отдельная область имён
// не даёт использовать запись подписанта или запись другой сети.
type telegramRef struct {
	Network, ID       string
	Enabled, Deleting bool
}

func (r telegramRef) id() string {
	return vaultID("tezos-baker/v1/telegram", r.Network, r.ID)
}

func (r telegramRef) valid(network string) bool {
	if network != chain.Current().Name || r.Network != network || len(r.ID) != 64 {
		return false
	}
	_, err := hex.DecodeString(r.ID)
	return err == nil
}

type TelegramState struct {
	Available, Enabled, Saved, Busy bool
	Error, Status                   string
	LastSent                        int64
}

type telegramClient interface {
	Available() bool
	Test(context.Context, string, string, string) error
	Save(context.Context, string, string, string) error
	Send(context.Context, string, string) error
	Delete(context.Context, string) error
}

type alertSession struct {
	client                           telegramClient
	busy                             bool // Только явные запросы пользователя. Доставку можно отменить.
	issue, status                    string
	lastSent                         int64
	worker                           *alertWorker
	next                             string
	latest                           string
	latestAt, nextSend, limitedUntil time.Time
}

type alertWorker struct {
	cancel context.CancelFunc
}

func (c *Controller) initAlerts() { c.alerts.client = telegram.New() }

func (c *Controller) telegramStateLocked() TelegramState {
	a, r := &c.alerts, c.s.Config.Telegram
	saved := r.valid(c.s.Config.Network)
	s := TelegramState{
		Available: a.client != nil && a.client.Available(),
		Saved:     saved, Enabled: saved && r.Enabled && !r.Deleting,
		LastSent: a.lastSent, Busy: a.busy || a.status == "sending", Error: a.issue, Status: a.status,
	}
	if saved && r.Deleting && !a.busy {
		s.Error = "delete"
	}
	if saved && !s.Available && s.Error == "" {
		s.Error = "storage"
	}
	return s
}

// Не помещаем текст ошибок сети, системного хранилища или Telegram в состояние.
func telegramIssue(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, telegram.ErrInvalid):
		return "invalid"
	case errors.Is(err, telegram.ErrStorage):
		return "storage"
	case errors.Is(err, telegram.ErrRejected):
		return "rejected"
	case errors.Is(err, telegram.ErrLimited):
		return "limited"
	default:
		return "unavailable"
	}
}

func (c *Controller) saveTelegramLocked(r telegramRef) bool {
	cfg := c.s.Config
	cfg.Telegram = r
	if c.save(cfg) != nil {
		c.alerts.issue = "save"
		return false
	}
	return true
}

func (c *Controller) stopAlertsLocked() {
	a := &c.alerts
	if a.worker != nil {
		a.worker.cancel()
		a.worker = nil
	}
	a.next, a.latest = "", ""
	if !a.busy {
		a.status, a.issue = "", ""
	}
}

type telegramSetup struct{ Network, Token, ChatID string }

func (c *Controller) telegramCommandLocked(cmd, value string) error {
	a, cfg := &c.alerts, c.s.Config
	if a.busy {
		return busy
	}
	if c.ctx.Err() != nil || c.switching || cfg.Network != chain.Current().Name || cfg.Network != c.s.NetworkName {
		return notReady
	}
	client, r := a.client, cfg.Telegram
	saved := r.valid(cfg.Network)
	var request telegramSetup
	switch cmd {
	case "telegramSet":
		if saved || len(value) > 512 {
			return notReady
		}
		dec := json.NewDecoder(strings.NewReader(value))
		dec.DisallowUnknownFields()
		if dec.Decode(&request) != nil || dec.Decode(new(any)) != io.EOF || request.Network != cfg.Network {
			return notReady
		}
	case "telegramToggle":
		if !saved || r.Deleting || (value != cfg.Network+":on" && value != cfg.Network+":off") {
			return notReady
		}
		r.Enabled = value == cfg.Network+":on"
		if r.Enabled && (client == nil || !client.Available()) {
			a.issue = "storage"
			return nil
		}
		if r.Enabled == cfg.Telegram.Enabled {
			return nil
		}
		if c.saveTelegramLocked(r) {
			c.stopAlertsLocked()
		}
		return nil
	case "telegramTest":
		if !saved || r.Deleting || value != cfg.Network {
			return notReady
		}
		if a.status == "sending" {
			return busy
		}
	case "telegramForget":
		if !saved || value != cfg.Network {
			return notReady
		}
		r.Enabled, r.Deleting = false, true
		if !c.saveTelegramLocked(r) {
			return nil
		}
		c.stopAlertsLocked()
	default:
		return notReady
	}
	if client == nil || !client.Available() {
		a.issue = "storage"
		return nil
	}
	if cmd != "telegramForget" && time.Now().Before(a.limitedUntil) {
		a.issue = "limited"
		return nil
	}
	c.stopAlertsLocked()
	a.busy = true
	text := telegramMessage(c.s.Language, "test")
	switch cmd {
	case "telegramSet":
		a.status = "saving"
	case "telegramTest":
		a.status = "testing"
	case "telegramForget":
		a.status = "deleting"
	}
	c.spawn(func() {
		ctx, cancel := context.WithTimeout(c.ctx, 40*time.Second)
		defer cancel()
		var err error
		switch cmd {
		case "telegramSet":
			err = client.Test(ctx, request.Token, request.ChatID, text)
			if err == nil {
				err = c.saveTelegramSecret(ctx, client, request)
			}
		case "telegramTest":
			err = client.Send(ctx, r.id(), text)
		case "telegramForget":
			err = client.Delete(ctx, r.id())
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		a.busy, a.status = false, ""
		if c.ctx.Err() != nil || c.switching || c.s.Config.Network != cfg.Network {
			return
		}
		if cmd == "telegramForget" {
			if err != nil || !c.saveTelegramLocked(telegramRef{}) {
				a.issue = "delete"
			} else {
				a.lastSent = 0
			}
			return
		}
		if a.issue != "save" && a.issue != "delete" {
			c.alertResultLocked(err)
		}
		if err == nil {
			a.status = "tested"
			c.deliverAlertsLocked()
		} else {
			a.next = ""
		}
	})
	return nil
}

// Резервируем ссылку до записи в связку. Если приложение закрылось между
// этими действиями, уведомления отключены, запись можно безопасно удалить.
func (c *Controller) saveTelegramSecret(ctx context.Context, client telegramClient, req telegramSetup) error {
	r := telegramRef{Network: req.Network, ID: vaultID(rand.Text()), Deleting: true}
	c.mu.Lock()
	ready := ctx.Err() == nil && !c.switching && c.s.Config.Network == req.Network && c.saveTelegramLocked(r)
	c.mu.Unlock()
	if !ready {
		return telegram.ErrStorage
	}
	err := client.Save(ctx, r.id(), req.Token, req.ChatID)
	if err != nil && client.Delete(ctx, r.id()) != nil {
		c.mu.Lock()
		c.alerts.issue = "delete"
		c.mu.Unlock()
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil || c.switching || c.s.Config.Telegram != r {
		return telegram.ErrStorage
	}
	if err == nil {
		r.Enabled, r.Deleting = true, false
	} else {
		r = telegramRef{}
	}
	if !c.saveTelegramLocked(r) {
		return telegram.ErrStorage
	}
	return err
}

func (c *Controller) alertResultLocked(err error) {
	a := &c.alerts
	now := time.Now()
	a.issue = telegramIssue(err)
	a.nextSend = now.Add(3 * time.Second)
	if err == nil {
		a.lastSent = now.Unix()
	} else if a.issue == "limited" {
		delay := telegram.RetryAfter(err)
		if delay <= 0 {
			delay = time.Minute
		}
		a.limitedUntil = now.Add(delay)
	}
}

// Только фиксированные коды событий. Никаких путей, адресов, журналов или сумм.
func (c *Controller) alertLocked(code string) {
	a, cfg := &c.alerts, c.s.Config
	r := cfg.Telegram
	if !cfg.Watchdog || !r.Enabled || r.Deleting || !r.valid(cfg.Network) || c.switching || c.ctx.Err() != nil ||
		a.issue == "invalid" || a.issue == "rejected" || code == "test" || telegramMessage(c.s.Language, code) == "" {
		return
	}
	if a.latest == code && time.Since(a.latestAt) < 5*time.Minute {
		return
	}
	if a.status == "retry" && a.worker != nil && code != a.next && time.Now().After(a.limitedUntil) {
		// Восстановление уже произошло. Не ждём повтора прежнего сообщения.
		c.stopAlertsLocked()
		a.nextSend = time.Now().Add(3 * time.Second)
	}
	a.latest, a.latestAt = code, time.Now()
	// Держим одно актуальное событие. После возвращения сети устаревшие
	// уведомления о разрыве не должны приходить вслед за восстановлением.
	a.next = code
	c.deliverAlertsLocked()
}

func (c *Controller) deliverAlertsLocked() {
	a := &c.alerts
	if a.busy || a.next == "" || a.worker != nil || !c.s.Config.Watchdog || !c.s.Config.Telegram.Enabled {
		return
	}
	if a.client == nil || !a.client.Available() {
		a.issue = "storage"
		return
	}
	ctx, cancel := context.WithCancel(c.ctx)
	w := &alertWorker{cancel: cancel}
	a.worker = w
	r := c.s.Config.Telegram
	c.spawn(func() {
		defer cancel()
		c.sendAlerts(ctx, w, r)
	})
}

func (c *Controller) sendAlerts(ctx context.Context, w *alertWorker, r telegramRef) {
	var failures int
	for {
		c.mu.Lock()
		a := &c.alerts
		if a.worker != w || ctx.Err() != nil || c.switching || !c.s.Config.Watchdog || c.s.Config.Telegram != r || !r.valid(c.s.Config.Network) {
			c.mu.Unlock()
			return
		}
		deadline := a.nextSend
		if a.limitedUntil.After(deadline) {
			deadline = a.limitedUntil
		}
		if wait := time.Until(deadline); wait > 0 {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
				continue
			}
		}
		client, code := a.client, a.next
		a.next, a.issue, a.status = "", "", "sending"
		text := telegramMessage(c.s.Language, code)
		c.mu.Unlock()
		delivery, cancel := context.WithTimeout(ctx, 22*time.Second)
		err := client.Send(delivery, r.id(), text)
		cancel()
		c.mu.Lock()
		if a.worker != w || ctx.Err() != nil || c.switching {
			c.mu.Unlock()
			return
		}
		c.alertResultLocked(err)
		a.status = ""
		switch a.issue {
		case "":
			a.status = "sent"
			failures = 0
		case "limited", "unavailable":
			failures++
			if failures <= 3 {
				if a.next == "" {
					a.next = code
				}
				a.nextSend = time.Now().Add((5 * time.Second) << (2 * (failures - 1)))
				a.status = "retry"
			}
		default:
			a.next = ""
		}
		if a.next == "" {
			a.worker = nil
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
	}
}

// Тексты не формируются из вывода процессов. В каждом сообщении есть название сети.
func telegramMessage(language, code string) string {
	msg, ok := telegramEvents[code]
	if !ok {
		return ""
	}
	i := 0
	switch language {
	case "ru":
		i = 1
	case "es":
		i = 2
	case "fr":
		i = 3
	case "ja":
		i = 4
	}
	return "Tezos Baker · " + chain.Current().Title + "\n" + msg[i]
}

var telegramEvents = map[string][5]string{
	"test": {
		"Test notification. This bot only sends alerts.",
		"Проверка уведомлений. Бот только отправляет сообщения.",
		"Notificación de prueba. Este bot solo envía avisos.",
		"Notification de test. Ce bot envoie uniquement des alertes.",
		"テスト通知です。このボットは通知の送信専用です。",
	},
	"offline": {
		"Network connection lost. Check your internet connection.",
		"Связь с сетью потеряна. Проверьте подключение к интернету.",
		"Se perdió la conexión a la red. Comprueba el acceso a internet.",
		"Connexion réseau perdue. Vérifiez votre accès à internet.",
		"ネットワーク接続が切れました。インターネット接続を確認してください。",
	},
	"rpc": {
		"The local node is not responding. Check its status in the app.",
		"Локальный узел не отвечает. Проверьте его состояние в приложении.",
		"El nodo local no responde. Comprueba su estado en la aplicación.",
		"Le nœud local ne répond pas. Vérifiez son état dans l’application.",
		"ローカルノードが応答しません。アプリで状態を確認してください。",
	},
	"stalled": {
		"The local node has stopped receiving new blocks. Check synchronization.",
		"Узел перестал получать новые блоки. Проверьте синхронизацию.",
		"El nodo ha dejado de recibir bloques. Comprueba la sincronización.",
		"Le nœud ne reçoit plus de blocs. Vérifiez la synchronisation.",
		"ノードに新しいブロックが届いていません。同期状態を確認してください。",
	},
	"wake": {
		"The computer resumed. The app is checking the network and services.",
		"Компьютер вышел из сна. Приложение проверяет сеть и службы.",
		"El equipo se ha reactivado. Se están comprobando la red y los servicios.",
		"L’ordinateur est sorti de veille. Vérification du réseau et des services en cours.",
		"スリープから復帰しました。ネットワークとサービスを確認しています。",
	},
	"dal": {
		"The DAL node is unavailable. Check its connection in the app.",
		"Узел DAL недоступен. Проверьте его подключение в приложении.",
		"El nodo DAL no está disponible. Comprueba su conexión en la aplicación.",
		"Le nœud DAL est indisponible. Vérifiez sa connexion dans l’application.",
		"DAL ノードを利用できません。アプリで接続を確認してください。",
	},
	"signer": {
		"The signer is unavailable. Check the active key and signer in the app.",
		"Подписант недоступен. Проверьте активный ключ и подписант в приложении.",
		"El firmante no está disponible. Comprueba la clave activa y el firmante en la aplicación.",
		"Le signataire est indisponible. Vérifiez la clé active et le signataire dans l’application.",
		"署名サービスを利用できません。アプリで有効な鍵と署名サービスを確認してください。",
	},
	"baker": {
		"The baker stopped. Check recovery in the app.",
		"Бейкер остановился. Проверьте состояние восстановления в приложении.",
		"El baker se ha detenido. Comprueba la recuperación en la aplicación.",
		"Le baker s’est arrêté. Vérifiez la reprise dans l’application.",
		"ベーカーが停止しました。アプリで復旧状況を確認してください。",
	},
	"disk": {
		"Disk space is running low. Free up space on the node’s drive.",
		"Мало места на диске. Освободите место на диске узла.",
		"Queda poco espacio. Libera espacio en el disco del nodo.",
		"Espace disque faible. Libérez de la place sur le disque du nœud.",
		"ノードのディスクの空き容量が不足しています。空き容量を確保してください。",
	},
	"battery": {
		"Battery low. Connect your computer to power.",
		"Низкий заряд батареи. Подключите компьютер к питанию.",
		"Batería baja. Conecta el equipo a la corriente.",
		"Batterie faible. Branchez l’ordinateur sur secteur.",
		"バッテリー残量が少なくなっています。電源を接続してください。",
	},
	"missed": {
		"Missed attestations increased. Check the baker and its connection.",
		"Выросло число пропущенных аттестаций. Проверьте бейкер и подключение к сети.",
		"Han aumentado las atestaciones perdidas. Comprueba el baker y su conexión.",
		"Le nombre d’attestations manquées a augmenté. Vérifiez le baker et sa connexion.",
		"アテステーションの欠落が増えました。ベーカーとネットワーク接続を確認してください。",
	},
	"payout": {
		"A payout batch is ready for review in the app. Confirm transfers only in Temple.",
		"Подготовлен пакет выплат. Сверьте его в приложении. Подтверждайте переводы только в Temple.",
		"Hay un lote de pagos para revisar en la aplicación. Confirma los envíos solo en Temple.",
		"Un lot de paiements est prêt à vérifier dans l’application. Confirmez les virements uniquement dans Temple.",
		"支払いの準備ができました。アプリで内容を確認し、送金は Temple でのみ承認してください。",
	},
	"recovered": {
		"Service restored. Check the latest status in the app.",
		"Работа служб восстановлена. Текущий статус доступен в приложении.",
		"Servicio restablecido. Consulta el estado actual en la aplicación.",
		"Service rétabli. Consultez l’état actuel dans l’application.",
		"サービスが復旧しました。アプリで現在の状態を確認できます。",
	},
	"changed": {
		"Recovery blocked because a safety check failed. Review the network, account and active key.",
		"Восстановление заблокировано после проверки безопасности. Сверьте сеть, адрес и активный ключ.",
		"La recuperación se ha bloqueado por seguridad. Comprueba la red, la cuenta y la clave activa.",
		"Reprise bloquée par un contrôle de sécurité. Vérifiez le réseau, le compte et la clé active.",
		"安全確認に失敗したため、復旧を停止しました。ネットワーク、アカウント、有効な鍵を確認してください。",
	},
	"blocked": {
		"Automatic recovery paused. Check the services and active key in the app.",
		"Автоматическое восстановление приостановлено. Проверьте службы и активный ключ в приложении.",
		"Recuperación automática en pausa. Comprueba los servicios y la clave activa en la aplicación.",
		"Reprise automatique suspendue. Vérifiez les services et la clé active dans l’application.",
		"自動復旧が一時停止しました。アプリでサービスと有効な鍵を確認してください。",
	},
	"exhausted": {
		"Recovery attempts exhausted. Open the app and check the log.",
		"Попытки восстановления исчерпаны. Откройте приложение и проверьте журнал.",
		"Se agotaron los intentos de recuperación. Abre la aplicación y revisa el registro.",
		"Échec des tentatives de reprise. Ouvrez l’application et consultez le journal.",
		"自動復旧の試行回数が上限に達しました。アプリでログを確認してください。",
	},
	"node": {
		"The local node stopped. Check recovery in the app.",
		"Локальный узел остановился. Проверьте состояние восстановления в приложении.",
		"El nodo local se ha detenido. Comprueba la recuperación en la aplicación.",
		"Le nœud local s’est arrêté. Vérifiez la reprise dans l’application.",
		"ローカルノードが停止しました。アプリで復旧状況を確認してください。",
	},
	"started": {
		"The baker has started.",
		"Бейкер запущен.",
		"El baker se ha iniciado.",
		"Le baker a démarré.",
		"ベーカーが起動しました。",
	},
}
