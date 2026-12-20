// Localize only application-owned messages. Preserve system and Octez diagnostics.
type Translations = readonly [en: string, es: string, fr: string, ja: string];
const copy: Record<string, Translations> = {
  "Данные голосования изменились. Обновите раздел «Голосования» и проверьте выбор заново": [
    "Voting data changed. Refresh Governance and review your choice again.",
    "Los datos de la votación han cambiado. Actualiza Gobernanza y revisa tu elección.",
    "Les données du vote ont changé. Actualisez la rubrique Gouvernance et vérifiez à nouveau votre choix.",
    "投票情報が変わりました。「ガバナンス」を更新し、選択内容をもう一度確認してください。",
  ],
  "Не удалось проверить журнал голосований. Отправка заблокирована": [
    "Couldn’t verify the voting history. Vote submission is blocked.",
    "No se pudo verificar el historial de votaciones. El envío de votos está bloqueado.",
    "Impossible de vérifier l’historique des votes. L’envoi de votes est bloqué.",
    "投票履歴を確認できないため、投票の送信を停止しています。",
  ],
  "Не удалось сверить операцию голосования с узлом. Голос не отправлен": [
    "Couldn’t verify the voting operation with the node. Your vote was not sent.",
    "No se pudo verificar la operación de voto con el nodo. No se envió tu voto.",
    "Impossible de vérifier l’opération de vote auprès du nœud. Votre vote n’a pas été envoyé.",
    "ノードで投票操作を検証できませんでした。投票は送信されていません。",
  ],
  "Подпись или предварительная проверка голоса не прошла. Голос не отправлен": [
    "The signature check or vote precheck failed. Your vote was not sent.",
    "Falló la verificación de la firma o la comprobación previa del voto. No se envió tu voto.",
    "La vérification de la signature ou le contrôle préalable du vote a échoué. Votre vote n’a pas été envoyé.",
    "署名の検証または投票の事前確認に失敗しました。投票は送信されていません。",
  ],
  "Узел не подтвердил отправку. Проверьте голос в разделе «Голосования» перед повторной попыткой": [
    "The node didn’t confirm submission. Check your vote under Governance before trying again.",
    "El nodo no confirmó el envío. Comprueba tu voto en Gobernanza antes de volver a intentarlo.",
    "Le nœud n’a pas confirmé l’envoi. Vérifiez votre vote dans la rubrique Gouvernance avant de réessayer.",
    "ノードから送信の確認がありません。再試行の前に「ガバナンス」で投票状況を確認してください。",
  ],
  "Сеанс голосования истёк. Откройте раздел «Голосования» ещё раз": [
    "Your voting session expired. Reopen Governance.",
    "La sesión de votación ha caducado. Vuelve a abrir Gobernanza.",
    "La session de vote a expiré. Rouvrez la rubrique Gouvernance.",
    "投票セッションの有効期限が切れました。「ガバナンス」をもう一度開いてください。",
  ],
  "Награды изменились или недоступны. Проверьте период и повторите экспорт": [
    "Reward data changed or is unavailable. Check the period and export again.",
    "Los datos han cambiado o no están disponibles. Revisa el periodo y repite la exportación.",
    "Les données ont changé ou sont indisponibles. Vérifiez la période et relancez l’export.",
    "報酬データが変更されたか、利用できません。期間を確認し、もう一度エクスポートしてください。",
  ],
  "Узел и службы должны быть одной версии. Откройте раздел «Обновления»": [
    "The node and services must use the same version. Open Updates.",
    "El nodo y los servicios deben usar la misma versión. Abre Actualizaciones.",
    "Le nœud et les services doivent utiliser la même version. Ouvrez Mises à jour.",
    "ノードとサービスのバージョンを揃えてください。更新画面を開いてください。",
  ],
  "Данные выплат изменились. Обновите раздел «Выплаты» и проверьте пакет заново": [
    "Payout information changed. Refresh Payouts and check the batch again.",
    "Los pagos han cambiado. Actualiza Pagos y revisa el lote.",
    "Les paiements ont changé. Actualisez les paiements et vérifiez le lot.",
    "支払い内容が変わりました。支払い画面を更新して一括送金の内容を再確認してください。",
  ],
  "Не удалось проверить журнал выплат. Восстановите папку профиля из резервной копии и перезапустите приложение": [
    "Could not verify the payout history. Restore the backed-up profile and restart.",
    "No se pudo verificar el historial de pagos. Restaura la copia del perfil y reinicia.",
    "Historique des paiements invérifiable. Restaurez le profil sauvegardé et redémarrez.",
    "支払い履歴を確認できません。プロファイルをバックアップから復元して再起動してください。",
  ],
  "Недостаточно свободных XTZ для пакета и сетевых комиссий": [
    "Insufficient liquid XTZ for this batch and network fees.",
    "Saldo líquido insuficiente para el lote y las comisiones de red.",
    "Solde disponible insuffisant pour le lot et les frais de réseau.",
    "送金額とネットワーク手数料を支払うための XTZ が不足しています。",
  ],
  "Проверьте сеть, адрес, комиссию, минимум и первый завершённый цикл": [
    "Check the network, address, fee, minimum and first completed cycle.",
    "Revisa la red, la dirección, la comisión, el mínimo y el primer ciclo completado.",
    "Vérifiez le réseau, l’adresse, la commission, le minimum et le premier cycle terminé.",
    "ネットワーク、アドレス、手数料、最低金額、最初の完了サイクルを確認してください。",
  ],
  "Сохранение отчёта отменено": [
    "Report export cancelled.",
    "Se canceló la exportación.",
    "Exportation annulée.",
    "エクスポートをキャンセルしました。",
  ],
  "Не удалось сохранить CSV. Проверьте права на запись в выбранную папку": [
    "Could not save CSV. Check write access to the selected folder.",
    "No se pudo guardar el CSV. Comprueba los permisos de la carpeta.",
    "Échec de l’enregistrement du CSV. Vérifiez les droits d’écriture dans le dossier.",
    "CSV を保存できません。フォルダへの書き込み権限を確認してください。",
  ],
  "Параметры стейкинга изменились или недоступны. Проверьте их в разделе «Бейкер» и откройте Temple заново": [
    "Staking settings changed or are unavailable. Check them in Baker and reopen Temple.",
    "Los ajustes de staking cambiaron o no están disponibles. Revísalos en Baker y vuelve a abrir Temple.",
    "Les paramètres de staking ont changé ou sont indisponibles. Vérifiez-les dans Baker et rouvrez Temple.",
    "ステーキング設定が変更されたか取得できません。ベイカー画面で確認してTempleを開き直してください。",
  ],
  "Проверьте адрес и укажите комиссию от 0 до 100% с точностью до двух знаков": [
    "Check the address and enter a fee from 0 to 100% with up to two decimal places.",
    "Comprueba la dirección e introduce una comisión del 0 al 100 % con dos decimales como máximo.",
    "Vérifiez l’adresse et indiquez une commission de 0 à 100 % avec deux décimales au maximum.",
    "アドレスを確認し、手数料を0～100%の範囲で小数点以下2桁まで入力してください。",
  ],
  "Сеанс завершён. Откройте приложение снова.": [
    "Your session ended. Reopen the app.",
    "La sesión ha finalizado. Vuelve a abrir la aplicación.",
    "La session est terminée. Rouvrez l’application.",
    "セッションが終了しました。アプリを開き直してください。",
  ],
  "Команда недоступна": [
    "Command unavailable",
    "Comando no disponible",
    "Commande indisponible",
    "コマンドを利用できません",
  ],
  "RPC не нашёл запись": [
    "RPC record not found",
    "Registro RPC no encontrado",
    "Entrée RPC introuvable",
    "RPC に記録がありません",
  ],
  "Локальная нода не подтвердила сеть @": [
    "Local node could not verify @",
    "El nodo local no pudo verificar @",
    "Le nœud local n’a pas pu vérifier @",
    "ローカルノードが @ を確認できません",
  ],
  "Локальный RPC недоступен": [
    "Local RPC unavailable",
    "RPC local no disponible",
    "RPC local indisponible",
    "ローカル RPC を利用できません",
  ],
  "Ошибка локального RPC (HTTP %d)": [
    "Local RPC error (HTTP $1)",
    "Error de RPC local (HTTP $1)",
    "Erreur RPC locale (HTTP $1)",
    "ローカル RPC エラー（HTTP $1）",
  ],
  "Неполный ответ локального RPC": [
    "Incomplete local RPC response",
    "Respuesta incompleta del RPC local",
    "Réponse RPC locale incomplète",
    "ローカル RPC の応答が不完全です",
  ],
  "Укажите публичный адрес Tezos формата tz1–tz4": [
    "Enter a public Tezos address (tz1–tz4)",
    "Introduce una dirección pública de Tezos (tz1–tz4)",
    "Saisissez une adresse publique Tezos (tz1–tz4)",
    "Tezos 公開アドレス（tz1～tz4）を入力してください",
  ],
  "Некорректный порт RPC": [
    "Invalid RPC port",
    "Puerto RPC no válido",
    "Port RPC invalide",
    "RPC ポートが無効です",
  ],
  "Недопустимый порт RPC": [
    "Invalid RPC port",
    "Puerto RPC no válido",
    "Port RPC invalide",
    "RPC ポートが無効です",
  ],
  "Узел ещё не вернул корректный блок @": [
    "Waiting for a valid @ block",
    "Esperando un bloque válido de @",
    "En attente d’un bloc valide sur @",
    "@ の有効なブロックを待っています",
  ],
  "Адрес не найден. Проверьте сеть и получите тестовые XTZ в кране Shadownet.":
    [
      "Address not found. Check the network and request test XTZ from the Shadownet faucet.",
      "No se encontró la dirección. Comprueba la red y solicita XTZ de prueba en el faucet de Shadownet.",
      "Adresse introuvable. Vérifiez le réseau et demandez des XTZ de test au robinet Shadownet.",
      "アドレスが見つかりません。ネットワークを確認し、Shadownet のフォーセットでテスト用 XTZ を取得してください。",
    ],
  "Узел вернул неполные данные адреса": [
    "Incomplete account data from the node",
    "Datos de cuenta incompletos del nodo",
    "Données du compte incomplètes",
    "ノードからのアカウント情報が不完全です",
  ],
  "Получите тестовые XTZ в кране Shadownet.": [
    "Request test XTZ from the Shadownet faucet.",
    "Solicita XTZ de prueba en el faucet de Shadownet.",
    "Demandez des XTZ de test au robinet Shadownet.",
    "Shadownet のフォーセットでテスト用 XTZ を取得してください。",
  ],
  "Адрес делегирован другому бейкеру. Проверьте существующий стейк перед регистрацией.":
    [
      "Already delegated to another baker. Check the stake before registering.",
      "Ya delegas en otro baker. Revisa el stake antes de registrarte.",
      "Déjà délégué à un autre baker. Vérifiez la mise avant l’inscription.",
      "別のベイカーに委任中です。登録前にステークを確認してください。",
    ],
  "Адрес не зарегистрирован как делегат. Для регистрации нужен кошелёк @.": [
    "Register this address as a delegate with your @ wallet.",
    "Registra esta dirección como delegado con tu cartera de @.",
    "Inscrivez cette adresse comme délégué avec votre portefeuille @.",
    "@ のウォレットでこのアドレスをデリゲートとして登録してください。",
  ],
  "%d из %d слотов за цикл": [
    "$1 of $2 slots this cycle",
    "$1 de $2 slots este ciclo",
    "$1 créneaux sur $2 ce cycle",
    "今サイクルのスロット $1 / $2",
  ],
  "Недостаточно данных протокола для проверки допуска.": [
    "Insufficient protocol data to check eligibility.",
    "Faltan datos del protocolo para verificar los requisitos.",
    "Données du protocole insuffisantes pour vérifier l’éligibilité.",
    "参加条件の確認に必要なプロトコル情報が不足しています。",
  ],
  "Делегат неактивен. Проверьте возможность повторной регистрации.": [
    "Inactive delegate. Check whether you can register again.",
    "Delegado inactivo. Comprueba si puedes volver a registrarte.",
    "Délégué inactif. Vérifiez si vous pouvez vous réinscrire.",
    "デリゲートが無効です。再登録できるか確認してください。",
  ],
  "Участие делегата временно ограничено протоколом.": [
    "Protocol temporarily restricts participation.",
    "El protocolo limita temporalmente la participación.",
    "Participation temporairement limitée par le protocole.",
    "プロトコルにより参加が一時制限されています。",
  ],
  "Собственный стейк ниже минимального. Оставьте свободные XTZ на комиссии.": [
    "Own stake below minimum. Keep some XTZ free for fees.",
    "Stake propio inferior al mínimo. Reserva XTZ para las comisiones.",
    "Mise personnelle insuffisante. Gardez des XTZ disponibles pour les frais.",
    "自己ステークが最低額未満です。手数料用の XTZ を残してください。",
  ],
  "Вес для распределения заданий ниже порога сети.": [
    "Baking power below the network threshold.",
    "Potencia de baking inferior al umbral de la red.",
    "Puissance de baking inférieure au seuil du réseau.",
    "ベイキングパワーがネットワークの基準未満です。",
  ],
  "Не удалось проверить рабочий ключ.": [
    "Unable to verify the active key.",
    "No se pudo verificar la clave activa.",
    "Impossible de vérifier la clé active.",
    "有効な鍵を確認できません。",
  ],
  "Для участия в DAL с рабочим ключом tz4 нужен дополнительный активный ключ tz4.":
    [
      "DAL requires a second active tz4 key when using tz4.",
      "DAL requiere una segunda clave tz4 activa si utilizas tz4.",
      "Avec tz4, le DAL nécessite une seconde clé tz4 active.",
      "tz4 を使う場合、DAL には有効な tz4 鍵がもう一つ必要です。",
    ],
  "Для DAL нужен второй активный ключ tz4": [
    "DAL requires a second active tz4 key when using tz4.",
    "DAL requiere una segunda clave tz4 activa si utilizas tz4.",
    "Avec tz4, le DAL nécessite une seconde clé tz4 active.",
    "tz4 を使う場合、DAL には有効な tz4 鍵がもう一つ必要です。",
  ],
  "Адрес соответствует порогам сети. Это не подтверждает работу подписанта.": [
    "Network thresholds met. The signer needs separate verification.",
    "Se cumplen los umbrales de la red. Falta verificar el firmante por separado.",
    "Seuils atteints. Le service de signature se vérifie séparément.",
    "ネットワークの条件を満たしています。署名サービスは別途確認します。",
  ],
  "Проверка адреса прервана. Обновите данные узла": [
    "Address check interrupted. Refresh node data.",
    "Se interrumpió la verificación de la dirección. Actualiza el nodo.",
    "Vérification de l’adresse interrompue. Actualisez les données du nœud.",
    "アドレスの確認が中断されました。ノード情報を更新してください。",
  ],
  "Данные операции устарели. Обновите состояние @ и заново подготовьте назначение ключа":
    [
      "Operation expired. Refresh @ and prepare the key change again.",
      "La operación caducó. Actualiza @ y prepara de nuevo el cambio de clave.",
      "Opération expirée. Actualisez @ et préparez à nouveau le changement de clé.",
      "操作が期限切れです。@ を更新し、鍵の変更を再度準備してください。",
    ],
  "Для назначения ключа нужен адрес делегата tz1 и локальный RPC": [
    "A tz1 delegate and local RPC are required.",
    "Se requieren un delegado tz1 y RPC local.",
    "Un délégué tz1 et un RPC local sont requis.",
    "tz1 デリゲートとローカル RPC が必要です。",
  ],
  "Назначение ключа поддерживается только в @ с протоколом Ushuaia (026)": [
    "Key assignment requires Ushuaia (026) on @.",
    "La asignación de claves requiere Ushuaia (026) en @.",
    "L’attribution de clé nécessite Ushuaia (026) sur @.",
    "@ での鍵の設定には Ushuaia（026）が必要です。",
  ],
  "Узел не подтвердил открытый ключ аккаунта Temple. Проверьте регистрацию делегата":
    [
      "Temple public key not verified. Check delegate registration.",
      "Clave pública de Temple sin verificar. Comprueba el registro del delegado.",
      "Clé publique Temple non vérifiée. Vérifiez l’inscription du délégué.",
      "Temple の公開鍵を確認できません。デリゲート登録を確認してください。",
    ],
  "Проверьте отдельный локальный ключ консенсуса Ed25519": [
    "Check the separate local Ed25519 consensus key.",
    "Comprueba la clave de consenso Ed25519 local independiente.",
    "Vérifiez la clé de consensus locale Ed25519 distincte.",
    "専用のローカル Ed25519 コンセンサス鍵を確認してください。",
  ],
  "Байты операции не удалось подтвердить через Octez. Подписание заблокировано":
    [
      "Octez could not verify operation bytes. Signing blocked.",
      "Octez no pudo verificar los bytes de la operación. Firma bloqueada.",
      "Octez n’a pas pu vérifier les octets de l’opération. Signature bloquée.",
      "Octez が操作のバイト列を検証できません。署名をブロックしました。",
    ],
  "Пробная проверка назначения ключа в Octez не прошла. Проверьте аккаунт и доступный баланс @":
    [
      "Key simulation failed. Check your account and available @ balance.",
      "Falló la simulación. Comprueba la cuenta y el saldo disponible en @.",
      "Échec de la simulation. Vérifiez le compte et le solde disponible sur @.",
      "鍵のシミュレーション失敗。@ のアカウントと利用可能残高を確認してください。",
    ],
  "Не удалось подготовить запрос к Octez": [
    "Invalid Octez request",
    "Solicitud de Octez no válida",
    "Requête Octez invalide",
    "Octez リクエストが無効です",
  ],
  "Неверный запрос к Octez": [
    "Invalid Octez request",
    "Solicitud de Octez no válida",
    "Requête Octez invalide",
    "Octez リクエストが無効です",
  ],
  "Локальный узел не подтвердил операцию": [
    "Local node did not confirm the operation",
    "El nodo local no confirmó la operación",
    "Le nœud local n’a pas confirmé l’opération",
    "ローカルノードによる操作の確認がありません",
  ],
  "Не удалось проверить существующую папку shadownet-signer. Файлы сохранены. Проверьте права доступа и профиль подписанта перед повторным запуском.":
    [
      "Signer folder not verified. Files preserved. Check profile permissions before restarting.",
      "No se pudo verificar la carpeta del firmante. Se conservaron los archivos. Revisa los permisos antes de reiniciar.",
      "Dossier du service de signature non vérifié. Fichiers conservés. Vérifiez les droits avant de redémarrer.",
      "署名用フォルダを検証できません。ファイルは保持されています。再起動前に権限を確認してください。",
    ],
  "Установите компонент octez-dal-node из той же версии Octez": [
    "Install octez-dal-node from the same Octez release",
    "Instala octez-dal-node de la misma versión de Octez",
    "Installez octez-dal-node de la même version d’Octez",
    "同一バージョンの octez-dal-node をインストールしてください",
  ],
  "Проверьте параметры локального узла DAL": [
    "Check local DAL settings",
    "Revisa la configuración local de DAL",
    "Vérifiez les paramètres DAL locaux",
    "ローカルの DAL 設定を確認してください",
  ],
  "Не удалось открыть локальный порт RPC %d. Проверьте, не запущена ли другая копия DAL":
    [
      "RPC port $1 unavailable. Check for another DAL instance.",
      "Puerto RPC $1 no disponible. Comprueba si ya se ejecuta DAL.",
      "Port RPC $1 indisponible. Vérifiez si un autre DAL fonctionne.",
      "RPC ポート $1 を利用できません。別の DAL が稼働していないか確認してください。",
    ],
  "Локальный порт RPC %d занят. Проверьте, не запущена ли другая копия DAL": [
    "RPC port $1 busy. Check for another DAL instance",
    "Puerto RPC $1 ocupado. Comprueba si DAL ya está activo",
    "Port RPC $1 occupé. Vérifiez les autres instances DAL",
    "RPC ポート $1 は使用中です。別の DAL を確認してください",
  ],
  "Для DAL нужна доступная папка данных с правами только для владельца": [
    "DAL needs an owner-only data folder",
    "DAL requiere una carpeta privada del propietario",
    "DAL requiert un dossier accessible au propriétaire seul",
    "所有者のみが使える DAL データフォルダが必要です",
  ],
  "Не удалось открыть каталог DAL": [
    "Cannot open the DAL folder",
    "No se puede abrir la carpeta de DAL",
    "Impossible d’ouvrir le dossier DAL",
    "DAL フォルダを開けません",
  ],
  "Не удалось подготовить профиль DAL": [
    "Cannot prepare the DAL profile",
    "No se puede preparar el perfil de DAL",
    "Impossible de préparer le profil DAL",
    "DAL プロファイルを準備できません",
  ],
  "Не удалось сохранить профиль DAL": [
    "Cannot save the DAL profile",
    "No se puede guardar el perfil de DAL",
    "Impossible d’enregistrer le profil DAL",
    "DAL プロファイルを保存できません",
  ],
  "Ссылки на внешние данные в каталоге DAL не разрешены": [
    "External links in the DAL folder are forbidden",
    "No se permiten enlaces externos en la carpeta DAL",
    "Liens externes interdits dans le dossier DAL",
    "DAL フォルダの外部リンクは使えません",
  ],
  "Не удалось проверить профиль DAL": [
    "Cannot verify the DAL profile",
    "No se puede verificar el perfil de DAL",
    "Impossible de vérifier le profil DAL",
    "DAL プロファイルを検証できません",
  ],
  "Этот каталог относится к другому профилю DAL": [
    "Folder belongs to another DAL profile",
    "La carpeta pertenece a otro perfil DAL",
    "Ce dossier appartient à un autre profil DAL",
    "別の DAL プロファイルのフォルダです",
  ],
  "Порт 11732 занят. Пробуем подключиться через 11734": [
    "Port 11732 busy. Trying 11734",
    "Puerto 11732 ocupado. Probando 11734",
    "Port 11732 occupé. Essai sur 11734",
    "ポート 11732 は使用中です。11734 を試します",
  ],
  "Запускаем процесс DAL": [
    "Starting DAL",
    "Iniciando DAL",
    "Démarrage du DAL",
    "DAL を起動中",
  ],
  "Некорректный адрес DAL": [
    "Invalid DAL address",
    "Dirección DAL no válida",
    "Adresse DAL invalide",
    "DAL アドレスが無効です",
  ],
  "Узел DAL не вернул список подключений": [
    "Missing DAL peer list",
    "Falta la lista de conexiones DAL",
    "Liste des connexions DAL absente",
    "DAL 接続一覧がありません",
  ],
  "Неизвестный ответ узла DAL": [
    "Unknown DAL response",
    "Respuesta DAL desconocida",
    "Réponse DAL inconnue",
    "DAL の応答が不明です",
  ],
  "DAL не смог занять порт P2P": [
    "Cannot bind DAL P2P port",
    "No se puede abrir el puerto P2P de DAL",
    "Impossible d’ouvrir le port P2P du DAL",
    "DAL の P2P ポートを開けません",
  ],
  "Проверяем связь с узлом Tezos": [
    "Checking Tezos node connection",
    "Comprobando la conexión al nodo Tezos",
    "Vérification de la connexion au nœud Tezos",
    "Tezos ノードへの接続を確認中",
  ],
  "настройки прочитаны": [
    "settings loaded",
    "configuración cargada",
    "paramètres chargés",
    "設定読込済み",
  ],
  "Получаем параметры сети": [
    "Fetching network settings",
    "Obteniendo parámetros de red",
    "Lecture des paramètres du réseau",
    "ネットワーク設定を取得中",
  ],
  "связь с узлом Tezos установлена": [
    "connected to Tezos node",
    "conexión al nodo Tezos establecida",
    "connexion au nœud Tezos établie",
    "Tezos ノードに接続済み",
  ],
  "Создаём сетевой идентификатор DAL. Это может занять несколько минут": [
    "Creating a DAL identity. This can take a few minutes.",
    "Creando la identidad DAL. Puede tardar unos minutos.",
    "Création de l’identité DAL. Comptez quelques minutes.",
    "DAL ID を作成中。数分かかることがあります。",
  ],
  "создание идентификатора": [
    "creating identity",
    "creando identidad",
    "création de l’identité",
    "ID 作成中",
  ],
  "Проверяем протокол сети": [
    "Checking network protocol",
    "Verificando el protocolo de red",
    "Vérification du protocole réseau",
    "ネットワークプロトコルを確認中",
  ],
  "проверка протокола": [
    "checking protocol",
    "verificando protocolo",
    "vérification du protocole",
    "プロトコル確認中",
  ],
  "Открываем хранилище DAL": [
    "Opening DAL storage",
    "Abriendo almacén DAL",
    "Ouverture du stockage DAL",
    "DAL ストレージを開いています",
  ],
  "загрузка профиля": [
    "loading profile",
    "cargando perfil",
    "chargement du profil",
    "プロファイル読込中",
  ],
  "Проверяем параметры блоков": [
    "Checking block parameters",
    "Verificando parámetros de bloque",
    "Vérification des paramètres de bloc",
    "ブロック設定を確認中",
  ],
  "хранилище открыто": [
    "storage open",
    "almacén abierto",
    "stockage ouvert",
    "ストレージ接続済み",
  ],
  "Подключаемся к сети DAL": [
    "Connecting to DAL",
    "Conectando a DAL",
    "Connexion au DAL",
    "DAL に接続中",
  ],
  "локальный RPC запущен": [
    "local RPC started",
    "RPC local iniciado",
    "RPC local démarré",
    "ローカル RPC 起動済み",
  ],
  "Ожидаем подключения к другим узлам DAL": [
    "Waiting for DAL peers",
    "Esperando conexiones DAL",
    "En attente de pairs DAL",
    "DAL ピアを待っています",
  ],
  "служба запущена": [
    "service started",
    "servicio iniciado",
    "service démarré",
    "サービス起動済み",
  ],
  "DNS не вернул адреса узлов DAL. Проверьте подключение к интернету и настройки DNS":
    [
      "Missing DAL peers. Check internet and DNS settings.",
      "Faltan conexiones DAL. Comprueba internet y DNS.",
      "Pairs DAL introuvables. Vérifiez Internet et le DNS.",
      "DAL ピアが見つかりません。ネット接続と DNS を確認してください。",
    ],
  "Ждём адреса узлов DAL. Проверьте DNS и подключение к интернету": [
    "Missing DAL peers. Check internet and DNS settings.",
    "Faltan conexiones DAL. Comprueba internet y DNS.",
    "Pairs DAL introuvables. Vérifiez Internet et le DNS.",
    "DAL ピアが見つかりません。ネット接続と DNS を確認してください。",
  ],
  "код %d": ["code $1", "código $1", "code $1", "コード $1"],
  "сигнал %d": ["signal $1", "señal $1", "signal $1", "シグナル $1"],
  "Система запретила запуск octez-dal-node. Проверьте права на запуск и доступ к папке DAL":
    [
      "Check execute permissions and DAL folder access.",
      "Comprueba permisos de ejecución y acceso a la carpeta DAL.",
      "Vérifiez les droits d’exécution et l’accès au dossier DAL.",
      "実行権限と DAL フォルダへのアクセス権を確認してください。",
    ],
  "Файл octez-dal-node не подходит для этой системы. Проверьте версию и архитектуру Octez":
    [
      "Check the DAL version and system architecture.",
      "Comprueba la versión de DAL y la arquitectura del sistema.",
      "Vérifiez la version DAL et l’architecture du système.",
      "DAL のバージョンとシステム構成を確認してください。",
    ],
  "Не удалось запустить octez-dal-node. Проверьте установку служб бейкера и доступ к папке DAL":
    [
      "Cannot start DAL. Check installation and folder access.",
      "No se pudo iniciar DAL. Revisa la instalación y los permisos.",
      "Échec du lancement du DAL. Vérifiez l’installation et les droits.",
      "DAL 起動失敗。インストールと権限を確認してください。",
    ],
  "запуск процесса": [
    "starting process",
    "iniciando proceso",
    "lancement du processus",
    "プロセス起動中",
  ],
  "Причина не распознана. Откройте журнал и проверьте последний этап запуска": [
    "Unknown cause. Check the last step in the log.",
    "Causa desconocida. Revisa el último paso del registro.",
    "Cause inconnue. Vérifiez la dernière étape dans le journal.",
    "原因不明。ログで最後の手順を確認してください。",
  ],
  "%w %d (%s). Проверьте, работает ли другой узел DAL": [
    "$1 $2 ($3). Check for another DAL instance.",
    "$1 $2 ($3). Comprueba si ya se ejecuta DAL.",
    "$1 $2 ($3). Vérifiez si un autre DAL fonctionne.",
    "$1 $2（$3）。別の DAL が稼働していないか確認してください。",
  ],
  "Не удалось открыть слушающий порт. Проверьте, не запущена ли вторая копия DAL":
    [
      "Port unavailable. Check for another DAL instance.",
      "Puerto no disponible. Comprueba si ya se ejecuta DAL.",
      "Port indisponible. Vérifiez si un autre DAL fonctionne.",
      "ポートを利用できません。別の DAL が稼働していないか確認してください。",
    ],
  "Не загружается системная библиотека Octez. Проверьте зависимости в разделе «Компьютер»":
    [
      "Octez library missing. Check dependencies under Computer.",
      "Falta una biblioteca de Octez. Revisa las dependencias en Equipo.",
      "Bibliothèque Octez absente. Vérifiez les dépendances dans Ordinateur.",
      "Octez ライブラリがありません。「コンピュータ」で依存関係を確認してください。",
    ],
  "Папка DAL занята другим процессом. Дождитесь его остановки. Не удаляйте файлы блокировки":
    [
      "DAL folder in use. Wait for the process to stop. Keep the lock files.",
      "Carpeta DAL en uso. Espera a que termine el proceso. Conserva los bloqueos.",
      "Dossier DAL occupé. Attendez l’arrêt du processus. Conservez les fichiers de verrouillage.",
      "DAL フォルダを使用中です。停止を待ち、ロックファイルを残してください。",
    ],
  "На диске с данными DAL закончилось место. Освободите место и повторите запуск":
    [
      "Free space on the DAL drive and retry.",
      "Libera espacio en el disco de DAL y reintenta.",
      "Libérez de l’espace sur le disque DAL et réessayez.",
      "DAL ディスクに空きを確保して再試行してください。",
    ],
  "Нет прав на запись. Проверьте доступ приложения к папке данных DAL": [
    "Check write access to the DAL folder.",
    "Comprueba los permisos de escritura en la carpeta DAL.",
    "Vérifiez les droits d’écriture dans le dossier DAL.",
    "DAL フォルダの書込権限を確認してください。",
  ],
  "Система исчерпала лимит открытых файлов. Закройте лишние приложения и повторите запуск":
    [
      "Too many open files. Close other apps and retry.",
      "Demasiados archivos abiertos. Cierra otras apps y reintenta.",
      "Trop de fichiers ouverts. Fermez d’autres apps et réessayez.",
      "ファイルを開きすぎています。他のアプリを閉じて再試行してください。",
    ],
  "Путь к папке DAL слишком длинный": [
    "DAL folder path too long",
    "Ruta de DAL demasiado larga",
    "Chemin du dossier DAL trop long",
    "DAL フォルダのパスが長すぎます",
  ],
  "Узел Tezos хранит недостаточно истории для DAL. Проверьте режим хранения узла":
    [
      "Insufficient node history for DAL. Check storage mode.",
      "Historial insuficiente para DAL. Revisa el modo de almacenamiento.",
      "Historique insuffisant pour le DAL. Vérifiez le mode de stockage.",
      "DAL に必要な履歴が不足しています。保存モードを確認してください。",
    ],
  "Профиль DAL относится к другой сети. Проверьте выбранную папку @": [
    "DAL profile on another network. Check the @ folder.",
    "Perfil DAL de otra red. Comprueba la carpeta de @.",
    "Le profil DAL correspond à un autre réseau. Vérifiez le dossier @.",
    "DAL プロファイルのネットワークが異なります。@ フォルダを確認してください。",
  ],
  "Не удалось прочитать настройки DAL. Проверьте config.json в папке DAL": [
    "Cannot read DAL settings. Check config.json.",
    "No se lee la configuración DAL. Revisa config.json.",
    "Paramètres DAL illisibles. Vérifiez config.json.",
    "DAL 設定を読めません。config.json を確認してください。",
  ],
  "Ошибка базы данных DAL. Проверьте доступ к диску и свободное место. Сохраните текущую папку":
    [
      "DAL database error. Check disk and free space. Keep the current folder.",
      "Error de base de datos DAL. Comprueba el disco y el espacio libre. Conserva la carpeta actual.",
      "Erreur de base DAL. Vérifiez le disque et l’espace libre. Conservez le dossier actuel.",
      "DAL データベースエラー。ディスクと空き容量を確認し、現在のフォルダを残してください。",
    ],
  "Установленная версия DAL не поддерживает параметры запуска. Проверьте, что узел и DAL используют Octez 26":
    [
      "Incompatible flags. Use Octez 26 for both nodes.",
      "Opciones incompatibles. Usa Octez 26 en ambos nodos.",
      "Options incompatibles. Utilisez Octez 26 pour les deux nœuds.",
      "オプション非対応。両方のノードで Octez 26 を使ってください。",
    ],
  "Не найден файл или каталог DAL. Проверьте, доступен ли диск с данными": [
    "DAL files missing. Check that the data drive is available.",
    "Faltan archivos DAL. Comprueba el disco de datos.",
    "Fichiers DAL absents. Vérifiez le disque de données.",
    "DAL ファイルがありません。データ用ディスクを確認してください。",
  ],
  "Не удалось прочитать сетевой идентификатор DAL. Проверьте доступ к файлу identity.json":
    [
      "Cannot read DAL identity. Check identity.json.",
      "No se lee la identidad DAL. Revisa identity.json.",
      "Identité DAL illisible. Vérifiez identity.json.",
      "DAL ID を読めません。identity.json を確認してください。",
    ],
  "Сбой подключения к узлу Tezos. Проверьте его синхронизацию и повторите запуск":
    [
      "Tezos node unreachable. Check sync and retry.",
      "Nodo Tezos inaccesible. Comprueba la sincronización y reintenta.",
      "Nœud Tezos inaccessible. Vérifiez la synchronisation et réessayez.",
      "Tezos ノードに接続できません。同期を確認して再試行してください。",
    ],
  "Недостаточно памяти. Освободите память и повторите запуск": [
    "Out of memory. Free memory and retry.",
    "Memoria insuficiente. Libera memoria y reintenta.",
    "Mémoire insuffisante. Libérez de la mémoire et réessayez.",
    "メモリ不足。メモリを確保して再試行してください。",
  ],
  "DAL остановлен (%s, %s). %s": [
    "DAL stopped ($1, $2). $3",
    "DAL detenido ($1, $2). $3",
    "DAL arrêté ($1, $2). $3",
    "DAL 停止（$1、$2）。$3",
  ],
  "Не удалось прочитать подпись Temple. Операция не отправлена": [
    "Cannot read Temple signature. Nothing sent.",
    "Firma de Temple ilegible. No se envió nada.",
    "Signature Temple illisible. Aucun envoi.",
    "Temple の署名を読めません。未送信です。",
  ],
  "Подпись Temple не соответствует делегату и выбранному ключу. Операция не отправлена":
    [
      "Signature does not match the delegate and key. Nothing sent.",
      "La firma no coincide con el delegado y la clave. No se envió nada.",
      "La signature ne correspond pas au délégué et à la clé. Aucun envoi.",
      "署名がデリゲートと鍵に一致しません。未送信です。",
    ],
  "Предварительная проверка подписи в Octez не прошла. Операция не отправлена. Обновите состояние делегата":
    [
      "Octez signature check failed. Nothing sent. Refresh delegate data.",
      "Falló la verificación de firma en Octez. No se envió nada. Actualiza el delegado.",
      "Échec de vérification de signature Octez. Aucun envoi. Actualisez le délégué.",
      "Octez 署名検証失敗。未送信です。デリゲート情報を更新してください。",
    ],
  "Узел не подтвердил хеш. До проверки в @ не повторяйте операцию": [
    "Hash not confirmed. Check @ before retrying.",
    "Hash sin confirmar. Comprueba @ antes de reintentar.",
    "Empreinte non confirmée. Vérifiez @ avant de réessayer.",
    "ハッシュ未確認。再試行前に @ を確認してください。",
  ],
  "%s · блок %d": [
    "$1 · block $2",
    "$1 · bloque $2",
    "$1 · bloc $2",
    "$1 · ブロック $2",
  ],
  "около %s": ["around $1", "aprox. $1", "vers $1", "$1 頃"],
  "Создание блока": [
    "Baking",
    "Creación del bloque",
    "Création de bloc",
    "ブロック作成",
  ],
  "Резерв, раунд %d": [
    "Backup, round $1",
    "Reserva, ronda $1",
    "Réserve, tour $1",
    "予備、ラウンド $1",
  ],
  Аттестация: ["Attestation", "Atestación", "Attestation", "アテステーション"],
  "В ближайших %d блоках заданий не найдено (бейкинг до раунда 2).": [
    "No duties in the next $1 blocks (baking through round 2).",
    "Sin tareas en los próximos $1 bloques (baking hasta la ronda 2).",
    "Aucune tâche sur les $1 prochains blocs (baking jusqu’au tour 2).",
    "次の $1 ブロックに割当なし（ベイキングはラウンド 2 まで）。",
  ],
  "Аттестация уровня %d включена в блок %d": [
    "Attestation at level $1 included in block $2",
    "Atestación del nivel $1 incluida en el bloque $2",
    "Attestation du niveau $1 incluse dans le bloc $2",
    "レベル $1 のアテステーションをブロック $2 に収録",
  ],
  "Узел вернул неполные данные делегата или сети. Обновите состояние @": [
    "Incomplete data. Refresh @.",
    "Datos incompletos. Actualiza @.",
    "Données incomplètes. Actualisez @.",
    "情報が不足しています。@ を更新してください。",
  ],
  "Проверьте адрес делегата и порт локального RPC": [
    "Check delegate address and local RPC port",
    "Revisa la dirección del delegado y el puerto RPC",
    "Vérifiez l’adresse du délégué et le port RPC",
    "デリゲートのアドレスと RPC ポートを確認してください",
  ],
  "Выберите в Temple адрес, зарегистрированный как делегат @": [
    "Select a registered @ delegate in Temple",
    "Selecciona en Temple un delegado registrado en @",
    "Choisissez un délégué inscrit sur @ dans Temple",
    "Temple で @ に登録済みのデリゲートを選択してください",
  ],
  "Участие делегата в @ приостановлено": [
    "Delegate suspended on @",
    "Delegado suspendido en @",
    "Délégué suspendu sur @",
    "@ のデリゲートが停止中です",
  ],
  "Неизвестная сеть Tezos": [
    "Unknown Tezos network",
    "Red Tezos desconocida",
    "Réseau Tezos inconnu",
    "不明な Tezos ネットワークです",
  ],
  "Смена сети требует перезапуска приложения": [
    "Restart required to switch networks",
    "Reinicia para cambiar de red",
    "Redémarrage requis pour changer de réseau",
    "切り替えには再起動が必要です",
  ],
  "Проверьте сохранённые настройки профиля": [
    "Check saved profile settings",
    "Revisa el perfil guardado",
    "Vérifiez le profil enregistré",
    "保存したプロファイルを確認してください",
  ],
  "[Профиль]": ["[Profile]", "[Perfil]", "[Profil]", "[プロファイル]"],
  "Сохранение настроек: %w": [
    "Saving settings failed. $1",
    "Error al guardar. $1",
    "Échec de l’enregistrement. $1",
    "設定の保存に失敗しました。$1",
  ],
  "Отключено питание. Проверьте заряд батареи.": [
    "Power disconnected. Check battery level.",
    "Sin corriente. Comprueba la batería.",
    "Alimentation débranchée. Vérifiez la batterie.",
    "電源が外れました。バッテリーを確認してください。",
  ],
  "Низкий заряд. Подключите питание.": [
    "Low battery. Connect power.",
    "Batería baja. Conecta el cargador.",
    "Batterie faible. Branchez le chargeur.",
    "バッテリー残量が少なくなっています。電源を接続してください。",
  ],
  "На диске осталось меньше 2 ГиБ. Освободите место.": [
    "Less than 2 GiB free. Free up space.",
    "Quedan menos de 2 GiB. Libera espacio.",
    "Moins de 2 Gio disponibles. Libérez de l’espace.",
    "空き容量が 2 GiB 未満です。空き容量を増やしてください。",
  ],
  "Сначала остановите текущую задачу": [
    "Stop the current task first",
    "Detén la tarea actual",
    "Arrêtez la tâche en cours",
    "先にタスクを停止してください",
  ],
  "Приложение завершает работу": [
    "Closing the app",
    "Cerrando la aplicación",
    "Fermeture de l’application",
    "アプリを終了中",
  ],
  "Состояние узла изменилось. Проверьте текущий уровень блока.": [
    "Node status changed. Check its level.",
    "Cambió el estado del nodo. Revisa la altura.",
    "État du nœud modifié. Vérifiez le niveau.",
    "ノードの状態が変わりました。ブロック高を確認してください。",
  ],
  "Выберите светлую или тёмную тему": [
    "Choose light or dark mode",
    "Elige el tema claro u oscuro",
    "Choisissez le thème clair ou sombre",
    "ライトまたはダークを選択してください",
  ],
  "Выберите режим питания": [
    "Choose a power mode",
    "Elige un modo de energía",
    "Choisissez un mode d’alimentation",
    "電源モードを選択してください",
  ],
  "Сначала выберите режим питания": [
    "Choose a power mode",
    "Elige un modo de energía",
    "Choisissez un mode d’alimentation",
    "電源モードを選択してください",
  ],
  "Укажите публичный адрес Tezos с корректной контрольной суммой": [
    "Enter a valid public Tezos address",
    "Introduce una dirección pública de Tezos válida",
    "Saisissez une adresse publique Tezos valide",
    "有効な Tezos 公開アドレスを入力してください",
  ],
  "Узел уже установлен в профиль": [
    "Node already installed in this profile",
    "Nodo instalado en este perfil",
    "Nœud déjà installé dans ce profil",
    "このプロファイルにはノードがインストール済みです",
  ],
  "Проверьте установку узла и служб в профиле": [
    "Check node and service installation",
    "Revisa la instalación del nodo y los servicios",
    "Vérifiez l’installation du nœud et des services",
    "ノードとサービスのインストールを確認してください",
  ],
  "Сначала установите Octez": [
    "Install Octez and check again",
    "Instala Octez y vuelve a comprobar",
    "Installez Octez et revérifiez",
    "Octez をインストールして再確認してください",
  ],
  "Установите Octez и повторите проверку": [
    "Install Octez and check again",
    "Instala Octez y vuelve a comprobar",
    "Installez Octez et revérifiez",
    "Octez をインストールして再確認してください",
  ],
  "Подключите питание": [
    "Connect power",
    "Conecta el cargador",
    "Branchez le chargeur",
    "電源を接続してください",
  ],
  "Сначала проверьте объём загрузки": [
    "Check download size first",
    "Comprueba el tamaño de la descarga",
    "Vérifiez la taille du téléchargement",
    "ダウンロードサイズを確認してください",
  ],
  "Проверьте установку Octez и выберите режим питания": [
    "Check Octez and choose a power mode",
    "Revisa Octez y elige un modo de energía",
    "Vérifiez Octez et choisissez un mode d’alimentation",
    "Octez を確認して電源モードを選択してください",
  ],
  "Неизвестная команда": [
    "Unknown command",
    "Comando desconocido",
    "Commande inconnue",
    "不明なコマンドです",
  ],
  "Выберите локальную папку": [
    "Select a local folder",
    "Elige una carpeta local",
    "Sélectionnez un dossier local",
    "ローカルフォルダを選択してください",
  ],
  "Выберите пустое расположение для нового узла": [
    "Choose an empty location for the new node",
    "Elige una ubicación vacía para el nuevo nodo",
    "Choisissez un emplacement vide pour le nouveau nœud",
    "新しいノード用に空の場所を選択してください",
  ],
  "Размер загрузки не подтверждён": [
    "Download size unconfirmed",
    "Tamaño sin confirmar",
    "Taille du téléchargement non confirmée",
    "ダウンロードサイズが未確認です",
  ],
  "Задача завершена": [
    "Task completed",
    "Tarea completada",
    "Tâche terminée",
    "タスクが完了しました",
  ],
  Загрузка: ["Downloading", "Descargando", "Téléchargement", "ダウンロード中"],
  "Установка Octez завершена": [
    "Octez installed",
    "Octez instalado",
    "Octez installé",
    "Octez をインストールしました",
  ],
  "Проверьте свободное место на диске. Требуется дополнительный запас для данных узла.":
    [
      "Allow extra disk space for node data.",
      "Reserva espacio adicional para los datos del nodo.",
      "Prévoyez de l’espace supplémentaire pour les données du nœud.",
      "ノードのデータ用に空き容量を増やしてください。",
    ],
  "После паузы повторно проверяем сеть и службы": [
    "Rechecking network and services after pause",
    "Revisando red y servicios tras la pausa",
    "Vérification du réseau et des services après la pause",
    "再開後のネットワークとサービスを確認中",
  ],
  "После пробуждения повторно подтвердите запуск бейкера.": [
    "Confirm baker startup again after wake.",
    "Confirma el inicio del baker al reanudar.",
    "Confirmez le démarrage du baker après la veille.",
    "スリープ解除後、ベイカーの起動を再度承認してください。",
  ],
  "Проверьте результат запроса в Temple перед повторной попыткой.": [
    "Check the request in Temple before retrying.",
    "Revisa la solicitud en Temple antes de reintentar.",
    "Vérifiez la demande dans Temple avant de réessayer.",
    "再試行の前に Temple で結果を確認してください。",
  ],
  "Неверный формат ответа Temple": [
    "Invalid Temple response",
    "Respuesta de Temple no válida",
    "Réponse de Temple invalide",
    "Temple の応答が無効です",
  ],
  "Проверяем подпись и состояние @.": [
    "Checking signature and @ state.",
    "Verificando firma y estado de @.",
    "Vérification de la signature et de l’état de @.",
    "署名と @ の状態を確認中。",
  ],
  "Не удалось повторно проверить делегата. Операция не отправлена": [
    "Could not recheck delegate. Operation not sent.",
    "No se pudo verificar el delegado. Operación sin enviar.",
    "Impossible de revérifier le délégué. Opération non envoyée.",
    "デリゲートの再確認に失敗しました。操作は未送信です。",
  ],
  "Данные делегата или сеанс изменились. Операция не отправлена": [
    "Delegate or session changed. Operation not sent.",
    "Cambió el delegado o la sesión. Operación sin enviar.",
    "Délégué ou session modifiés. Opération non envoyée.",
    "デリゲートかセッションが変わりました。操作は未送信です。",
  ],
  "Результат не подтверждён. Проверьте назначение ключа в @ перед повторной попыткой.":
    [
      "Unconfirmed. Check key assignment on @ before retrying.",
      "Sin confirmar. Verifica la clave en @ antes de reintentar.",
      "Résultat incertain. Vérifiez la clé sur @ avant de réessayer.",
      "未確認です。再試行前に @ の鍵の割り当てを確認してください。",
    ],
  "Узел принял операцию. Ждём подтверждения назначения ключа в @.": [
    "Node accepted the operation. Waiting for key assignment on @.",
    "Nodo aceptó la operación. Esperando la asignación en @.",
    "Opération acceptée par le nœud. En attente de l’attribution de la clé sur @.",
    "ノードが操作を受け付けました。@ の鍵の割り当てを待機中。",
  ],
  "Создание ключа не принимает параметры": [
    "Key creation takes no parameters",
    "La creación de claves no admite parámetros",
    "La création de clé ne prend aucun paramètre",
    "鍵の作成に引数は不要です",
  ],
  "В профиле уже есть данные подписанта. Замена ключа отключена": [
    "Signer data exists. Key replacement disabled.",
    "Ya hay datos del firmante. Reemplazo desactivado.",
    "Données du signataire présentes. Remplacement désactivé.",
    "署名者のデータがあります。鍵の置き換えは禁止されています。",
  ],
  "Установите службы бейкера в разделе «Компьютер»": [
    "Install baker services under Computer",
    "Instala los servicios del baker en Equipo",
    "Installez les services du baker dans Ordinateur",
    "コンピューター画面でベイカーのサービスをインストールしてください",
  ],
  "Проверяем Octez Signer…": [
    "Checking Octez Signer…",
    "Comprobando Octez Signer…",
    "Vérification d’Octez Signer…",
    "Octez Signer を確認中…",
  ],
  "Локальный ключ консенсуса @ доступен. Настройки в сети не менялись.": [
    "Local consensus key ready. @ settings unchanged.",
    "Clave local lista. Sin cambios en @.",
    "Clé locale prête. Aucun changement sur @.",
    "ローカルのコンセンサス鍵が使用可能です。@ の設定は変わっていません。",
  ],
  "Создание ключа отменено в окне пароля. Файлы ключа не создавались.": [
    "Key creation cancelled. No files created.",
    "Creación de clave cancelada. No se crearon archivos.",
    "Création annulée. Aucun fichier créé.",
    "鍵の作成をキャンセルしました。ファイルは作成されていません。",
  ],
  "K02 · Время ввода пароля истекло. Повторите создание ключа.": [
    "K02 · Password timeout. Try creating the key again.",
    "K02 · Tiempo agotado. Vuelve a crear la clave.",
    "K02 · Délai dépassé. Relancez la création.",
    "K02 · タイムアウトしました。鍵を再作成してください。",
  ],
  "K03 · Окно закрылось без ответа. Octez Signer не получил пароль. Повторите ввод.":
    [
      "K03 · No password received. Try again.",
      "K03 · No se recibió contraseña. Reintenta.",
      "K03 · Aucun mot de passe reçu. Réessayez.",
      "K03 · パスワードを受信できません。再試行してください。",
    ],
  "K04 · Не удалось распознать ответ окна пароля. Закройте приложение и откройте его снова.":
    [
      "K04 · Invalid dialog response. Restart the app.",
      "K04 · Respuesta no válida. Reinicia la aplicación.",
      "K04 · Réponse invalide. Relancez l’application.",
      "K04 · 応答が無効です。アプリを再起動してください。",
    ],
  "K05 · Системное окно пароля завершилось с ошибкой. Попробуйте снова после перезапуска приложения.":
    [
      "K05 · Password dialog failed. Restart the app.",
      "K05 · Falló la ventana de contraseña. Reinicia la aplicación.",
      "K05 · Échec de la fenêtre du mot de passe. Relancez l’application.",
      "K05 · 入力画面のエラーです。アプリを再起動してください。",
    ],
  "K01 · Не удалось подтвердить подлинность Octez Signer. Проверьте установку служб бейкера.":
    [
      "K01 · Cannot authenticate Octez Signer. Check baker services.",
      "K01 · No se pudo autenticar Octez Signer. Revisa los servicios.",
      "K01 · Authenticité d’Octez Signer non vérifiée. Vérifiez les services.",
      "K01 · Octez Signer の真正性を確認できません。サービスを確認してください。",
    ],
  "Ожидаем ввод и подтверждение пароля в системном окне.": [
    "Enter and confirm the password in the system dialog.",
    "Introduce y confirma la contraseña en la ventana del sistema.",
    "Saisissez et confirmez le mot de passe dans la fenêtre système.",
    "システム画面でパスワードを入力し確認してください。",
  ],
  "Пароль подтверждён. Готовим защищённую папку ключа.": [
    "Password confirmed. Preparing secure key folder.",
    "Contraseña confirmada. Preparando carpeta segura.",
    "Mot de passe confirmé. Préparation du dossier sécurisé.",
    "パスワードを確認しました。保護フォルダを準備中。",
  ],
  "K06 · Не удалось создать папку ключа. Проверьте права и место на диске.": [
    "K06 · Cannot create key folder. Check permissions and disk space.",
    "K06 · No se creó la carpeta. Revisa permisos y espacio.",
    "K06 · Création du dossier impossible. Vérifiez les droits et l’espace.",
    "K06 · フォルダを作成できません。権限と空き容量を確認してください。",
  ],
  "Octez Signer создаёт зашифрованный ключ консенсуса.": [
    "Octez Signer is creating an encrypted consensus key.",
    "Octez Signer está creando la clave cifrada de consenso.",
    "Octez Signer crée une clé de consensus chiffrée.",
    "Octez Signer が暗号化されたコンセンサス鍵を作成中。",
  ],
  "K07 · Octez Signer не завершил создание ключа за 45 секунд. Повторите попытку.":
    [
      "K07 · Key creation exceeded 45 seconds. Try again.",
      "K07 · La creación superó 45 segundos. Reintenta.",
      "K07 · Création trop longue (45 secondes). Réessayez.",
      "K07 · 作成が 45 秒を超えました。再試行してください。",
    ],
  "K08 · Для запуска Octez Signer нужны библиотеки Homebrew %s": [
    "K08 · Octez Signer requires Homebrew libraries $1",
    "K08 · Octez Signer requiere bibliotecas Homebrew $1",
    "K08 · Octez Signer nécessite les bibliothèques Homebrew $1",
    "K08 · Octez Signer に必要な Homebrew ライブラリは $1 です",
  ],
  "K09 · Octez Signer завершился с кодом %d. Проверьте место на диске и повторите попытку.":
    [
      "K09 · Octez Signer exited with code $1. Check disk space and retry.",
      "K09 · Octez Signer terminó con código $1. Revisa el espacio y reintenta.",
      "K09 · Octez Signer a renvoyé le code $1. Vérifiez l’espace et réessayez.",
      "K09 · Octez Signer がコード $1 で終了しました。空き容量を確認し再試行してください。",
    ],
  "K10 · Система прервала запуск Octez Signer. Проверьте установку служб бейкера.":
    [
      "K10 · Octez Signer interrupted. Check baker services.",
      "K10 · Octez Signer interrumpido. Revisa los servicios.",
      "K10 · Octez Signer interrompu. Vérifiez les services.",
      "K10 · Octez Signer が中断されました。サービスを確認してください。",
    ],
  "Проверяем публичный ключ и сохраняем профиль подписанта.": [
    "Checking public key and saving signer profile.",
    "Verificando clave pública y guardando perfil del firmante.",
    "Vérification de la clé publique et enregistrement du profil du signataire.",
    "公開鍵の確認と署名者プロファイルの保存中。",
  ],
  "K11 · Не удалось проверить зашифрованный ключ или его публичный адрес. Новый профиль не сохранён.":
    [
      "K11 · Key or address verification failed. Profile not saved.",
      "K11 · Falló la verificación de la clave o dirección. Perfil sin guardar.",
      "K11 · Clé ou adresse non vérifiée. Profil non enregistré.",
      "K11 · 鍵かアドレスを検証できません。プロファイルは未保存です。",
    ],
  "K12 · Не удалось сохранить ключ. Проверьте права доступа к локальному профилю.":
    [
      "K12 · Cannot save key. Check profile permissions.",
      "K12 · No se pudo guardar la clave. Revisa los permisos.",
      "K12 · Enregistrement impossible. Vérifiez les droits du profil.",
      "K12 · 鍵を保存できません。プロファイルの権限を確認してください。",
    ],
  "Повторите проверку библиотек перед установкой": [
    "Recheck libraries before installing",
    "Vuelve a comprobar las bibliotecas antes de instalar",
    "Revérifiez les bibliothèques avant l’installation",
    "インストール前にライブラリを再確認してください",
  ],
  "Установка библиотек через Homebrew": [
    "Installing libraries with Homebrew",
    "Instalando bibliotecas con Homebrew",
    "Installation des bibliothèques avec Homebrew",
    "Homebrew でライブラリをインストール中",
  ],
  "Установка библиотек прервана": [
    "Library installation interrupted",
    "Instalación interrumpida",
    "Installation interrompue",
    "インストールが中断されました",
  ],
  "Время установки истекло. Проверьте состояние Homebrew.": [
    "Installation timed out. Check Homebrew.",
    "Tiempo agotado. Revisa Homebrew.",
    "Délai dépassé. Vérifiez Homebrew.",
    "タイムアウトしました。Homebrew を確認してください。",
  ],
  "Homebrew завершил работу. Проверяем библиотеки.": [
    "Homebrew finished. Checking libraries.",
    "Homebrew terminó. Verificando bibliotecas.",
    "Homebrew terminé. Vérification des bibliothèques.",
    "Homebrew が終了しました。ライブラリを確認中。",
  ],
  "Порт %d уже занят. Чужой процесс оставлен без изменений.": [
    "Port $1 in use. Other process left running.",
    "Puerto $1 ocupado. El otro proceso sigue activo.",
    "Port $1 occupé. L’autre processus reste actif.",
    "ポート $1 は使用中です。他のプロセスは継続しています。",
  ],
  "Освободите место на выбранном диске": [
    "Free up space on the selected disk",
    "Libera espacio en el disco elegido",
    "Libérez de l’espace sur le disque choisi",
    "選択したディスクに空き容量を確保してください",
  ],
  "Запускаем Octez": [
    "Starting Octez",
    "Iniciando Octez",
    "Démarrage d’Octez",
    "Octez を起動中",
  ],
  "Запуск узла @": [
    "Starting @ node",
    "Iniciando nodo @",
    "Démarrage du nœud @",
    "@ ノードを起動中",
  ],
  "Узел неожиданно остановился": [
    "Node stopped unexpectedly",
    "El nodo se detuvo de forma inesperada",
    "Arrêt inattendu du nœud",
    "ノードが予期せず停止しました",
  ],
  "Автоповторы исчерпаны. %w": [
    "No retries left. $1",
    "Sin reintentos. $1",
    "Tentatives épuisées. $1",
    "再試行の上限です。$1",
  ],
  "Повтор через %d с. %v": [
    "Retrying in $1 s. $2",
    "Reintento en $1 s. $2",
    "Nouvelle tentative dans $1 s. $2",
    "$1 秒後に再試行。$2",
  ],
  "Нет ответа RPC. Проверяем локальный узел.": [
    "No RPC response. Checking node.",
    "RPC sin respuesta. Comprobando nodo.",
    "RPC sans réponse. Vérification du nœud.",
    "RPC が応答しません。ノードを確認中。",
  ],
  "Узел не отвечает": [
    "Node unresponsive",
    "Nodo sin respuesta",
    "Nœud sans réponse",
    "ノードが応答しません",
  ],
  "Узел синхронизирован": [
    "Node synchronized",
    "Nodo sincronizado",
    "Nœud synchronisé",
    "ノードは同期済みです",
  ],
  "Сеть @ подтверждена. Ожидаем синхронизацию.": [
    "@ confirmed. Waiting for sync.",
    "@ confirmada. Esperando sincronización.",
    "@ confirmé. Synchronisation en attente.",
    "@ を確認しました。同期待ちです。",
  ],
  "Синхронизация потеряна. Подписание остановлено.": [
    "Sync lost. Signing stopped.",
    "Sin sincronización. Firma detenida.",
    "Synchronisation perdue. Signature arrêtée.",
    "同期が失われました。署名を停止しました。",
  ],
  "Нужен отдельный активный ключ консенсуса.": [
    "A separate active consensus key is required.",
    "Se necesita una clave de consenso activa independiente.",
    "Une clé de consensus active distincte est requise.",
    "別の有効なコンセンサス鍵が必要です。",
  ],
  "Ключ или подписант изменился. Подписание остановлено.": [
    "Key or signer changed. Signing stopped.",
    "Cambió la clave o el firmante. Firma detenida.",
    "Clé ou signataire modifié. Signature arrêtée.",
    "鍵または署名者が変わりました。署名を停止しました。",
  ],
  "Связь с сетью DAL потеряна. Ждём подключения": [
    "DAL disconnected. Waiting for connection.",
    "DAL desconectado. Esperando conexión.",
    "DAL déconnecté. Connexion en attente.",
    "DAL が切断されました。接続を待機中。",
  ],
  "Связь с DAL потеряна. Подписание остановлено.": [
    "DAL disconnected. Signing stopped.",
    "DAL desconectado. Firma detenida.",
    "DAL déconnecté. Signature arrêtée.",
    "DAL が切断されました。署名を停止しました。",
  ],
  "DAL подключён к сети. Соединений: %d. Порт P2P %d": [
    "DAL online · $1 connections · P2P port $2",
    "DAL en línea · $1 conexiones · puerto P2P $2",
    "DAL en ligne · $1 connexions · port P2P $2",
    "DAL 接続中 · $1 接続 · P2P ポート $2",
  ],
  "Нужен синхронизированный узел и проверенный активный адрес": [
    "Sync the node and verify the active address",
    "Sincroniza el nodo y verifica la dirección activa",
    "Synchronisez le nœud et vérifiez l’adresse active",
    "ノードを同期し有効なアドレスを確認してください",
  ],
  "Проверяем профиль DAL": [
    "Checking DAL profile",
    "Verificando perfil DAL",
    "Vérification du profil DAL",
    "DAL プロファイルを確認中",
  ],
  "Дождитесь активации локального ключа в @ и готовности подписанта": [
    "Wait for key activation on @ and signer readiness",
    "Espera a que se active la clave en @ y esté listo el firmante",
    "Attendez l’activation de la clé sur @ et la disponibilité du signataire",
    "@ の鍵の有効化と署名者の準備を待ってください",
  ],
  "Проверьте доступность подписанта, DAL и права адреса": [
    "Check signer, DAL and address rights",
    "Revisa el firmante, DAL y los derechos de la dirección",
    "Vérifiez le signataire, le DAL et les droits de l’adresse",
    "署名者、DAL、アドレスの権利を確認してください",
  ],
  "Подтвердите условия подписи и выбор голоса": [
    "Confirm signing conditions and vote",
    "Confirma las condiciones de firma y el voto",
    "Confirmez les conditions de signature et le vote",
    "署名条件と投票を確認してください",
  ],
  "Сначала остановите бейкер": [
    "Stop the baker first",
    "Detén el baker primero",
    "Arrêtez d’abord le baker",
    "先にベイカーを停止してください",
  ],
  "Перед сменой ключа остановите бейкер": [
    "Stop the baker first",
    "Detén el baker primero",
    "Arrêtez d’abord le baker",
    "先にベイカーを停止してください",
  ],
  "Подтвердите условия запуска локального подписанта": [
    "Confirm local signer startup conditions",
    "Confirma las condiciones de inicio del firmante local",
    "Confirmez les conditions de démarrage du signataire local",
    "ローカル署名者の起動条件を確認してください",
  ],
  "Нужны синхронизированный узел @, активный делегат и отдельный локальный ключ консенсуса":
    [
      "Requires synced @ node, active delegate and separate local consensus key",
      "Se requiere nodo @ sincronizado, delegado activo y clave de consenso local independiente",
      "Nœud @ synchronisé, délégué actif et clé locale distincte requis",
      "同期済みの @ ノード、有効なデリゲート、別のローカルコンセンサス鍵が必要です",
    ],
  "Сначала отключите сохранение пароля в настройках подписанта": [
    "First turn off password saving in signer settings.",
    "Primero desactiva el guardado de la contraseña en los ajustes del firmante.",
    "Désactivez d’abord l’enregistrement du mot de passe dans les réglages du signataire.",
    "まず署名サービスの設定でパスワードの保存を無効にしてください。",
  ],
  "Проверьте профиль и настройки разблокировки ключа": [
    "Check the profile and key unlock settings.",
    "Revisa el perfil y los ajustes de desbloqueo de la clave.",
    "Vérifiez le profil et les réglages de déverrouillage de la clé.",
    "プロファイルと鍵のロック解除の設定を確認してください。",
  ],
  "Проверяем доступ к локальному ключу…": [
    "Checking access to the local key…",
    "Comprobando el acceso a la clave local…",
    "Vérification de l’accès à la clé locale…",
    "ローカル鍵へのアクセスを確認中…",
  ],
  "Не удалось разблокировать локальный ключ. Проверьте системное хранилище в настройках.":
    [
      "Couldn’t unlock the local key. Check your system store in Settings.",
      "No se pudo desbloquear la clave local. Comprueba el almacén del sistema en Ajustes.",
      "Impossible de déverrouiller la clé locale. Vérifiez le trousseau du système dans les réglages.",
      "ローカル鍵のロックを解除できませんでした。設定でシステムの保管庫を確認してください。",
    ],
  "Проверяем Octez Signer и локальный ключ…": [
    "Checking Octez Signer and local key…",
    "Verificando Octez Signer y clave local…",
    "Vérification d’Octez Signer et de la clé locale…",
    "Octez Signer とローカル鍵を確認中…",
  ],
  "Локальный подписант подтвердил публичный ключ. Адрес 127.0.0.1:6732.": [
    "Local signer verified the public key at 127.0.0.1:6732.",
    "El firmante verificó la clave pública en 127.0.0.1:6732.",
    "Clé publique vérifiée par le signataire sur 127.0.0.1:6732.",
    "127.0.0.1:6732 の署名者が公開鍵を確認しました。",
  ],
  "Запуск подписанта отменён.": [
    "Signer startup cancelled.",
    "Inicio del firmante cancelado.",
    "Démarrage du signataire annulé.",
    "署名者の起動をキャンセルしました。",
  ],
  "Локальный подписант остановлен.": [
    "Local signer stopped.",
    "Firmante local detenido.",
    "Signataire local arrêté.",
    "ローカル署名者を停止しました。",
  ],
  "Введите пароль локального ключа в системном окне.": [
    "Enter your local key password in the system dialog.",
    "Introduce la contraseña de la clave local en la ventana del sistema.",
    "Saisissez le mot de passe de la clé locale dans la fenêtre système.",
    "システム画面にローカル鍵のパスワードを入力してください。",
  ],
  "Время ввода пароля истекло. Повторите запуск подписанта.": [
    "Password not received. Restart the signer.",
    "Sin contraseña. Reinicia el firmante.",
    "Mot de passe non reçu. Relancez le signataire.",
    "パスワードを受信できません。署名者を再起動してください。",
  ],
  "Не удалось получить пароль из системного окна. Повторите запуск подписанта.":
    [
      "Password not received. Restart the signer.",
      "Sin contraseña. Reinicia el firmante.",
      "Mot de passe non reçu. Relancez le signataire.",
      "パスワードを受信できません。署名者を再起動してください。",
    ],
  "Запускаем Octez Signer и проверяем публичный ключ…": [
    "Starting Octez Signer and checking public key…",
    "Iniciando Octez Signer y verificando la clave pública…",
    "Démarrage d’Octez Signer et vérification de la clé publique…",
    "Octez Signer を起動し公開鍵を確認中…",
  ],
  "Останавливаем локальный подписант…": [
    "Stopping local signer…",
    "Deteniendo firmante local…",
    "Arrêt du signataire local…",
    "ローカル署名者を停止中…",
  ],
  "Папка профиля изменилась или недоступна. Прежний узел не изменён": [
    "Profile folder changed or unavailable. Old node unchanged.",
    "Carpeta modificada o inaccesible. Nodo anterior sin cambios.",
    "Dossier modifié ou inaccessible. Ancien nœud intact.",
    "プロファイルフォルダが変更されたか利用できません。元のノードは保持されています。",
  ],
  "Снимок проверен и импортирован в новую папку узла": [
    "Snapshot verified and imported into new node folder",
    "Instantánea verificada e importada en la carpeta nueva",
    "Instantané vérifié et importé dans le nouveau dossier",
    "スナップショットを検証し新しいノードフォルダにインポートしました",
  ],
  "Сеанс завершён. Откройте Temple из раздела «Бейкер» ещё раз": [
    "Session ended. Reopen Temple from Baker.",
    "Sesión cerrada. Vuelve a abrir Temple desde Baker.",
    "Session terminée. Rouvrez Temple depuis Baker.",
    "セッションが終了しました。ベイカーから Temple を開き直してください。",
  ],
  "Дождитесь синхронизации @ и проверки зарегистрированного делегата с отдельным локальным ключом":
    [
      "Wait for @ sync and delegate verification with a separate local key.",
      "Espera la sincronización de @ y la verificación del delegado con clave local independiente.",
      "Attendez la synchronisation de @ et la vérification du délégué avec clé locale distincte.",
      "@ の同期と別のローカル鍵を持つデリゲートの確認を待ってください。",
    ],
  "Не удалось проверить журнал операций Temple. Проверьте историю адреса в @ перед повторной попыткой":
    [
      "Temple log unavailable. Check @ history before retrying.",
      "Historial de Temple no disponible. Revisa @ antes de reintentar.",
      "Journal Temple inaccessible. Vérifiez l’historique sur @ avant de réessayer.",
      "Temple の履歴を確認できません。再試行前に @ の履歴を確認してください。",
    ],
  "RPC кошелька не подтвердил сеть @. Операции заблокированы": [
    "Wallet RPC could not verify @. Operations blocked.",
    "El RPC de la cartera no verificó @. Operaciones bloqueadas.",
    "@ non confirmé par le RPC du portefeuille. Opérations bloquées.",
    "ウォレットの RPC が @ を確認できません。操作をブロックしました。",
  ],
  "Завершите открытый запрос Temple": [
    "Finish the pending Temple request",
    "Completa la solicitud pendiente en Temple",
    "Terminez la demande en cours dans Temple",
    "Temple の保留中のリクエストを完了してください",
  ],
  "В Chrome выберите «Подключить Temple» и проверьте адрес.": [
    "In Chrome, connect Temple and verify the address.",
    "Conecta Temple en Chrome y verifica la dirección.",
    "Connectez Temple dans Chrome et vérifiez l’adresse.",
    "Chrome で Temple に接続しアドレスを確認してください。",
  ],
  "Данные делегата изменились. Нажмите «Обновить» и заново проверьте параметры":
    [
      "Delegate data changed. Refresh and verify settings.",
      "Cambió el delegado. Actualiza y revisa los parámetros.",
      "Données modifiées. Actualisez et vérifiez les paramètres.",
      "デリゲート情報が変わりました。更新して設定を確認してください。",
    ],
  "Не хватает свободных тестовых XTZ на комиссию": [
    "Insufficient test XTZ for fees",
    "Faltan XTZ de prueba para comisiones",
    "XTZ de test insuffisants pour les frais",
    "手数料用のテスト XTZ が不足しています",
  ],
  "Назначение ключа доступно для делегатов tz1": [
    "Key assignment requires a tz1 delegate",
    "Para asignar la clave se necesita un delegado tz1",
    "L’attribution de clé nécessite un délégué tz1",
    "鍵の割り当てには tz1 デリゲートが必要です",
  ],
  "Для комиссии нужно больше 0,002 свободных тестовых XTZ": [
    "Fees require more than 0.002 available test XTZ",
    "Las comisiones requieren más de 0,002 XTZ de prueba libres",
    "Prévoyez plus de 0,002 XTZ de test disponibles pour les frais",
    "手数料には 0.002 テスト XTZ を超える利用可能残高が必要です",
  ],
  "Ключ уже активен или смена ключа ожидает активации. Повторный запрос заблокирован":
    [
      "Key active or pending. Repeat request blocked.",
      "Clave activa o pendiente. Solicitud duplicada bloqueada.",
      "Clé active ou en attente. Doublon bloqué.",
      "鍵は有効または保留中です。重複したリクエストをブロックしました。",
    ],
  "Введите положительную сумму и оставьте свободные XTZ на комиссию": [
    "Enter a positive amount and reserve XTZ for fees",
    "Introduce un importe positivo y reserva XTZ para comisiones",
    "Saisissez un montant positif et réservez des XTZ pour les frais",
    "正の金額を入力し手数料用の XTZ を残してください",
  ],
  "Неизвестный тип операции": [
    "Unknown operation type",
    "Operación desconocida",
    "Opération inconnue",
    "不明な操作です",
  ],
  "В Temple выберите адрес делегата из Tezos Baker": [
    "In Temple select the delegate address from Tezos Baker",
    "Elige en Temple la dirección del delegado de Tezos Baker",
    "Choisissez dans Temple l’adresse du délégué de Tezos Baker",
    "Temple で Tezos Baker のデリゲートアドレスを選択してください",
  ],
  "Лишние параметры запроса": [
    "Unexpected request parameters",
    "Parámetros inesperados",
    "Paramètres inattendus",
    "予期しない引数があります",
  ],
  "Неизвестная команда кошелька": [
    "Unknown wallet command",
    "Comando de cartera desconocido",
    "Commande de portefeuille inconnue",
    "ウォレットのコマンドが不明です",
  ],
  "Не удалось проверить делегата через локальный узел @. Дождитесь синхронизации и повторите проверку":
    [
      "@ delegate verification failed. Retry after sync.",
      "No se verificó el delegado de @. Reintenta tras sincronizar.",
      "Délégué @ non vérifié. Réessayez après synchronisation.",
      "@ のデリゲート確認に失敗しました。同期後に再試行してください。",
    ],
  "Подключите Temple, завершите открытые запросы и остановите бейкер перед сменой ключа":
    [
      "Connect Temple, finish requests and stop the baker before changing keys.",
      "Conecta Temple, completa las solicitudes y detén el baker antes de cambiar la clave.",
      "Connectez Temple, terminez les demandes et arrêtez le baker avant de changer de clé.",
      "鍵の変更前に Temple に接続し、リクエストを完了し、ベイカーを停止してください。",
    ],
  "Локальный узел подтвердил изменение состояния делегата.": [
    "Delegate change confirmed by local node.",
    "Cambio del delegado confirmado por el nodo local.",
    "Modification du délégué confirmée par le nœud local.",
    "ローカルノードがデリゲートの変更を確認しました。",
  ],
  "Temple подключён к делегату @.": [
    "Temple connected to @ delegate.",
    "Temple conectado al delegado de @.",
    "Temple connecté au délégué @.",
    "Temple が @ のデリゲートに接続しました。",
  ],
  "Сеанс Temple отключён.": [
    "Temple disconnected.",
    "Temple desconectado.",
    "Temple déconnecté.",
    "Temple を切断しました。",
  ],
  "Подключите Temple и проверьте предыдущий запрос в кошельке": [
    "Connect Temple and check the previous request",
    "Conecta Temple y revisa la solicitud anterior",
    "Connectez Temple et vérifiez la demande précédente",
    "Temple に接続し前のリクエストを確認してください",
  ],
  "Профиль локального ключа изменился. Откройте Tezos Baker заново": [
    "Local key profile changed. Reopen Tezos Baker.",
    "Cambió el perfil de clave local. Reinicia Tezos Baker.",
    "Profil de clé locale modifié. Rouvrez Tezos Baker.",
    "ローカル鍵のプロファイルが変わりました。Tezos Baker を再起動してください。",
  ],
  "Проверьте сеть, адрес, параметры и комиссию в Temple.": [
    "Check network, address, settings and fees in Temple.",
    "Revisa red, dirección, parámetros y comisiones en Temple.",
    "Vérifiez réseau, adresse, paramètres et frais dans Temple.",
    "Temple でネットワーク、アドレス、設定、手数料を確認してください。",
  ],
  "Ожидаем подтверждение операции в Temple.": [
    "Waiting for confirmation in Temple.",
    "Esperando confirmación en Temple.",
    "Confirmation attendue dans Temple.",
    "Temple での承認待ちです。",
  ],
  "Запрос уже закрыт. Проверьте результат в сети": [
    "Request closed. Check result on-chain.",
    "Solicitud cerrada. Verifica el resultado en la cadena.",
    "Demande close. Vérifiez le résultat sur la chaîne.",
    "リクエストは終了しました。チェーン上で結果を確認してください。",
  ],
  "Запрос отклонён в Temple.": [
    "Request rejected in Temple.",
    "Solicitud rechazada en Temple.",
    "Demande rejetée dans Temple.",
    "Temple で拒否されました。",
  ],
  "Кошелёк вернул неизвестный формат хеша. Сверьте операцию в Temple": [
    "Unknown hash format. Check the operation in Temple.",
    "Formato de hash desconocido. Revisa la operación en Temple.",
    "Format de hachage inconnu. Vérifiez l’opération dans Temple.",
    "ハッシュ形式が不明です。Temple で操作を確認してください。",
  ],
  "Temple вернул хеш. Ждём обновления делегата в @.": [
    "Temple returned a hash. Waiting for delegate update on @.",
    "Temple devolvió un hash. Esperando actualización del delegado en @.",
    "Hachage reçu de Temple. En attente de mise à jour du délégué sur @.",
    "Temple からハッシュを受信しました。@ のデリゲート更新待ちです。",
  ],
  "Результат не подтверждён. Проверьте историю Temple до повторной попытки.": [
    "Unconfirmed. Check Temple history before retrying.",
    "Sin confirmar. Revisa el historial de Temple antes de reintentar.",
    "Résultat incertain. Vérifiez l’historique de Temple avant de réessayer.",
    "未確認です。再試行前に Temple の履歴を確認してください。",
  ],
  "Сначала обновите данные узла и проверьте историю Temple": [
    "Refresh node and check Temple history first",
    "Actualiza el nodo y revisa el historial de Temple",
    "Actualisez le nœud et vérifiez l’historique de Temple",
    "先にノード情報を更新し Temple の履歴を確認してください",
  ],
  "Проверка завершена вручную. Новый запрос не отправлялся.": [
    "Check ended manually. No new request sent.",
    "Verificación finalizada manualmente. Sin nueva solicitud.",
    "Vérification terminée manuellement. Aucune nouvelle demande envoyée.",
    "確認を手動で終了しました。新規リクエストは送信していません。",
  ],
  "Недопустимый адрес подключения Temple": [
    "Invalid Temple connection address",
    "Dirección de conexión a Temple no válida",
    "Adresse de connexion Temple invalide",
    "Temple の接続アドレスが無効です",
  ],
  "Не удалось создать локальную ссылку для Chrome": [
    "Cannot open the local Temple page",
    "No se pudo abrir la página local de Temple",
    "Impossible d’ouvrir la page Temple locale",
    "Temple のローカルページを開けません",
  ],
  "Не удалось открыть локальную страницу Temple": [
    "Cannot open the local Temple page",
    "No se pudo abrir la página local de Temple",
    "Impossible d’ouvrir la page Temple locale",
    "Temple のローカルページを開けません",
  ],
  "Не удалось открыть Chrome. Проверьте установку браузера и расширения Temple":
    [
      "Cannot open Chrome. Check Chrome and the Temple extension.",
      "No se pudo abrir Chrome. Revisa Chrome y la extensión Temple.",
      "Ouverture impossible. Vérifiez Chrome et l’extension Temple.",
      "Chrome を開けません。Chrome と Temple 拡張機能を確認してください。",
    ],
  "не удалось открыть встроенное окно WebKit": [
    "Cannot open WebKit",
    "No se pudo abrir WebKit",
    "Impossible d’ouvrir WebKit",
    "WebKit を開けません",
  ],
  "окно принимает только локальный адрес приложения": [
    "Only the local app address is allowed",
    "Solo se permite la dirección local de la aplicación",
    "Seule l’adresse locale de l’application est autorisée",
    "アプリのローカルアドレスのみ許可されます",
  ],
  "графический сеанс недоступен. Откройте приложение после входа в систему": [
    "Desktop unavailable. Sign in and try again.",
    "Escritorio no disponible. Inicia sesión y reintenta.",
    "Bureau indisponible. Connectez-vous et réessayez.",
    "デスクトップを利用できません。ログインして再試行してください。",
  ],
  "не удалось открыть выбор папки. Проверьте доступность графического сеанса": [
    "Desktop unavailable. Sign in and try again.",
    "Escritorio no disponible. Inicia sesión y reintenta.",
    "Bureau indisponible. Connectez-vous et réessayez.",
    "デスクトップを利用できません。ログインして再試行してください。",
  ],
  "недопустимый адрес сайта": [
    "Invalid or unavailable link",
    "Enlace no válido o no disponible",
    "Lien invalide ou indisponible",
    "無効または利用できないリンクです",
  ],
  "Ссылка недоступна": [
    "Invalid or unavailable link",
    "Enlace no válido o no disponible",
    "Lien invalide ou indisponible",
    "無効または利用できないリンクです",
  ],
  "не удалось запустить системный браузер": [
    "Cannot open link. Check your default browser.",
    "No se pudo abrir el enlace. Revisa tu navegador predeterminado.",
    "Impossible d’ouvrir le lien. Vérifiez le navigateur par défaut.",
    "リンクを開けません。既定のブラウザを確認してください。",
  ],
  "не удалось открыть ссылку. Проверьте браузер по умолчанию": [
    "Cannot open link. Check your default browser.",
    "No se pudo abrir el enlace. Revisa tu navegador predeterminado.",
    "Impossible d’ouvrir le lien. Vérifiez le navigateur par défaut.",
    "リンクを開けません。既定のブラウザを確認してください。",
  ],
  "Выберите папку данных Tezos Baker": [
    "Choose Tezos Baker data folder",
    "Elige carpeta de datos de Tezos Baker",
    "Choisissez le dossier des données Tezos Baker",
    "Tezos Baker のデータフォルダを選択",
  ],
  "выбранная папка недоступна": [
    "Selected folder unavailable",
    "Carpeta no disponible",
    "Dossier indisponible",
    "選択したフォルダは利用できません",
  ],
  "Ввод пароля отменён": [
    "Password entry cancelled",
    "Contraseña cancelada",
    "Saisie du mot de passe annulée",
    "パスワード入力をキャンセルしました",
  ],
  "Окно пароля завершилось без ответа": [
    "Password dialog failed",
    "Error de ventana de contraseña",
    "Erreur de la fenêtre du mot de passe",
    "パスワード入力画面でエラーが発生しました",
  ],
  "Неизвестный ответ окна пароля": [
    "Password dialog failed",
    "Error de ventana de contraseña",
    "Erreur de la fenêtre du mot de passe",
    "パスワード入力画面でエラーが発生しました",
  ],
  "Ошибка системного окна пароля": [
    "Password dialog failed",
    "Error de ventana de contraseña",
    "Erreur de la fenêtre du mot de passe",
    "パスワード入力画面でエラーが発生しました",
  ],
  "Для Octez нужны библиотеки Homebrew %s. Установите их и повторите проверку":
    [
      "Install Homebrew libraries $1 and check again",
      "Instala las bibliotecas Homebrew $1 y vuelve a comprobar",
      "Installez les bibliothèques Homebrew $1 et revérifiez",
      "Homebrew ライブラリ $1 をインストールし再確認してください",
    ],
  "Установка библиотек Homebrew доступна только на Mac": [
    "Homebrew installation requires macOS",
    "Se requiere macOS para instalar con Homebrew",
    "Installation Homebrew disponible sur macOS",
    "Homebrew には macOS が必要です",
  ],
  "Не удалось проверить Homebrew в стандартной папке. Проверьте установку Homebrew":
    [
      "Check Homebrew installation in the default folder",
      "Revisa Homebrew en la carpeta predeterminada",
      "Vérifiez Homebrew dans le dossier par défaut",
      "既定のフォルダの Homebrew を確認してください",
    ],
  "Не удалось выполнить установку. Проверьте доступность Homebrew": [
    "Check Homebrew installation in the default folder",
    "Revisa Homebrew en la carpeta predeterminada",
    "Vérifiez Homebrew dans le dossier par défaut",
    "既定のフォルダの Homebrew を確認してください",
  ],
  "Список библиотек изменился. Повторите проверку и подтвердите новый список": [
    "Libraries changed. Review and confirm again.",
    "Cambiaron las bibliotecas. Revisa y confirma la lista.",
    "Bibliothèques modifiées. Vérifiez et confirmez la liste.",
    "ライブラリが変わりました。一覧を確認し再承認してください。",
  ],
  "Не удалось создать временную папку для установки": [
    "Cannot create temporary folder",
    "No se pudo crear carpeta temporal",
    "Impossible de créer le dossier temporaire",
    "一時フォルダを作成できません",
  ],
  "Homebrew завершил установку с ошибкой (код %d). Проверьте подключение и доступ к папке Homebrew":
    [
      "Homebrew error $1. Check connection and folder access.",
      "Error Homebrew $1. Revisa la conexión y los permisos.",
      "Erreur Homebrew $1. Vérifiez la connexion et les droits.",
      "Homebrew エラー $1。接続と権限を確認してください。",
    ],
  "для этой архитектуры нет проверенной сборки Octez": [
    "No verified Octez build for this architecture",
    "No hay versión verificada de Octez para esta arquitectura",
    "Aucune version vérifiée d’Octez pour cette architecture",
    "このアーキテクチャ用の検証済み Octez がありません",
  ],
  "узел и параметры Sapling": [
    "node and Sapling parameters",
    "nodo y parámetros Sapling",
    "nœud et paramètres Sapling",
    "ノードと Sapling パラメータ",
  ],
  "клиент, бейкер, DAL, подписант и accuser": [
    "client, baker, DAL, signer and accuser",
    "cliente, baker, DAL, firmante y accuser",
    "client, baker, DAL, signataire et accuser",
    "クライアント、ベイカー、DAL、署名者、accuser",
  ],
  "для проверки подписи установите GnuPG и откройте приложение заново": [
    "Install GnuPG and reopen the app to verify signatures",
    "Instala GnuPG y reinicia la aplicación para verificar firmas",
    "Installez GnuPG et relancez l’application pour vérifier les signatures",
    "署名確認のため GnuPG をインストールして再起動してください",
  ],
  "GnuPG не смог открыть ключ Nomadic Labs": [
    "GnuPG cannot open the Nomadic Labs key",
    "GnuPG no puede abrir la clave de Nomadic Labs",
    "GnuPG ne peut pas ouvrir la clé Nomadic Labs",
    "GnuPG が Nomadic Labs の鍵を開けません",
  ],
  "GPG-подпись %s не подтверждена. Установка отменена": [
    "GPG signature for $1 unverified. Installation cancelled.",
    "Firma GPG de $1 sin verificar. Instalación cancelada.",
    "Signature GPG de $1 non vérifiée. Installation annulée.",
    "$1 の GPG 署名を検証できません。インストールを中止しました。",
  ],
  "неполный архив Tzinit для %s": [
    "Incomplete Tzinit archive for $1",
    "Archivo Tzinit incompleto para $1",
    "Archive Tzinit incomplète pour $1",
    "$1 用 Tzinit アーカイブが不完全です",
  ],
  "неверный файл в архиве": [
    "Invalid file in archive",
    "Fichero no válido en el archivo",
    "Fichier invalide dans l’archive",
    "アーカイブ内のファイルが無効です",
  ],
  "проверьте папку параметров Sapling": [
    "Check Sapling parameters folder",
    "Revisa la carpeta de parámetros Sapling",
    "Vérifiez le dossier des paramètres Sapling",
    "Sapling パラメータのフォルダを確認してください",
  ],
  "конфликт параметров Sapling": [
    "Conflicting or invalid Sapling parameters",
    "Parámetros Sapling incompatibles o no válidos",
    "Paramètres Sapling incompatibles ou invalides",
    "Sapling パラメータに不整合があります",
  ],
  "неверная контрольная сумма установленных параметров Sapling": [
    "Conflicting or invalid Sapling parameters",
    "Parámetros Sapling incompatibles o no válidos",
    "Paramètres Sapling incompatibles ou invalides",
    "Sapling パラメータに不整合があります",
  ],
  "%s не прошёл проверку запуска Octez 26.1": [
    "$1 failed the Octez 26.1 launch check",
    "$1 no superó la prueba de inicio de Octez 26.1",
    "Échec du test de démarrage Octez 26.1 pour $1",
    "$1 の Octez 26.1 起動テストに失敗しました",
  ],
  "обновите план установки Octez": [
    "Refresh the Octez installation plan",
    "Actualiza el plan de instalación de Octez",
    "Actualisez le plan d’installation d’Octez",
    "Octez のインストール計画を更新してください",
  ],
  "%s уже установлен в этой папке": [
    "$1 already exists. Check installation.",
    "$1 ya existe. Revisa la instalación.",
    "$1 existe déjà. Vérifiez l’installation.",
    "$1 はすでに存在します。インストールを確認してください。",
  ],
  "файл %s уже существует. Проверьте установку": [
    "$1 already exists. Check installation.",
    "$1 ya existe. Revisa la instalación.",
    "$1 existe déjà. Vérifiez l’installation.",
    "$1 はすでに存在します。インストールを確認してください。",
  ],
  "Не хватает свободных XTZ на комиссию": [
    "Insufficient XTZ for fees",
    "Faltan XTZ para comisiones",
    "XTZ insuffisants pour les frais",
    "手数料用の XTZ が不足しています",
  ],
  "Для комиссии нужно больше 0,002 свободных XTZ": [
    "Fees require more than 0.002 available XTZ",
    "Las comisiones requieren más de 0,002 XTZ libres",
    "Prévoyez plus de 0,002 XTZ disponibles pour les frais",
    "手数料には 0.002 XTZ を超える利用可能残高が必要です",
  ],
  "Подтвердите операцию с реальными XTZ в @": [
    "Confirm the operation with real XTZ on Mainnet",
    "Confirma la operación con XTZ reales en Mainnet",
    "Confirmez l’opération avec des XTZ réels sur Mainnet",
    "Mainnet で実際の XTZ を使った操作を確認してください",
  ],
  "Для работы с ключами нужен поддерживаемый протокол Ushuaia (026)": [
    "Key management requires Ushuaia (026)",
    "La gestión de claves requiere Ushuaia (026)",
    "La gestion des clés exige Ushuaia (026)",
    "鍵の管理には Ushuaia (026) が必要です",
  ],
  "Выберите в Temple адрес, зарегистрированный как делегат выбранной сети": [
    "In Temple select a delegate registered on the selected network",
    "En Temple elige un delegado registrado en la red elegida",
    "Choisissez dans Temple un délégué inscrit sur le réseau choisi",
    "Temple で選択したネットワークの登録済みデリゲートを選択してください",
  ],
  "Данные операции устарели. Обновите состояние узла и заново подготовьте назначение ключа":
    [
      "Operation expired. Refresh the node and prepare the key change again.",
      "La operación caducó. Actualiza el nodo y prepara de nuevo el cambio de clave.",
      "Opération expirée. Actualisez le nœud et préparez à nouveau le changement de clé.",
      "操作が期限切れです。ノードを更新し鍵の変更を再度準備してください。",
    ],
  "Пробная проверка назначения ключа в Octez не прошла. Проверьте аккаунт и доступный баланс":
    [
      "Octez key assignment simulation failed. Check account and available balance.",
      "Falló la simulación de asignación en Octez. Revisa la cuenta y el saldo disponible.",
      "Échec de simulation d’attribution dans Octez. Vérifiez le compte et le solde disponible.",
      "Octez で鍵の割り当てのシミュレーションに失敗しました。アカウントと利用可能残高を確認してください。",
    ],
  "Узел не подтвердил хеш. До проверки в выбранной сети не повторяйте операцию":
    [
      "Hash unconfirmed. Verify on the selected network before retrying.",
      "Hash sin confirmar. Verifica en la red elegida antes de reintentar.",
      "Hachage non confirmé. Vérifiez sur le réseau sélectionné avant de réessayer.",
      "ハッシュが未確認です。選択したネットワークで確認するまで再試行しないでください。",
    ],
  "В режиме наблюдения подпись отключена": [
    "Signing disabled in watch mode",
    "Firma desactivada en modo observación",
    "Signature désactivée en mode observation",
    "監視モードでは署名は無効です",
  ],
  "Сначала выйдите из режима наблюдения": [
    "Exit watch mode first",
    "Sal del modo observación",
    "Quittez le mode observation",
    "監視モードを終了してください",
  ],
  "не удалось прочитать сведения о снимке или сети": [
    "Cannot read snapshot or network metadata",
    "No se pueden leer los datos de red o instantánea",
    "Métadonnées du réseau ou de l’instantané illisibles",
    "スナップショットまたはネットワーク情報を取得できません",
  ],
  "независимый узел подключён к другой сети": [
    "Independent node connected to another network",
    "Nodo independiente en otra red",
    "Nœud indépendant sur un autre réseau",
    "外部ノードが別のネットワークに接続されています",
  ],
  "независимый узел @ не подтвердил хеш блока": [
    "Independent @ node could not verify block hash",
    "El nodo independiente de @ no verificó el hash del bloque",
    "Hachage du bloc non confirmé par le nœud indépendant @",
    "@ の外部ノードがブロックハッシュを確認できません",
  ],
  "не удалось проверить блок снимка через узлы @. Повторите попытку позже": [
    "Could not verify snapshot block on @. Retry later.",
    "No se verificó el bloque en @. Reintenta más tarde.",
    "Bloc de l’instantané non vérifié sur @. Réessayez plus tard.",
    "@ でスナップショットのブロックを検証できません。後で再試行してください。",
  ],
  "нет корректного снимка rolling для @": [
    "No valid rolling snapshot for @",
    "Sin instantánea rolling válida para @",
    "Aucun instantané rolling valide pour @",
    "@ 用の有効な rolling スナップショットがありません",
  ],
  "источник не указал допустимый размер, ETag или CRC32C. Попробуйте позже": [
    "Invalid size, ETag or CRC32C. Retry later.",
    "Tamaño, ETag o CRC32C no válido. Reintenta más tarde.",
    "Taille, ETag ou CRC32C invalide. Réessayez plus tard.",
    "サイズ、ETag または CRC32C が無効です。後で再試行してください。",
  ],
  "@ · снимок блока %d": [
    "@ · snapshot at block $1",
    "@ · instantánea del bloque $1",
    "@ · instantané au bloc $1",
    "@ · ブロック $1 のスナップショット",
  ],
  "сначала проверьте снимок @": [
    "Check the @ snapshot first",
    "Revisa la instantánea de @",
    "Vérifiez d’abord l’instantané @",
    "先に @ のスナップショットを確認してください",
  ],
  "путь для загрузки снимка занят": [
    "Snapshot download path in use",
    "Ruta de descarga ocupada",
    "Chemin de téléchargement occupé",
    "ダウンロード先が使用中です",
  ],
  "переадресация отклонена": [
    "Redirect rejected",
    "Redirección rechazada",
    "Redirection refusée",
    "リダイレクトを拒否しました",
  ],
  "источник загрузки не подтверждён": [
    "Unverified download source",
    "Origen sin verificar",
    "Source de téléchargement non vérifiée",
    "ダウンロード元が未確認です",
  ],
  "не удалось связаться с %s, проверьте подключение": [
    "Cannot reach $1. Check connection.",
    "No se pudo acceder a $1. Revisa la conexión.",
    "$1 inaccessible. Vérifiez la connexion.",
    "$1 にアクセスできません。接続を確認してください。",
  ],
  "%s вернул HTTP %d. Обновите сведения о загрузке": [
    "$1 returned HTTP $2. Refresh download details.",
    "$1 devolvió HTTP $2. Actualiza la descarga.",
    "$1 a renvoyé HTTP $2. Actualisez le téléchargement.",
    "$1 が HTTP $2 を返しました。ダウンロード情報を更新してください。",
  ],
  "размер или контрольная сумма не совпадают. Файл отклонён": [
    "Size or checksum mismatch. File rejected.",
    "Tamaño o suma de verificación incorrectos. Archivo rechazado.",
    "Taille ou somme de contrôle incorrecte. Fichier refusé.",
    "サイズまたはチェックサムが違うためファイルを拒否しました。",
  ],
  "файл на сервере изменился. Обновите сведения о загрузке": [
    "Remote file changed. Refresh download details.",
    "Archivo modificado. Actualiza la descarga.",
    "Fichier distant modifié. Actualisez le téléchargement.",
    "サーバーのファイルが変わりました。ダウンロード情報を更新してください。",
  ],
  "передача прервана. Проверьте сеть и свободное место": [
    "Transfer interrupted. Check network and disk space.",
    "Transferencia interrumpida. Revisa red y espacio.",
    "Transfert interrompu. Vérifiez réseau et espace libre.",
    "転送が中断されました。接続と空き容量を確認してください。",
  ],
  "для установки нужна отдельная папка приложения": [
    "Use a dedicated app folder",
    "Utiliza una carpeta exclusiva para la aplicación",
    "Utilisez un dossier dédié à l’application",
    "アプリ専用のフォルダを使用してください",
  ],
  "Octez не создал хранилище блоков и контекста. Прежняя папка узла сохранена":
    [
      "Octez failed to create storage. Old node folder preserved.",
      "Octez no creó el almacenamiento. Se conservó la carpeta anterior.",
      "Échec de création du stockage. Ancien dossier préservé.",
      "Octez がストレージを作成できません。元のフォルダは保持されています。",
    ],
  "Установите Octez через приложение или проверьте установку octez-node": [
    "Install Octez or check octez-node",
    "Instala Octez o revisa octez-node",
    "Installez Octez ou vérifiez octez-node",
    "Octez をインストールするか octez-node を確認してください",
  ],
  "Файл octez-node недоступен. Проверьте установку": [
    "Install Octez or check octez-node",
    "Instala Octez o revisa octez-node",
    "Installez Octez ou vérifiez octez-node",
    "Octez をインストールするか octez-node を確認してください",
  ],
  "Проверьте версию Octez. Для @ требуется стабильная версия 26.0 или новее": [
    "@ requires stable Octez 26.0 or later",
    "@ requiere Octez estable 26.0 o posterior",
    "@ nécessite Octez stable 26.0 ou ultérieur",
    "@ には安定版 Octez 26.0 以降が必要です",
  ],
  "Не найдены параметры Sapling. Установите полный комплект Octez": [
    "Missing Sapling parameters. Install the full Octez package.",
    "Faltan parámetros Sapling. Instala Octez completo.",
    "Paramètres Sapling absents. Installez Octez au complet.",
    "Sapling パラメータがありません。Octez 一式をインストールしてください。",
  ],
  "Порт узла занят. Проверьте, запущен ли другой экземпляр": [
    "Node port busy. Check for another instance.",
    "Puerto ocupado. Comprueba si hay otro nodo.",
    "Port du nœud occupé. Vérifiez les autres instances.",
    "ポートが使用中です。別のノードを確認してください。",
  ],
  "Недостаточно места для данных узла": [
    "Insufficient disk space for node data",
    "Falta espacio para el nodo",
    "Espace insuffisant pour le nœud",
    "ノード用の空き容量が不足しています",
  ],
  "Другой узел использует эту папку. Остановите его перед запуском": [
    "Another node uses this folder. Stop it first.",
    "Otro nodo usa esta carpeta. Detenlo primero.",
    "Un autre nœud utilise ce dossier. Arrêtez-le d’abord.",
    "他のノードがこのフォルダを使用しています。先に停止してください。",
  ],
  "Недостаточно прав для запуска узла. Проверьте доступ к папке данных": [
    "Check node data folder permissions",
    "Revisa los permisos de la carpeta del nodo",
    "Vérifiez les droits du dossier du nœud",
    "ノード用フォルダの権限を確認してください",
  ],
  "Проверьте права доступа к папке узла": [
    "Check node data folder permissions",
    "Revisa los permisos de la carpeta del nodo",
    "Vérifiez les droits du dossier du nœud",
    "ノード用フォルダの権限を確認してください",
  ],
  "Нет доступа к настройкам узла": [
    "Node settings inaccessible",
    "Configuración del nodo inaccesible",
    "Paramètres du nœud inaccessibles",
    "ノード設定にアクセスできません",
  ],
  "Выберите отдельную папку для данных узла": [
    "Select a dedicated node data folder",
    "Elige una carpeta solo para el nodo",
    "Choisissez un dossier réservé au nœud",
    "ノード専用のフォルダを選択してください",
  ],
  "Папка узла содержит ссылку. Выберите новое расположение": [
    "Node folder contains a link. Choose another.",
    "Hay un enlace en la carpeta. Elige otra.",
    "Dossier contenant un lien. Choisissez-en un autre.",
    "フォルダ内にリンクがあります。別のフォルダを選択してください。",
  ],
  "Настраиваем узел @ с сокращённой историей": [
    "Setting up @ node with limited history",
    "Configurando nodo @ con historial reducido",
    "Configuration du nœud @ à historique réduit",
    "@ ノードを短縮履歴で設定中",
  ],
  "Не удалось настроить сеть @": [
    "Cannot configure @",
    "No se pudo configurar @",
    "Configuration de @ impossible",
    "@ を設定できません",
  ],
  "Создаём сетевой идентификатор. При первом запуске это может занять несколько минут":
    [
      "Creating network identity. Initial setup may take several minutes.",
      "Creando identidad de red. Puede tardar varios minutos.",
      "Création de l’identité réseau. Cela peut prendre quelques minutes.",
      "ネットワーク ID を作成中。初回は数分かかる場合があります",
    ],
  "Не удалось создать сетевой идентификатор": [
    "Cannot create network identity",
    "No se pudo crear la identidad de red",
    "Création de l’identité réseau impossible",
    "ネットワーク ID を作成できません",
  ],
  "Локальные Unix-сокеты недоступны. Octez будет проверять блоки в одном процессе":
    [
      "Unix sockets unavailable. Using single-process block validation.",
      "Sockets Unix no disponibles. Validación en un proceso.",
      "Sockets Unix indisponibles. Validation dans un seul processus.",
      "Unix ソケットを利用できません。単一プロセスでブロックを検証します。",
    ],
  "Запускаем @. Локальный RPC на %s": [
    "Starting @. Local RPC at $1",
    "Iniciando @. RPC local en $1",
    "Démarrage de @. RPC local sur $1",
    "@ を起動中。ローカル RPC $1",
  ],
  "Octez завершил работу. Проверьте свободное место и доступность сети": [
    "Octez stopped. Check disk space and network.",
    "Octez se detuvo. Revisa espacio y conexión.",
    "Octez arrêté. Vérifiez espace et réseau.",
    "Octez が停止しました。空き容量と接続を確認してください。",
  ],
  "Проверьте файл снимка и хеш блока": [
    "Check snapshot file and block hash",
    "Verifica la instantánea y el hash del bloque",
    "Vérifiez l’instantané et le hachage du bloc",
    "スナップショットとブロックハッシュを確認してください",
  ],
  "Импорт доступен только для нового узла": [
    "Import requires a new node",
    "La importación requiere un nodo nuevo",
    "Importation réservée aux nouveaux nœuds",
    "インポートには新規ノードが必要です",
  ],
  "Octez проверяет снимок и пересчитывает хеши блоков": [
    "Octez is verifying the snapshot and recalculating block hashes",
    "Octez verifica la instantánea y recalcula los hashes",
    "Octez vérifie l’instantané et recalcule les hachages",
    "Octez がスナップショットを検証しブロックハッシュを再計算中",
  ],
  "Ошибка импорта снимка. Проверьте его целостность и версию Octez": [
    "Import failed. Check snapshot integrity and Octez version.",
    "Importación fallida. Comprueba la instantánea y la versión de Octez.",
    "Échec de l’importation. Vérifiez l’instantané et la version d’Octez.",
    "インポートに失敗しました。スナップショットと Octez のバージョンを確認してください。",
  ],
  "сеть узла не совпадает с @. Запуск заблокирован": [
    "Node network differs from @. Startup blocked.",
    "La red del nodo no es @. Inicio bloqueado.",
    "Réseau du nœud différent de @. Démarrage bloqué.",
    "ノードが @ と一致しません。起動をブロックしました。",
  ],
  "нет ответа от локального узла Octez": [
    "Local Octez node unresponsive",
    "Nodo local sin respuesta",
    "Nœud local sans réponse",
    "ローカルノードが応答しません",
  ],
  "не удалось проверить данные локального узла": [
    "Cannot verify local node data",
    "No se pudo verificar el nodo local",
    "Vérification du nœud local impossible",
    "ローカルノードを確認できません",
  ],
  "не удалось получить свежий блок @": [
    "Cannot get a recent @ block",
    "No se obtuvo un bloque reciente de @",
    "Bloc récent de @ indisponible",
    "@ の最新ブロックを取得できません",
  ],
  "Требуется личная папка владельца без доступа для остальных пользователей": [
    "Use a private folder accessible only to its owner",
    "Usa una carpeta privada solo accesible por su propietario",
    "Utilisez un dossier accessible uniquement à son propriétaire",
    "所有者だけがアクセスできるフォルダを使用してください",
  ],
  "Защита от сна выключена": [
    "Sleep prevention off",
    "Prevención de suspensión desactivada",
    "Prévention de la veille désactivée",
    "スリープ防止はオフです",
  ],
  "Критический заряд. Подключите питание.": [
    "Battery critical. Connect power.",
    "Batería crítica. Conecta el cargador.",
    "Batterie critique. Branchez le chargeur.",
    "バッテリー残量がわずかです。電源を接続してください。",
  ],
  "Работа от батареи. Подключите питание для защиты от сна.": [
    "On battery. Connect power to prevent sleep.",
    "Con batería. Conecta el cargador para evitar la suspensión.",
    "Sur batterie. Branchez le chargeur pour éviter la veille.",
    "バッテリー使用中。スリープを防ぐには電源を接続してください。",
  ],
  "Источник питания неизвестен. Для стационарного компьютера выберите «Всегда».":
    [
      "Unknown power source. On desktops choose Always.",
      "Alimentación desconocida. En equipos de escritorio elige Siempre.",
      "Alimentation inconnue. Sur un ordinateur fixe, choisissez Toujours.",
      "電源が不明です。デスクトップでは「常に」を選択してください。",
    ],
  "Не удалось запретить автоматический сон. Проверьте настройки питания. Повторим попытку позже.":
    [
      "Cannot prevent sleep. Check power settings. Will retry later.",
      "No se pudo evitar la suspensión. Revisa los ajustes. Se reintentará.",
      "Veille non bloquée. Vérifiez les réglages. Nouvel essai ultérieur.",
      "スリープを防げません。電源設定を確認してください。後で再試行します。",
    ],
  "Сон при бездействии отключён. Закрытие крышки может прервать работу.": [
    "Idle sleep disabled. Closing the lid can interrupt baking.",
    "Suspensión por inactividad desactivada. Cerrar la tapa puede interrumpir el baking.",
    "Veille automatique désactivée. Fermer le capot peut interrompre le baking.",
    "自動スリープを無効にしました。蓋を閉じると動作が中断することがあります。",
  ],
  "управление питанием не поддерживается": [
    "Power management unsupported",
    "Gestión de energía no compatible",
    "Gestion d’alimentation non prise en charge",
    "電源管理に対応していません",
  ],
  "logind не подтвердил блокировку": [
    "logind did not confirm sleep prevention",
    "logind no confirmó el bloqueo de suspensión",
    "Blocage de veille non confirmé par logind",
    "logind がスリープ防止を確認できません",
  ],
  "macOS не подтвердила блокировку": [
    "macOS did not confirm sleep prevention",
    "macOS no confirmó el bloqueo de suspensión",
    "Blocage de veille non confirmé par macOS",
    "macOS がスリープ防止を確認できません",
  ],
  "автозапуск недоступен": [
    "Autostart unavailable",
    "Inicio automático no disponible",
    "Démarrage automatique indisponible",
    "自動起動を利用できません",
  ],
  "не удалось определить папку автозапуска": [
    "Autostart folder not found",
    "Carpeta de inicio no encontrada",
    "Dossier de démarrage introuvable",
    "自動起動フォルダがありません",
  ],
  "неизвестный файл автозапуска": [
    "Unknown or third-party autostart file",
    "Archivo de inicio desconocido o de otra aplicación",
    "Fichier de démarrage inconnu ou tiers",
    "不明または別のアプリの自動起動ファイルです",
  ],
  "файл автозапуска создан другим приложением": [
    "Unknown or third-party autostart file",
    "Archivo de inicio desconocido o de otra aplicación",
    "Fichier de démarrage inconnu ou tiers",
    "不明または別のアプリの自動起動ファイルです",
  ],
  "недопустимый путь к приложению": [
    "Invalid app path",
    "Ruta de aplicación no válida",
    "Chemin d’application invalide",
    "アプリのパスが無効です",
  ],
  "путь содержит знак равенства, недопустимый в записи автозапуска": [
    "Autostart path cannot contain =",
    "La ruta de inicio no admite =",
    "Le chemin de démarrage ne doit pas contenir =",
    "自動起動パスに = は使用できません",
  ],
  "Локальный ключ изменился или недоступен. Проверьте профиль подписанта и перезапустите приложение.":
    [
      "Local key changed or unavailable. Check signer profile and restart.",
      "Clave modificada o no disponible. Revisa el perfil del firmante y reinicia.",
      "Clé modifiée ou indisponible. Vérifiez le profil du signataire et redémarrez.",
      "ローカル鍵が変更されたか利用できません。署名者プロファイルを確認し再起動してください。",
    ],
  "Octez Signer завершил работу или перестал подтверждать ключ. Проверьте журнал подписанта.":
    [
      "Octez Signer stopped or lost key verification. Check signer logs.",
      "Octez Signer detenido o clave sin verificar. Revisa el registro del firmante.",
      "Octez Signer arrêté ou clé non vérifiée. Consultez le journal du signataire.",
      "Octez Signer が停止したか鍵を確認できません。署名者のログを確認してください。",
    ],
  "Не удалось подтвердить состояние узла @ и делегата. Проверьте синхронизацию.":
    [
      "Cannot verify @ node or delegate. Check sync.",
      "No se verificó el nodo @ o el delegado. Revisa la sincronización.",
      "Nœud @ ou délégué non vérifié. Vérifiez la synchronisation.",
      "@ のノードまたはデリゲートを確認できません。同期を確認してください。",
    ],
  "Не удалось проверить Octez Signer. Проверьте установку служб бейкера.":
    [
      "Octez Signer verification failed. Check baker services.",
      "Fallo al verificar Octez Signer. Revisa los servicios.",
      "Octez Signer non vérifié. Vérifiez les services.",
      "Octez Signer を確認できません。サービスを確認してください。",
    ],
  "Порт 127.0.0.1:6732 занят или недоступен. Проверьте, запущен ли другой подписант.":
    [
      "127.0.0.1:6732 unavailable. Check for another signer.",
      "127.0.0.1:6732 no disponible. Comprueba si hay otro firmante.",
      "127.0.0.1:6732 indisponible. Vérifiez les autres signataires.",
      "127.0.0.1:6732 は利用できません。別の署名者を確認してください。",
    ],
  "Профиль занят или недоступен. Проверьте, нет ли другой копии подписанта.": [
    "Profile busy or unavailable. Check for another signer.",
    "Perfil ocupado o no disponible. Comprueba si hay otro firmante.",
    "Profil occupé ou indisponible. Vérifiez les autres signataires.",
    "プロファイルが使用中か利用できません。別の署名者を確認してください。",
  ],
  "Не удалось запустить Octez Signer. Проверьте установку служб бейкера.": [
    "Cannot start Octez Signer. Check baker services.",
    "No se pudo iniciar Octez Signer. Revisa los servicios.",
    "Démarrage d’Octez Signer impossible. Vérifiez les services.",
    "Octez Signer を起動できません。サービスを確認してください。",
  ],
  "Octez Signer не смог открыть ключ. Проверьте пароль ключа и доступность порта 6732.":
    [
      "Key locked. Check password and port 6732.",
      "Clave bloqueada. Revisa contraseña y puerto 6732.",
      "Clé verrouillée. Vérifiez le mot de passe et le port 6732.",
      "鍵を開けません。パスワードとポート 6732 を確認してください。",
    ],
  "Не удалось подтвердить целостность журнала подписанта. Не удаляйте файлы. Проверьте предыдущий сеанс и сохранность профиля.":
    [
      "Signer log integrity unverified. Keep all files. Check previous session and profile integrity.",
      "Registro del firmante sin verificar. Conserva todos los archivos. Revisa la sesión anterior y la integridad del perfil.",
      "Intégrité du journal non vérifiée. Gardez tous les fichiers. Vérifiez la session précédente et le profil.",
      "署名者ログの整合性を確認できません。ファイルを削除せず、前回のセッションとプロファイルを確認してください。",
    ],
  "Подписант не подтвердил публичный ключ. Проверьте octez-signer на 127.0.0.1:6732":
    [
      "Public key unconfirmed. Check octez-signer at 127.0.0.1:6732.",
      "Clave pública sin confirmar. Revisa octez-signer en 127.0.0.1:6732.",
      "Clé publique non confirmée. Vérifiez octez-signer sur 127.0.0.1:6732.",
      "公開鍵が未確認です。127.0.0.1:6732 の octez-signer を確認してください。",
    ],
  "Невозможно подтвердить состояние бейкера. Проверьте журнал подписи и отсутствие другой копии":
    [
      "Baker status unverified. Check signing log and rule out another instance.",
      "Estado del baker sin verificar. Revisa el registro y descarta otra instancia.",
      "État du baker non vérifié. Vérifiez le journal et l’absence d’une autre instance.",
      "ベイカーの状態を確認できません。署名ログを確認し別のインスタンスがないことを確認してください。",
    ],
  "Нужны совместимые octez-client, octez-baker и octez-accuser из одного выпуска Octez 26":
    [
      "Use matching Octez 26 client, baker and accuser binaries",
      "Usa cliente, baker y accuser de la misma versión de Octez 26",
      "Utilisez client, baker et accuser de la même version d’Octez 26",
      "同じ Octez 26 リリースの client、baker、accuser を使用してください",
    ],
  "Подписант требует отдельную авторизацию. Эта конфигурация пока не поддерживается":
    [
      "Separate signer authorization unsupported",
      "Autorización separada del firmante no compatible",
      "Autorisation séparée du signataire non prise en charge",
      "署名者の個別認証には未対応です",
    ],
  "Нет синхронизации с @": [
    "Not synced with @",
    "Sin sincronizar con @",
    "Non synchronisé avec @",
    "@ と未同期です",
  ],
  "Неверные параметры запуска бейкера": [
    "Invalid baker startup parameters",
    "Parámetros del baker no válidos",
    "Paramètres de démarrage du baker invalides",
    "ベイカーの起動引数が無効です",
  ],
  "Нет соединений DAL": [
    "No DAL connections",
    "Sin conexiones DAL",
    "Aucune connexion DAL",
    "DAL 接続がありません",
  ],
  "Синхронизация потеряна. Подписание остановлено": [
    "Sync lost. Signing stopped.",
    "Sin sincronización. Firma detenida.",
    "Synchronisation perdue. Signature arrêtée.",
    "同期が失われました。署名を停止しました。",
  ],
  "Не удалось запустить %s": [
    "Cannot start $1",
    "No se pudo iniciar $1",
    "Impossible de démarrer $1",
    "$1 を起動できません",
  ],
  "Запущены процессы Octez Baker и Accuser. Участие проверяется отдельно.": [
    "Octez Baker and Accuser started. Participation checked separately.",
    "Octez Baker y Accuser iniciados. La participación se verifica por separado.",
    "Octez Baker et Accuser démarrés. Participation vérifiée séparément.",
    "Octez Baker と Accuser が起動しました。参加状況は別途確認します。",
  ],
  "Процесс %s остановился (%s). %s": [
    "$1 stopped ($2). $3",
    "$1 se detuvo ($2). $3",
    "$1 s’est arrêté ($2). $3",
    "$1 が停止しました（$2）。$3",
  ],
  "Нет подтверждения запуска %s за 60 секунд. Проверьте журнал Octez": [
    "$1 did not confirm startup within 60 seconds. Check the Octez log.",
    "$1 no confirmó el inicio en 60 segundos. Revisa el registro de Octez.",
    "$1 n’a pas confirmé son démarrage dans les 60 secondes. Consultez le journal d’Octez.",
    "60 秒以内に $1 の起動を確認できませんでした。Octez のログを確認してください。",
  ],
  "Проверьте историю подписи и второй экземпляр бейкера. Не удаляйте защитные файлы":
    [
      "Check the signing history and look for another running baker. Do not delete the protection files.",
      "Revisa el historial de firmas y comprueba si hay otro baker en ejecución. No elimines los archivos de protección.",
      "Vérifiez l’historique des signatures et si un autre baker est en cours d’exécution. Ne supprimez pas les fichiers de protection.",
      "署名履歴と、別のベイカーが稼働していないかを確認してください。保護ファイルは削除しないでください。",
    ],
  "Освободите место на диске с данными узла": [
    "Free up space on the drive that stores the node data.",
    "Libera espacio en el disco que contiene los datos del nodo.",
    "Libérez de l’espace sur le disque qui contient les données du nœud.",
    "ノードのデータを保存しているディスクの空き容量を増やしてください。",
  ],
  "Достигнут лимит открытых файлов. Проверьте лимиты системы": [
    "Too many files are open. Check the system limits.",
    "Se ha alcanzado el límite de archivos abiertos. Revisa los límites del sistema.",
    "Le nombre maximal de fichiers ouverts est atteint. Vérifiez les limites du système.",
    "同時に開けるファイル数の上限に達しました。システムの制限を確認してください。",
  ],
  "Проверьте права на чтение и запись в папке профиля и доступ к данным узла": [
    "Check read and write permissions for the profile folder and access to the node data.",
    "Comprueba los permisos de lectura y escritura de la carpeta del perfil y el acceso a los datos del nodo.",
    "Vérifiez les droits de lecture et d’écriture du dossier du profil et l’accès aux données du nœud.",
    "プロファイルフォルダの読み書き権限とノードデータへのアクセス権を確認してください。",
  ],
  "Проверьте библиотеки Octez в разделе «Компьютер»": [
    "Check the Octez libraries under Computer.",
    "Revisa las bibliotecas de Octez en Equipo.",
    "Vérifiez les bibliothèques d’Octez dans la rubrique Ordinateur.",
    "「コンピューター」で Octez のライブラリを確認してください。",
  ],
  "Проверьте установку параметров Sapling рядом с узлом Octez": [
    "Check that the Sapling parameters are installed alongside the Octez node.",
    "Comprueba que los parámetros de Sapling estén instalados junto al nodo Octez.",
    "Vérifiez que les paramètres Sapling sont installés avec le nœud Octez.",
    "Sapling パラメータが Octez ノードと一緒にインストールされているか確認してください。",
  ],
  "Сверьте протокол сети и версии узла, бейкера и Accuser": [
    "Check that the node, baker and Accuser versions support the network protocol.",
    "Comprueba que las versiones del nodo, el baker y Accuser admitan el protocolo de la red.",
    "Vérifiez que les versions du nœud, du baker et d’Accuser prennent en charge le protocole du réseau.",
    "ノード、ベイカー、Accuser の各バージョンがネットワークのプロトコルに対応しているか確認してください。",
  ],
  "Проверьте, не занят ли профиль или порт другой копией Octez": [
    "Check whether another instance of Octez is using this profile or port.",
    "Comprueba si otra instancia de Octez usa este perfil o puerto.",
    "Vérifiez si une autre instance d’Octez utilise ce profil ou ce port.",
    "別の Octez プロセスがこのプロファイルまたはポートを使用していないか確認してください。",
  ],
  "Проверьте подписант и соответствие активному ключу консенсуса": [
    "Check the signer and make sure it uses the active consensus key.",
    "Revisa el firmante y comprueba que use la clave de consenso activa.",
    "Vérifiez le signataire et assurez-vous qu’il utilise la clé de consensus active.",
    "署名者の状態と、有効なコンセンサス鍵を使用しているかを確認してください。",
  ],
  "Проверьте доступность RPC и профиль узла DAL": [
    "Check the DAL node’s RPC connection and profile.",
    "Revisa la conexión RPC y el perfil del nodo DAL.",
    "Vérifiez la connexion RPC et le profil du nœud DAL.",
    "DAL ノードの RPC 接続とプロファイルを確認してください。",
  ],
  "Проверьте локальные соединения с узлом, DAL и подписантом": [
    "Check local connections to the Tezos node, DAL node and signer.",
    "Revisa las conexiones locales con el nodo Tezos, el nodo DAL y el firmante.",
    "Vérifiez les connexions locales au nœud Tezos, au nœud DAL et au signataire.",
    "Tezos ノード、DAL ノード、署名者へのローカル接続を確認してください。",
  ],
  "Проверьте пути к данным узла и профилю Octez": [
    "Check the paths to the node data and the Octez profile.",
    "Revisa las rutas de los datos del nodo y del perfil de Octez.",
    "Vérifiez les chemins d’accès aux données du nœud et au profil Octez.",
    "ノードデータと Octez プロファイルのパスを確認してください。",
  ],
  "Служба завершилась после старта. Проверьте журнал Octez": [
    "The service exited after startup. Check the Octez log.",
    "El servicio se cerró después de iniciarse. Revisa el registro de Octez.",
    "Le service s’est arrêté après le démarrage. Consultez le journal d’Octez.",
    "起動後にサービスが終了しました。Octez のログを確認してください。",
  ],
  "Octez не подтвердил запуск. Проверьте журнал службы": [
    "Octez did not confirm startup. Check the service log.",
    "Octez no confirmó el inicio. Revisa el registro del servicio.",
    "Octez n’a pas confirmé le démarrage. Consultez le journal du service.",
    "Octez の起動を確認できませんでした。サービスのログを確認してください。",
  ],
  "Процесс %s остановился. Проверьте совместимость служб и доступность подписанта":
    [
      "$1 stopped. Check service compatibility and signer availability.",
      "$1 se detuvo. Revisa la compatibilidad y el firmante.",
      "$1 arrêté. Vérifiez la compatibilité des services et le signataire.",
      "$1 が停止しました。サービスの互換性と署名者を確認してください。",
    ],
  "Подключение Temple не принимает параметры": [
    "Temple connection takes no parameters",
    "Conectar Temple no requiere parámetros",
    "Connexion à Temple sans paramètres",
    "Temple 接続に引数は不要です",
  ],
  "Не удалось открыть окно уже работающего контроллера": [
    "Cannot open the running controller window",
    "No se pudo abrir la ventana del controlador activo",
    "Impossible d’ouvrir la fenêtre du contrôleur actif",
    "実行中のコントローラーの画面を開けません",
  ],
  "@ требует отдельного активного локального подписанта и актуальной проверки сети":
    [
      "Mainnet requires a separate active local signer and a fresh network check",
      "Mainnet requiere un firmante local activo independiente y una verificación de red reciente",
      "Mainnet exige un signataire local actif distinct et une vérification récente du réseau",
      "Mainnet には独立した稼働中のローカル署名者と直近のネットワーク確認が必要です",
    ],
  "Octez Signer не смог открыть ключ. Проверьте пароль ключа и доступность локального соединения.":
    [
      "Cannot unlock key. Check password and local connection.",
      "No se pudo desbloquear la clave. Revisa la contraseña y la conexión local.",
      "Clé verrouillée. Vérifiez le mot de passe et la connexion locale.",
      "鍵を開けません。パスワードとローカル接続を確認してください。",
    ],
  "Адрес не зарегистрирован как делегат. Для регистрации нужен кошелёк выбранной сети.":
    [
      "Register this address as a delegate with a wallet on the selected network.",
      "Registra esta dirección como delegado con una cartera de la red elegida.",
      "Inscrivez cette adresse comme délégué avec un portefeuille du réseau choisi.",
      "選択したネットワークのウォレットでこのアドレスをデリゲートとして登録してください。",
    ],
  "Адрес не найден. Проверьте адрес и выбранную сеть.": [
    "Address not found. Check address and network.",
    "Dirección no encontrada. Revisa la dirección y la red.",
    "Adresse introuvable. Vérifiez l’adresse et le réseau.",
    "アドレスが見つかりません。アドレスとネットワークを確認してください。",
  ],
  "Локальная нода не подтвердила выбранную сеть": [
    "Local node could not verify the selected network",
    "El nodo local no verificó la red elegida",
    "Le nœud local n’a pas confirmé le réseau choisi",
    "ローカルノードが選択したネットワークを確認できません",
  ],
  "Не удалось подтвердить состояние узла и делегата. Проверьте синхронизацию.":
    [
      "Cannot verify node or delegate. Check sync.",
      "No se verificó el nodo o el delegado. Revisa la sincronización.",
      "Nœud ou délégué non vérifié. Vérifiez la synchronisation.",
      "ノードまたはデリゲートを確認できません。同期を確認してください。",
    ],
  "Не удалось проверить существующую папку подписанта. Файлы сохранены. Проверьте права доступа и профиль подписанта перед повторным запуском.":
    [
      "Cannot verify signer folder. Files preserved. Check profile and permissions before restarting.",
      "No se verificó la carpeta del firmante. Archivos conservados. Revisa permisos y perfil antes de reiniciar.",
      "Dossier du signataire non vérifié. Fichiers préservés. Vérifiez les droits et le profil avant de redémarrer.",
      "署名者フォルダを確認できません。ファイルは保持されています。再起動前に権限とプロファイルを確認してください。",
    ],
  "Не удалось создать защищённую папку соединения с Octez Signer.": [
    "Cannot create a secure connection folder for Octez Signer.",
    "No se creó la carpeta segura de conexión a Octez Signer.",
    "Création du dossier de connexion sécurisé d’Octez Signer impossible.",
    "Octez Signer 用の安全な接続フォルダを作成できません。",
  ],
  "Неизвестный режим настройки": [
    "Unknown setup mode",
    "Modo de configuración desconocido",
    "Mode de configuration inconnu",
    "不明なセットアップモードです",
  ],
  "Подписант не подтвердил публичный ключ. Проверьте Octez Signer": [
    "Public key unconfirmed. Check Octez Signer.",
    "Clave pública sin confirmar. Revisa Octez Signer.",
    "Clé publique non confirmée. Vérifiez Octez Signer.",
    "公開鍵が未確認です。Octez Signer を確認してください。",
  ],
  "Потеряно подтверждение состояния сети. Подписание остановлено": [
    "Network status unverified. Signing stopped.",
    "Estado de red sin verificar. Firma detenida.",
    "État du réseau non vérifié. Signature arrêtée.",
    "ネットワーク状態が未確認です。署名を停止しました。",
  ],
  "Проверьте версию Octez. Требуется стабильная версия 26.0 или новее": [
    "Stable Octez version 26.0 or later required",
    "Se requiere Octez estable 26.0 o posterior",
    "Octez stable 26.0 ou ultérieur requis",
    "安定版 Octez 26.0 以降が必要です",
  ],
  "Проверьте синхронизацию, подключения узла и версию протокола": [
    "Check sync, node connections and protocol version",
    "Revisa la sincronización, conexiones y versión del protocolo",
    "Vérifiez la synchronisation, les connexions et la version du protocole",
    "同期、接続、プロトコルのバージョンを確認してください",
  ],
  "Профиль DAL относится к другой сети. Проверьте папку выбранной сети": [
    "DAL profile belongs to a different network. Check the network folder.",
    "El perfil DAL pertenece a otra red. Revisa la carpeta de la red.",
    "Profil DAL d’un autre réseau. Vérifiez le dossier du réseau.",
    "別のネットワークの DAL プロファイルです。ネットワークフォルダを確認してください。",
  ],
  "Путь к локальному сокету Octez Signer уже занят. Проверьте другой экземпляр подписанта.":
    [
      "Local Octez Signer socket busy. Check for another signer.",
      "Socket local de Octez Signer ocupado. Comprueba si hay otro firmante.",
      "Socket local d’Octez Signer occupé. Vérifiez les autres signataires.",
      "Octez Signer のソケットが使用中です。別の署名者を確認してください。",
    ],
  "Узел вернул неполные данные делегата или сети. Обновите состояние узла": [
    "Incomplete network or delegate data. Refresh node status.",
    "Datos incompletos de la red o delegado. Actualiza el nodo.",
    "Données du réseau ou du délégué incomplètes. Actualisez le nœud.",
    "ネットワークまたはデリゲート情報が不完全です。ノードを更新してください。",
  ],
  "Участие делегата приостановлено": [
    "Delegate participation suspended",
    "Participación del delegado suspendida",
    "Participation du délégué suspendue",
    "デリゲートの参加は停止中です",
  ],
  "сеть узла не совпадает с выбранной. Запуск заблокирован": [
    "Node connected to the wrong network. Startup blocked.",
    "Red del nodo incorrecta. Inicio bloqueado.",
    "Réseau du nœud incorrect. Démarrage bloqué.",
    "ノードのネットワークが一致しません。起動をブロックしました。",
  ],
  "Не удалось показать системное уведомление": [
    "Cannot display the system notification",
    "No se pudo mostrar la notificación del sistema",
    "Notification système indisponible",
    "システム通知を表示できません",
  ],
  "Проверьте выбранный профиль сети": [
    "Check the selected network profile",
    "Revisa el perfil de red elegido",
    "Vérifiez le profil du réseau choisi",
    "選択したネットワークのプロファイルを確認してください",
  ],
  "Не удалось проверить снимок. %w": [
    "Could not verify the snapshot. $1",
    "No se pudo verificar la instantánea. $1",
    "Impossible de vérifier l’instantané. $1",
    "スナップショットを確認できませんでした。$1",
  ],
  "Неизвестный язык": [
    "Unknown language",
    "Idioma desconocido",
    "Langue inconnue",
    "未対応の言語です",
  ],
  "блок %d": ["block $1", "bloque $1", "bloc $1", "ブロック $1"],
  "снимок блока %d": [
    "snapshot at block $1",
    "instantánea del bloque $1",
    "instantané au bloc $1",
    "ブロック $1 のスナップショット",
  ],
};
const patterns = Object.entries(copy)
  .filter(([source]) => /%[dswv]/.test(source))
  .map(([source, values]) => {
    const regex = source
      .split(/(%[dswv])/)
      .map((token) => {
        if (token === "%d") return "(-?\\d+)";
        if (/^%[swv]$/.test(token)) return "(.+?)";
        return token.replace(/[^\p{L}\d_ ]/gu, "\\$&");
      })
      .join("");
    return { re: new RegExp("^" + regex + "$"), values };
  });
function render(text: string, index: number, depth: number): string {
  if (!text || depth > 5 || text.length > 2048 || !/[а-яё]/i.test(text))
    return text;
  const net = text.match(/Mainnet|Shadownet/)?.[0];
  const key = text.trim().replace(/Mainnet|Shadownet/g, "@");
  const apply = (s: string) => (net ? s.replace(/@/g, net) : s);
  const direct = copy[text.trim()] ?? copy[key];
  if (direct) return apply(direct[index]);
  for (const { re, values } of patterns) {
    const match = key.match(re);
    if (match)
      return apply(values[index]).replace(/\$(\d+)/g, (_, n) =>
        render(apply(match[Number(n)] ?? ""), index, depth + 1),
      );
  }
  const parts = text.split(/( [·•] )/);
  if (parts.length > 1)
    return parts.map((s) => render(s, index, depth + 1)).join("");
  if (text.endsWith("."))
    return render(text.slice(0, -1), index, depth + 1).replace(
      /([^。.])$/,
      "$1.",
    );
  return text;
}
export function backend(message: string, lang: string): string {
  const i = ["en", "es", "fr", "ja"].indexOf(lang);
  return i < 0 ? message : render(message, i, 0);
}
