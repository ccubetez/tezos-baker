import type { Language } from "./ru";

const text = {
  payout: [
    "Комиссия за делегирование",
    "Delegation fee",
    "Comisión de delegación",
    "Commission de délégation",
    "委任手数料",
  ],
  local: [
    "Только в профиле",
    "Profile only",
    "Solo en el perfil",
    "Profil uniquement",
    "プロフィールのみ",
  ],
  detail: [
    "Ставка для будущих выплат делегаторам. Хранится на этом компьютере для выбранной сети и адреса. Приложение не отправляет её в сеть и не переводит XTZ.",
    "For future payouts to delegators. Saved on this computer for the selected network and address. The app does not publish this rate or send XTZ.",
    "Para futuros pagos a los delegadores. Se guarda en este equipo para la red y dirección seleccionadas. La aplicación no publica la tarifa ni envía XTZ.",
    "Pour les futurs paiements aux délégants. Le taux est enregistré sur cet ordinateur pour le réseau et l’adresse sélectionnés. L’application ne publie pas ce taux et n’envoie pas de XTZ.",
    "将来の委任者への支払いに使う料率です。選択したネットワークとアドレスごとに、この端末に保存されます。料率の公開や XTZ の送金は行いません。",
  ],
  range: [
    "Укажите от 0 до 100% с точностью до двух знаков.",
    "Enter 0–100% with up to two decimals.",
    "Indica del 0 al 100 % con dos decimales como máximo.",
    "Saisissez un taux de 0 à 100 % avec deux décimales au maximum.",
    "0〜100% の範囲で小数点以下 2 桁まで入力してください。",
  ],
  saved: ["Сохранено", "Saved", "Guardado", "Enregistré", "保存済み"],
  clear: [
    "Убрать ставку",
    "Clear rate",
    "Quitar tarifa",
    "Effacer le taux",
    "設定を解除",
  ],
  none: ["Не задана", "Not set", "Sin definir", "Non définie", "未設定"],
  title: [
    "Стейкеры и делегаторы",
    "Stakers and delegators",
    "Stakers y delegadores",
    "Stakers et délégants",
    "ステーカーと委任者",
  ],
  manage: [
    "К настройкам",
    "View settings",
    "Ver ajustes",
    "Voir les paramètres",
    "設定を見る",
  ],
  deleg: [
    "Делегировано извне",
    "External delegation",
    "Delegación externa",
    "Délégation externe",
    "外部からの委任額",
  ],
  stakers: ["Стейкеры", "Stakers", "Stakers", "Stakers", "ステーカー"],
  delegates: ["Делегаторы", "Delegators", "Delegadores", "Délégants", "委任者"],
  note: [
    "Стейкеры входят в число делегаторов. Ваш адрес исключён из обоих счётчиков.",
    "Stakers count as delegators. Both counts exclude your address.",
    "Los delegadores incluyen a los stakers. Ambos recuentos excluyen tu dirección.",
    "Les stakers font partie des délégants. Les deux décomptes excluent votre adresse.",
    "委任者数にはステーカーも含まれます。自分のアドレスは両方の集計から除外されます。",
  ],
  next: [
    "Изменение в цикле",
    "Change in cycle",
    "Cambio en el ciclo",
    "Changement au cycle",
    "変更予定サイクル",
  ],
  income: [
    "Награды за 7 дней",
    "Rewards over 7 days",
    "Recompensas de 7 días",
    "Récompenses sur 7 jours",
    "過去 7 日間の報酬",
  ],
  own: [
    "Свой стейк",
    "Own stake",
    "Stake propio",
    "Stake personnel",
    "自己ステーク",
  ],
  cut: [
    "Комиссия со стейкеров",
    "Staking commission",
    "Comisión de staking",
    "Commission de staking",
    "ステーキング手数料",
  ],
  gross: [
    "Делегирование до выплат",
    "Delegation before payouts",
    "Delegación antes de pagos",
    "Délégation avant paiements",
    "分配前の委任報酬",
  ],
  grossHint: [
    "Награды за делегирование включают доход от вашего свободного баланса. Сумма к выплате делегаторам здесь не рассчитывается.",
    "Delegation rewards include earnings on your liquid balance. Payouts to delegators are not calculated here.",
    "Las recompensas por delegación incluyen las de tu saldo líquido. Aquí no se calculan los pagos a delegadores.",
    "Les récompenses de délégation incluent celles de votre solde liquide. Les paiements aux délégants ne sont pas calculés ici.",
    "委任報酬にはご自身の利用可能残高に対する報酬も含まれます。委任者への支払額は計算していません。",
  ],
} as const;

export function feeLabels(lang: Language) {
  const i = ({ ru: 0, en: 1, es: 2, fr: 3, ja: 4 } as const)[lang];
  return (key: keyof typeof text) => text[key][i];
}
