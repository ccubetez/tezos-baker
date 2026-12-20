package desktop

import "baker/internal/chain"

// На экране блокировки видны только сеть и тип события. Адреса, суммы,
// данные подписи и фрагменты журнала в системные уведомления не попадают.
var eventMessages = map[string]translation{
	"baked": {
		"Сеть подтвердила новый блок вашего бейкера.",
		"The network confirmed a new block from your baker.",
		"La red ha confirmado un nuevo bloque de tu baker.",
		"Le réseau a confirmé un nouveau bloc de votre baker.",
		"ベイカーが生成した新しいブロックがネットワークで確認されました。",
	},
	"rewards": {
		"Доступны данные о наградах за завершённый цикл.",
		"Reward data is available for a completed cycle.",
		"Ya puedes consultar las recompensas de un ciclo terminado.",
		"Les données sur les récompenses d’un cycle terminé sont disponibles.",
		"終了したサイクルの報酬データを確認できます。",
	},
	"delegator": {
		"У бейкера появился новый делегатор.",
		"Your baker has a new delegator.",
		"Tu baker tiene un nuevo delegador.",
		"Votre baker a un nouveau délégant.",
		"ベイカーに新しい委任者が加わりました。",
	},
	"vote": {
		"Открыто голосование по обновлению протокола.",
		"Voting is open on a protocol upgrade.",
		"Se ha abierto la votación sobre la actualización del protocolo.",
		"Le vote sur la mise à jour du protocole est ouvert.",
		"プロトコル更新の投票が始まりました。",
	},
	"missed": {
		"Бейкер пропустил аттестацию. Проверьте диагностику.",
		"Your baker missed an attestation. Check Diagnostics.",
		"Tu baker ha perdido una atestación. Revisa el diagnóstico.",
		"Votre baker a manqué une attestation. Consultez le diagnostic.",
		"ベイカーがアテステーションを逃しました。診断を確認してください。",
	},
	"stopped": {
		"Бейкер неожиданно остановился. Проверьте диагностику.",
		"Your baker stopped unexpectedly. Check Diagnostics.",
		"Tu baker se ha detenido de forma inesperada. Revisa el diagnóstico.",
		"Votre baker s’est arrêté de façon inattendue. Consultez le diagnostic.",
		"ベイカーが予期せず停止しました。診断を確認してください。",
	},
	"disk": {
		"На диске узла заканчивается место.",
		"Your node is running low on disk space.",
		"Queda poco espacio en el disco del nodo.",
		"Le disque du nœud manque d’espace libre.",
		"ノードのディスクの空き容量が少なくなっています。",
	},
	"octez": {
		"Проверьте совместимость Octez и доступные обновления.",
		"Check Octez compatibility and available updates.",
		"Comprueba la compatibilidad de Octez y las actualizaciones disponibles.",
		"Vérifiez la compatibilité d’Octez et les mises à jour disponibles.",
		"Octez の互換性と利用可能な更新を確認してください。",
	},
	"activation": {
		"Приближается активация нового протокола. Проверьте версию Octez.",
		"A new protocol will activate soon. Check your Octez version.",
		"Pronto se activará un nuevo protocolo. Comprueba tu versión de Octez.",
		"Un nouveau protocole sera bientôt activé. Vérifiez votre version d’Octez.",
		"新しいプロトコルがまもなく有効になります。Octez のバージョンを確認してください。",
	},
	"payout": {
		"Пора проверить выплаты делегаторам. Средства не отправлены.",
		"Time to review delegator payouts. No funds were sent.",
		"Es hora de revisar los pagos a los delegadores. No se han enviado fondos.",
		"Vérifiez les paiements aux délégants. Aucun fonds n’a été envoyé.",
		"委任者への支払いを確認する時刻です。送金は行われていません。",
	},
	"summary": {
		"Сводка за вчера доступна в приложении.",
		"Yesterday’s summary is ready in the app.",
		"El resumen de ayer está disponible en la aplicación.",
		"Le bilan d’hier est disponible dans l’application.",
		"昨日のまとめをアプリで確認できます。",
	},
	"test": {
		"Проверка прошла успешно. Системные уведомления работают.",
		"Test successful. Desktop notifications are working.",
		"Prueba correcta. Las notificaciones del sistema funcionan.",
		"Test réussi. Les notifications système fonctionnent.",
		"テストに成功しました。システム通知は正常に動作しています。",
	},
}

func eventNotificationText(lang, network, kind string) (string, string, error) {
	n := chain.Current()
	msg, ok := eventMessages[kind]
	if !ok || (network != n.Title && network != n.Name) {
		return "", "", notifyFailed
	}
	return "Tezos Baker · " + n.Title, msg[languageIndex(lang)], nil
}

// NotifyEvent отправляет только события, выбранные пользователем в приложении.
func NotifyEvent(lang, network, kind string) error {
	title, message, err := eventNotificationText(lang, network, kind)
	if err != nil {
		return err
	}
	return sendDesktopNotification(title, message)
}
