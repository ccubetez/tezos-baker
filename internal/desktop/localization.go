package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"baker/internal/chain"
)

// Only fixed strings are passed to the dialog process. Sensitive values still
// travel from that process directly to Octez over the anonymous pipe.
type translation [5]string

var language atomic.Uint32

func languageIndex(lang string) uint32 {
	switch lang {
	case "en":
		return 1
	case "es":
		return 2
	case "fr":
		return 3
	case "ja":
		return 4
	}
	return 0
}

func SetLanguage(lang string) { language.Store(languageIndex(lang)) }

// UpdateLanguage also updates the native menus of a running macOS window.
// GTK uses the system locale for its own menus.
func (w *Window) UpdateLanguage(lang string) {
	SetLanguage(lang)
	if runtime.GOOS != "darwin" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.child != nil {
		_, _ = io.WriteString(w.child.input, "lang "+strconv.Itoa(int(language.Load()))+"\n")
	}
}

var menuCopy = map[string]translation{
	"show":      {"Показать Tezos Baker", "Show Tezos Baker", "Mostrar Tezos Baker", "Afficher Tezos Baker", "Tezos Baker を表示"},
	"hide":      {"Скрыть окно", "Hide window", "Ocultar ventana", "Masquer la fenêtre", "ウインドウを隠す"},
	"close":     {"Закрыть окно", "Close window", "Cerrar ventana", "Fermer la fenêtre", "ウインドウを閉じる"},
	"edit":      {"Правка", "Edit", "Edición", "Édition", "編集"},
	"undo":      {"Отменить", "Undo", "Deshacer", "Annuler", "取り消す"},
	"cut":       {"Вырезать", "Cut", "Cortar", "Couper", "カット"},
	"copy":      {"Скопировать", "Copy", "Copiar", "Copier", "コピー"},
	"paste":     {"Вставить", "Paste", "Pegar", "Coller", "ペースト"},
	"selectAll": {"Выделить всё", "Select All", "Seleccionar todo", "Tout sélectionner", "すべてを選択"},
}

var dialogCopy = map[string]translation{
	"folder":   {"Выберите папку данных Tezos Baker", "Select the Tezos Baker data folder", "Elige la carpeta de datos de Tezos Baker", "Choisissez le dossier de données de Tezos Baker", "Tezos Baker のデータフォルダを選択"},
	"choose":   {"Выбрать", "Select", "Seleccionar", "Sélectionner", "選択"},
	"cancel":   {"Отмена", "Cancel", "Cancelar", "Annuler", "キャンセル"},
	"create":   {"Создать ключ", "Create key", "Crear clave", "Créer la clé", "鍵を作成"},
	"next":     {"Продолжить", "Continue", "Continuar", "Continuer", "続ける"},
	"signer":   {"Подписант", "Signer", "Firmante", "Service de signature", "署名サービス"},
	"start":    {"Запустить", "Start", "Iniciar", "Démarrer", "起動"},
	"new":      {"Новый ключ консенсуса", "New consensus key", "Nueva clave de consenso", "Nouvelle clé de consensus", "新しいコンセンサス鍵"},
	"first":    {"Новый пароль", "New password", "Nueva contraseña", "Nouveau mot de passe", "新しいパスワード"},
	"second":   {"Повторите пароль", "Confirm password", "Confirma la contraseña", "Confirmez le mot de passe", "パスワードを再入力"},
	"password": {"Пароль ключа консенсуса", "Consensus key password", "Contraseña de la clave de consenso", "Mot de passe de la clé de consensus", "コンセンサス鍵のパスワード"},
	"warning": {
		"Mainnet · Реальные средства. Используйте отдельный ключ.",
		"Mainnet uses real funds. Use a dedicated key.",
		"Mainnet usa fondos reales. Utiliza una clave exclusiva.",
		"Mainnet utilise des fonds réels. Utilisez une clé dédiée.",
		"Mainnet では実際の資産を扱います。専用の鍵を使ってください。",
	},
	"instructions": {
		"Придумайте отдельный пароль от 12 до 128 символов.\nСохраните его. Без пароля ключ нельзя разблокировать.\nПароль и фраза восстановления Temple здесь не нужны.",
		"Choose a separate password of 12 to 128 characters.\nKeep it safe. You need it to unlock this key.\nNever enter your Temple password or recovery phrase here.",
		"Crea una contraseña distinta de 12 a 128 caracteres.\nGuárdala para poder desbloquear la clave.\nNo introduzcas aquí la contraseña ni la frase de recuperación de Temple.",
		"Choisissez un mot de passe distinct de 12 à 128 caractères.\nConservez-le pour pouvoir déverrouiller la clé.\nNe saisissez ici ni le mot de passe ni la phrase de récupération de Temple.",
		"専用のパスワードを12～128文字で設定してください。\n鍵のロック解除に必要です。安全な場所に保管してください。\nTemple のパスワードや復元フレーズは入力しないでください。",
	},
	"again": {
		"Введите тот же пароль. Octez Signer сохранит зашифрованный ключ на этом Mac.",
		"Enter the same password. Octez Signer will store the encrypted key on this Mac.",
		"Repite la misma contraseña. Octez Signer guardará la clave cifrada en este Mac.",
		"Répétez le même mot de passe. Octez Signer enregistrera la clé chiffrée sur ce Mac.",
		"同じパスワードを入力してください。Octez Signer が暗号化した鍵をこの Mac に保存します。",
	},
	"length": {
		"Введите от 12 до 128 символов без переноса строки.",
		"Enter 12 to 128 characters without line breaks.",
		"Introduce entre 12 y 128 caracteres sin saltos de línea.",
		"Saisissez entre 12 et 128 caractères sans saut de ligne.",
		"改行なしで12～128文字を入力してください。",
	},
	"mismatch": {
		"Пароли не совпадают. Повторите ввод.",
		"Passwords do not match. Try again.",
		"Las contraseñas no coinciden. Vuelve a intentarlo.",
		"Les mots de passe diffèrent. Réessayez.",
		"パスワードが一致しません。もう一度入力してください。",
	},
	"unlock": {
		"Введите пароль локального ключа консенсуса.\nКлюч будет разблокирован на время работы подписанта.\nНе вводите пароль или фразу восстановления Temple.",
		"Enter the password for your local consensus key.\nIt will stay unlocked while the signer runs.\nNever enter your Temple password or recovery phrase here.",
		"Introduce la contraseña de la clave de consenso local.\nLa clave se desbloqueará mientras funcione el firmante.\nNo introduzcas la contraseña ni la frase de recuperación de Temple.",
		"Saisissez le mot de passe de la clé de consensus locale.\nLa clé reste déverrouillée tant que le service de signature fonctionne.\nNe saisissez ni le mot de passe ni la phrase de récupération de Temple.",
		"ローカルのコンセンサス鍵のパスワードを入力してください。\n署名サービスの稼働中は、鍵のロックが解除されたままになります。\nTemple のパスワードや復元フレーズは入力しないでください。",
	},
}

