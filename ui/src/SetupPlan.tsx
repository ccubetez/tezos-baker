import type { ReactNode } from "react";
import {
  ArrowRight,
  ChevronRight,
  CloudDownload,
  Globe2,
  Layers3,
  Server,
} from "lucide-react";
import { desktopFormat, type Language } from "./ru";
import type { State } from "./wire";
import "./setupPlan.css";

const en = {
  auto: "Automatic setup",
  intro:
    "Review one download plan. The app will install missing Octez components and start syncing. New nodes can use a snapshot.",
  manual: "Step by step",
  genesis: "Sync without a snapshot",
  planning: "Checking components and disk space…",
  planTitle: "Review setup",
  launchTitle: "Start your baker",
  launchHint:
    "Check the delegate address and consensus key. You can start DAL, the local signer and the baker together.",
  confirm: "Set up and sync",
  resume: "The node will resume syncing with its existing data.",
  fromStart: "The node will sync from the first block. This can take longer.",
};

export const setupLabels = {
  en,
  ru: {
    auto: "Автоматическая настройка",
    intro:
      "Подтвердите список загрузок один раз. Приложение установит недостающие компоненты Octez и начнёт синхронизацию. Для нового узла можно использовать снимок.",
    manual: "Настроить по шагам",
    genesis: "Синхронизировать без снимка",
    planning: "Проверяем компоненты и место на диске…",
    planTitle: "План настройки",
    launchTitle: "Запуск бейкера",
    launchHint:
      "Сверьте адрес делегата и ключ консенсуса. Узел DAL, локальный подписант и бейкер можно запустить одной кнопкой.",
    confirm: "Настроить и синхронизировать",
    resume: "Узел продолжит синхронизацию с сохранёнными данными.",
    fromStart:
      "Узел начнёт синхронизацию с первого блока. Это может занять больше времени.",
  },
  es: {
    auto: "Configuración automática",
    intro:
      "Confirma las descargas una sola vez. La aplicación instalará los componentes de Octez que falten e iniciará la sincronización. Los nodos nuevos pueden usar una instantánea.",
    manual: "Configurar paso a paso",
    genesis: "Sincronizar sin instantánea",
    planning: "Comprobando los componentes y el espacio en disco…",
    planTitle: "Revisa la configuración",
    launchTitle: "Inicia tu baker",
    launchHint:
      "Comprueba la dirección del delegado y la clave de consenso. Puedes iniciar el nodo DAL, el firmante local y el baker con un clic.",
    confirm: "Configurar y sincronizar",
    resume: "El nodo reanudará la sincronización con los datos guardados.",
    fromStart:
      "El nodo se sincronizará desde el primer bloque. Esto puede tardar más.",
  },
  fr: {
    auto: "Configuration automatique",
    intro:
      "Validez tous les téléchargements en une fois. L’application installera les composants Octez manquants et lancera la synchronisation. Un nouveau nœud peut utiliser un instantané.",
    manual: "Configurer étape par étape",
    genesis: "Synchroniser sans instantané",
    planning: "Vérification des composants et de l’espace disque…",
    planTitle: "Vérifiez la configuration",
    launchTitle: "Démarrer votre baker",
    launchHint:
      "Vérifiez l’adresse du délégué et la clé de consensus. Vous pouvez démarrer le nœud DAL, le signataire local et le baker en un clic.",
    confirm: "Configurer et synchroniser",
    resume:
      "Le nœud reprendra la synchronisation à partir des données existantes.",
    fromStart:
      "Le nœud se synchronisera depuis le premier bloc. Cela peut prendre plus de temps.",
  },
  ja: {
    auto: "自動セットアップ",
    intro:
      "ダウンロード内容をまとめて確認すると、不足している Octez のコンポーネントがインストールされ、同期が始まります。新しいノードではスナップショットを利用できます。",
    manual: "手順ごとに設定",
    genesis: "スナップショットなしで同期",
    planning: "コンポーネントとディスクの空き容量を確認中…",
    planTitle: "設定内容の確認",
    launchTitle: "ベイカーの起動",
    launchHint:
      "デリゲートのアドレスとコンセンサスキーを確認してください。DAL ノード、ローカル署名サービス、ベイカーをワンクリックで起動できます。",
    confirm: "設定して同期を開始",
    resume: "保存済みのデータを使ってノードの同期を再開します。",
    fromStart: "最初のブロックから同期するため、時間がかかることがあります。",
  },
} satisfies Record<Language, typeof en>;

type Props = {
  s: State;
  busy: boolean;
  confirm: () => void;
  close: () => void;
  power: ReactNode;
};

export function SetupPlan({ s, busy, confirm, close, power }: Props) {
  const plan = s.Offer;
  if (!plan || plan.Kind !== "planSetup" || plan.Libraries) return null;
  const items = plan.Items ?? [];
  const snapshot = items.some((item) => item.Kind === "planSnapshot");
  const net = s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet";
  const { t, storage, gib } = desktopFormat(s.Language, net);
  const labels = setupLabels[s.Language];

  return (
    <div className="setupPlan">
      <dl className="setupSummary">
        <div>
          <dt>{t("network")}</dt>
          <dd className={s.NetworkName}>
            <Globe2 aria-hidden="true" /> {net}
          </dd>
        </div>
        <div>
          <dt>{t("downloadSize")}</dt>
          <dd>{storage(plan.Size)}</dd>
        </div>
        <div>
          <dt>{t("freeDiskSpace")}</dt>
          <dd>{gib(s.Machine.Disk)}</dd>
        </div>
      </dl>
      {items.length > 0 && (
        <ul className="setupDownloads">
          {items.map((item) => {
            const Icon =
              item.Kind === "planNode"
                ? Server
                : item.Kind === "planServices"
                  ? Layers3
                  : CloudDownload;
            return (
              <li key={item.Kind}>
                <Icon aria-hidden="true" />
                <div>
                  {item.Title}
                  {item.Hash && (
                    <details>
                      <summary>
                        <ChevronRight aria-hidden="true" />
                        {t("blockHashVerified")}
                      </summary>
                      <code>{item.Hash}</code>
                    </details>
                  )}
                </div>
                <strong>{storage(item.Size)}</strong>
              </li>
            );
          })}
        </ul>
      )}
      <p>
        {snapshot
          ? t("verifySnapshot")
          : plan.SkipSnapshot
            ? labels.fromStart
            : labels.resume}{" "}
        {t("bakerStaysOff")}
      </p>
      {!s.Config.Consent && (
        <fieldset>
          <legend>{t("preventSleep")}</legend>
          {power}
          <small>{t("leaveYourLaptopLidOpen")}</small>
        </fieldset>
      )}
      <div className="actions">
        <button className="setupCancel" disabled={busy} onClick={close}>
          {t("cancelLabel")}
        </button>
        <button
          className="primary"
          disabled={busy || !plan.Approval}
          onClick={confirm}
        >
          {labels.confirm} <ArrowRight aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}
