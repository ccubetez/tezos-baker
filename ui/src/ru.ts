import type { State } from "./wire";
import { messages } from "./desktopLocales";

export type Language = State["Language"];
export const languages: Record<Language, string> = {
  ru: "Русский",
  en: "English",
  es: "Español",
  fr: "Français",
  ja: "日本語",
};
const locales = {
  ru: "ru-RU",
  en: "en-US",
  es: "es-ES",
  fr: "fr-FR",
  ja: "ja-JP",
};
const column = { ru: 0, en: 1, es: 2, fr: 3, ja: 4 } as const;

export function desktopFormat(
  lang: Language = "ru",
  networkTitle = "Shadownet",
) {
  const locale = locales[lang];
  const t = (
    id: keyof typeof messages,
    ...values: (string | number)[]
  ): string =>
    messages[id][column[lang]]
      .replaceAll("{net}", networkTitle)
      .replace(/\{(\d+)\}/g, (_, i) => String(values[Number(i)]));
  const coin = (value: string) => {
    if (!value) return "—";
    if (!/^\d+(?:\.\d+)?$/.test(value)) return value;
    const [whole, fraction] = value.split(".");
    const separator = (1.1).toLocaleString(locale)[1];
    return (
      BigInt(whole).toLocaleString(locale) +
      (fraction ? separator + fraction : "")
    );
  };
  const titles = [
    t("overview"),
    t("computer"),
    t("baker"),
    t("log"),
    t("settings"),
  ];
  const policies = {
    ac: t("whenPluggedIn"),
    always: t("wheneverTheNodeIsRunning"),
    off: t("allowSleep"),
  };
  const service: Record<string, string> = {
    off: t("stopped"),
    unknown: t("notChecked"),
    waiting: t("connecting"),
    unavailable: t("unavailable"),
    ready: t("ready"),
    starting: t("starting"),
    running: t("running"),
    active: t("active"),
    inactive: t("inactive"),
    none: t("unregistered"),
    failed: t("error"),
  };
  const phases: Record<string, [string, string]> = {
    idle: [t("nodeStopped"), t("startNodeHint")],
    planning: [t("checkingDownload"), t("downloadCheckHint")],
    libraries: [t("installingLibraries"), t("installingLibrariesHint")],
    download: [t("downloadingFiles"), t("downloadHint")],
    import: [t("importingSnapshot"), t("importHint")],
    starting: [t("startingNode"), t("nodeStartupHint")],
    sync: [t("syncing"), t("syncingHint")],
    waiting: [t("lookingForPeers"), t("waitingForPeersHint")],
    ready: [t("nodeSynced"), t("nodeSyncedHint")],
    retry: [t("restarting"), ""],
    reconnect: [t("checkingConnection"), t("reconnectHint")],
    stopping: [t("stoppingNode"), t("stoppingHint")],
    setup: [t("installOctez"), t("installHint")],
    error: [t("actionRequired"), t("nodeErrorHint")],
  };
  function headline(s: State) {
    const k =
      s.Phase === "idle"
        ? s.Problem
          ? "error"
          : s.Version
            ? "idle"
            : "setup"
        : s.Phase === "sync" && s.Node.Peers === 0
          ? "waiting"
          : s.Phase;
    let [title, sub] = phases[k];
    if (k === "stopping" && s.Task !== "node") title = t("finishingTask");
    if (k === "starting" || k === "retry") sub = s.Step || sub;
    if (k === "ready") {
      if (s.ServiceError) {
        title = s.DALFailure ? t("actionRequired") : t("bakerStopped");
        sub = t("nodeErrorHint");
      } else if (s.Baker === "starting") {
        title = t("bakerStarting");
        sub = t("checkingBaker");
      } else if (s.Baker === "running") {
        title = t("bakerRunning");
        sub = s.Report?.next || t("checkingAssignedDuties");
      } else if (s.Report?.evidence) {
        title = t("attestationDetected");
        sub = s.Report.evidence;
      }
    }
    if (k === "idle" && s.Fresh) {
      title = t("quickStart");
      sub = t("snapshotQuickStart");
    } else if (k === "idle" && s.Version) {
      sub = t("resumeOrSnapshot");
    }
    if (s.Phase === "sync" && s.Node.Level === 0) {
      title = t("waitingForTheFirstBlock");
      sub = t("downloadSnapshotHint");
    } else if (k === "sync" && s.Metrics.Remaining === 0) {
      title = t("checkingSync");
      sub = t("waitingForConfirmationFromOctez");
    } else if (k === "sync" && s.Metrics.Speed === 0) {
      sub = t("stalledHint");
    }
    if (k === "download" && s.Task === "planSnapshot")
      title = t("downloadingSnapshot");
    if (k === "starting" && s.Task === "planSnapshot") {
      title = t("preparingSnapshot");
      sub = t("checkingAvailableDiskSpace");
    }
    return { title, sub, k };
  }
  const count = (n: number) => n.toLocaleString(locale);
  const gib = (n: number) =>
    n > 0
      ? (n / (1 << 30)).toLocaleString(locale, { maximumFractionDigits: 1 }) +
        t("suffixGiB")
      : t("noData");
  const size = (n: number) =>
    (n / 1e6).toLocaleString(locale, { maximumFractionDigits: 1 }) +
    t("suffixMB");
  const powerText = (s: State) =>
    (({ ac: t("pluggedIn"), battery: t("onBattery"), unknown: t("noData") })[
      s.Battery.Source
    ] || t("noData")) +
    (s.Battery.Percent >= 0 ? " · " + s.Battery.Percent + "%" : "");

  function storage(bytes: number) {
    if (bytes < 0) return "—";
    if (bytes === 0) return t("zeroBytes");
    const units = [
      t("bytes"),
      t("kibibytes"),
      t("mebibytes"),
      t("gibibytes"),
      t("tebibytes"),
    ];
    const i = Math.min(units.length - 1, Math.floor(Math.log2(bytes) / 10));
    return (
      (bytes / 1024 ** i).toLocaleString(locale, {
        maximumFractionDigits: bytes < 10 * 1024 ** i ? 2 : 1,
      }) +
      " " +
      units[i]
    );
  }
  function eta(seconds: number) {
    if (seconds < 0) return "—";
    if (seconds === 0) return t("done");
    if (seconds < 60) return "≈ " + count(seconds) + t("seconds");
    if (seconds < 3600)
      return "≈ " + count(Math.round(seconds / 60)) + t("minutes");
    if (seconds < 86400) {
      const mins = Math.round(seconds / 60);
      return (
        "≈ " +
        Math.floor(mins / 60) +
        t("hours") +
        (mins % 60 ? " " + (mins % 60) + t("minutes") : "")
      );
    }
    return "≈ " + count(Math.round(seconds / 8640) / 10) + t("days");
  }
  function rate(speed: number) {
    if (speed < 0) return "—";
    return (
      speed.toLocaleString(locale, {
        maximumFractionDigits: speed >= 100 ? 0 : 2,
      }) + t("blocksPerSecond")
    );
  }

  return {
    t,
    locale,
    networkTitle,
    titles,
    policies,
    phases,
    service,
    headline,
    count,
    gib,
    size,
    powerText,
    storage,
    eta,
    rate,
    coin,
  };
}
// Keep defaults for consumers that expect Russian formatting.
export const {
  titles,
  policies,
  phases,
  service,
  headline,
  count,
  gib,
  size,
  powerText,
  storage,
  eta,
  rate,
} = desktopFormat();