func menuText() string {
	data, _ := json.Marshal(menuCopy)
	return string(data)
}

func dialogText(network chain.Network, lang uint32) map[string]string {
	result := make(map[string]string, len(dialogCopy)+1)
	for key, text := range dialogCopy {
		result[key] = text[lang]
	}
	result["title"] = "Tezos Baker · " + network.Title
	result["folder"] += " · " + network.Title
	if network.Name == "mainnet" {
		for _, key := range []string{"instructions", "again", "unlock"} {
			result[key] = result["warning"] + "\n\n" + result[key]
		}
	} else {
		delete(result, "warning")
	}
	return result
}

func dialogArgs() string {
	data, _ := json.Marshal(dialogText(chain.Current(), language.Load()))
	return string(data)
}

var activated = translation{
	"Ключ консенсуса активен с цикла %s. Проверьте службы перед запуском бейкера.",
	"Your consensus key is active as of cycle %s. Check services before starting the baker.",
	"La clave de consenso está activa desde el ciclo %s. Revisa los servicios antes de iniciar el baker.",
	"La clé de consensus est active depuis le cycle %s. Vérifiez les services avant de lancer le baker.",
	"サイクル %s でコンセンサス鍵が有効になりました。ベイカーの起動前にサービスを確認してください。",
}

var notifyFailed = errors.New("Не удалось показать системное уведомление")

func notificationText(lang, network string, cycle int64) (string, string, error) {
	n := chain.Current()
	if (network != n.Title && network != n.Name) || cycle < 0 || cycle > 1<<31-1 {
		return "", "", notifyFailed
	}
	title := "Tezos Baker · " + n.Title
	message := strings.Replace(activated[languageIndex(lang)], "%s", strconv.FormatInt(cycle, 10), 1)
	return title, message, nil
}

// NotifyActivation is called only after opt-in and on-chain confirmation.
// Only the network name and cycle are included, even on a locked desktop.
func NotifyActivation(lang, network string, cycle int64) error {
	title, message, err := notificationText(lang, network, cycle)
	if err != nil {
		return err
	}
	return sendDesktopNotification(title, message)
}

func sendDesktopNotification(title, message string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := notificationCommand(ctx, runtime.GOOS, title, message)
	if cmd == nil || cmd.Run() != nil {
		return notifyFailed
	}
	return nil
}

func notificationCommand(ctx context.Context, system, title, message string) *exec.Cmd {
	switch system {
	case "darwin":
		return exec.CommandContext(ctx, "/usr/bin/osascript", "-e", `on run argv
display notification (item 2 of argv) with title (item 1 of argv)
end run`, title, message)
	case "linux":
		return exec.CommandContext(ctx, "/usr/bin/notify-send", "--app-name=Tezos Baker", "--", title, message)
	default:
		return nil
	}
}
