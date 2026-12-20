import React, { useEffect, useRef, useState, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { version } from "../../package.json";
import {
  Bell,
  Vote,
  CalendarDays,
  Users,
  HandCoins,
  ChartNoAxesCombined,
  Activity,
  Stethoscope,
  Languages,
  ListChecks,
  LayoutGrid,
  Monitor,
  Wallet,
  ScrollText,
  Settings,
  BookOpen,
  Power,
  ArrowUpRight,
  Globe2,
  ShieldCheck,
  Sun,
  Moon,
  Play,
  Square,
  Box,
  HardDrive,
  Network,
  Layers3,
  ChevronRight,
  ChevronDown,
  ArrowDownToLine,
  LoaderCircle,
  Check,
  TriangleAlert,
  RefreshCw,
  FolderOpen,
  Server,
  Shield,
  Clock,
  Blocks,
  Zap,
  Copy,
  X,
  Info,
  FileText,
  KeyRound,
  CloudDownload,
  Gauge,
  Database,
  ListEnd,
  Plug,
} from "lucide-react";
import { request, type State } from "./wire";
import { desktopFormat, type Language, languages } from "./ru";
import { backend } from "../messages";
import { Layers } from "./Layers";
import "./style.css";
import "./desktop.css";
import { LanguagePicker } from "./LanguagePicker";
import { Wizard, ActivationStatus } from "./Wizard";
import { SetupPlan, setupLabels } from "./SetupPlan";
import { LedgerPanel, ledgerInProgress, ledgerProblem } from "./Ledger";
import { UnlockSettings, unlockError, unlockPrompt } from "./UnlockSettings";
import {
  QuickLaunch,
  canQuickLaunch,
  launchErrors,
  MAINNET,
  PROTOCOL_026,
  validLocalKey,
  syncedNetwork,
} from "./QuickLaunch";

import { StakingPolicy } from "./StakingPolicy";
import { Updates, updateTitle } from "./Updates";
import {
  Diagnostics,
  DiagnosticBanner,
  diagnosticTitle,
  diagnosticIssues,
} from "./Diagnostics";
import { Watchdog, WatchdogBanner } from "./Watchdog";
import { Payouts, payoutTitle } from "./Payouts";
import { Governance } from "./Governance";
import { EventCenter } from "./EventCenter";
import { eventLabels } from "./eventLocales";
import { governanceLabels } from "./governanceLocales";
import { Delegators } from "./Delegators";
import { delegatorLabels } from "./delegatorLocales";
import { Earnings } from "./Earnings";
import { earningsLabels } from "./earningsLocales";
import { PayoutFee } from "./BakerFees";
import { Dashboard, DashboardMode, RewardSetting } from "./Dashboard";
import { labels } from "./dashboardLocales";

const DesktopContext = React.createContext(desktopFormat());
const initialLanguage =
  (Object.keys(languages) as Language[]).find(
    (lang) => navigator.language?.split("-")[0] === lang,
  ) || "ru";
// Localize presentation fields only. Network IDs, addresses, hashes and command
// parameters must always match the original values checked by the controller.
function displayState(raw: State, lang: Language): State {
  if (lang === "ru") return raw;
  const local = (value: string) => (value ? backend(value, lang) : value);
  const report = raw.Report;
  return {
    ...raw,
    Config: { ...raw.Config, FirstEvidence: local(raw.Config.FirstEvidence) },
    LocalKey: raw.LocalKey && {
      ...raw.LocalKey,
      Message: local(raw.LocalKey.Message),
    },
    Metrics: { ...raw.Metrics, Source: local(raw.Metrics.Source) },
    Report: report && {
      ...report,
      hint: local(report.hint),
      next: local(report.next),
      evidence: local(report.evidence),
      dal: local(report.dal),
    },
    Offer: raw.Offer && {
      ...raw.Offer,
      Title: local(raw.Offer.Title),
      Items: raw.Offer.Items?.map((item) => ({
        ...item,
        Title: local(item.Title),
      })),
    },
    Wallet: raw.Wallet && { ...raw.Wallet, Message: local(raw.Wallet.Message) },
    ProtectionInfo: local(raw.ProtectionInfo),
    DALFailure: local(raw.DALFailure),
    DALInfo: local(raw.DALInfo),
    ManagedSignerInfo: local(raw.ManagedSignerInfo),
    AccountError: local(raw.AccountError),
    ServiceError: local(raw.ServiceError),
    NodeError: local(raw.NodeError),
    Problem: local(raw.Problem),
    Step: local(raw.Step),
    Events: raw.Events.map((event) => ({
      ...event,
      Message: local(event.Message),
    })),
  };
}

function recent(timestamp: string) {
  const age = Date.now() - Date.parse(timestamp);
  return age >= -15000 && age <= 60000;
}

const icons = [
  LayoutGrid,
  Monitor,
  Wallet,
  ScrollText,
  Settings,
  HandCoins,
  Activity,
  ArrowDownToLine,
  Stethoscope,
  ChartNoAxesCombined,
  Users,
  Vote,
  CalendarDays,
];
function Tag({ status, text }: { status: string; text?: string }) {
  const { service } = React.useContext(DesktopContext);
  return (
    <span className={"tag " + status}>
      <i />
      {text || service[status] || status}
    </span>
  );
}
function Row({
  name,
  icon,
  children,
  sub,
}: {
  name: string;
  icon?: ReactNode;
  children: ReactNode;
  sub?: ReactNode;
}) {
  return (
    <div className="row">
      {icon && <span className="rowIcon">{icon}</span>}
      <div className="rowName">
        <b>{name}</b>
        {sub && <small>{sub}</small>}
      </div>
      <div className="value">{children}</div>
    </div>
  );
}
function Notice({
  children,
  info = false,
}: {
  children: ReactNode;
  info?: boolean;
}) {
  return (
    <div role="status" className={"notice" + (info ? " info" : "")}>
      {info ? <Info /> : <TriangleAlert />}
      <div>{children}</div>
    </div>
  );
}
function PublicValue({ label, value }: { label: string; value: string }) {
  const { t } = React.useContext(DesktopContext);
  const field = useRef<HTMLElement>(null);
  const [feedback, show] = useState<"" | "copied" | "copyTheTextManually">("");
  useEffect(() => {
    if (!feedback) return;
    const timer = setTimeout(() => show(""), 3000);
    return () => clearTimeout(timer);
  }, [feedback]);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      show("copied");
    } catch {
      if (field.current)
        window.getSelection()?.selectAllChildren(field.current);
      show("copyTheTextManually");
    }
  }
  return (
    <div className="publicValue">
      <div>
        <small>{label}</small>
        <code ref={field}>{value}</code>
      </div>
      <button
        className="text"
        aria-label={t("copyPrefix") + label.toLowerCase()}
        onClick={copy}
      >
        {feedback === "copied" ? <Check /> : <Copy />}
        <span aria-live="polite">{t(feedback || "copy")}</span>
      </button>
    </div>
  );
}

function ConsensusKey({
  s,
  busy,
  create,
  go,
}: {
  s: State;
  busy: boolean;
  create: () => void;
  go: (page: number) => void;
}) {
  const { t, count } = React.useContext(DesktopContext);
  const ledger = s.Ledger?.Selected;
  const key = s.LocalKey;
  const valid = validLocalKey(key);
  const active =
    syncedNetwork(s) && s.Report?.address === s.Config.Address
      ? s.Report?.consensus
      : "";
  const wallet =
    s.Report?.pending !== undefined
      ? {
          Address: s.Report.address,
          Pending: s.Report.pending,
          PendingCycle: s.Report.pendingCycle,
          Cycle: s.Report.cycle,
        }
      : s.Wallet;
  const pending =
    active &&
    (!wallet?.Address || wallet.Address === s.Config.Address) &&
    /^tz[1-4][1-9A-HJ-NP-Za-km-z]{33}$/.test(wallet?.Pending) &&
    wallet.Pending !== active
      ? wallet.Pending
      : "";
  const awaitingActivation = !!pending && pending === key?.Address;
  const creating = key?.State === "creating";
  const blocked =
    !key || key.State === "blocked" || (key.State === "ready" && !valid);
  const failed = key?.State === "failed";
  const cancelled = key?.State === "none" && !!key.Message;
  const running = s.Task === "node";
  return (
    <section className="panel consensus" aria-labelledby="consensus-heading">
      <div className="line">
        <h3 id="consensus-heading" className="flex">
          <span className="rowIcon">
            <KeyRound />
          </span>
          {t("consensusKey")}
        </h3>
        <div role="status">
          {valid && awaitingActivation ? (
            <Tag status="waiting" text={t("pendingActivation")} />
          ) : valid ? (
            <Tag
              status="active"
              text={ledger ? "Ledger" : t("createdLocally")}
            />
          ) : blocked || failed ? (
            <Tag
              status="failed"
              text={blocked ? t("unavailable") : t("creationFailed")}
            />
          ) : (
            <Tag
              status={creating ? "waiting" : "off"}
              text={
                creating
                  ? t("creating")
                  : cancelled
                    ? t("cancelled")
                    : t("notCreated")
              }
            />
          )}
        </div>
      </div>
      {valid ? (
        <>
          <p>
            {awaitingActivation
              ? t("awaitingKeyActivation")
              : active === key.Address
                ? t("localKeyActive")
                : active
                  ? t("localKeyInactive")
                  : t("localKeyNotVerified")}{" "}
            {active && s.Config.Address !== key.Address
              ? t("keepTheCurrentBakerAddress")
              : t("enterDelegateAddress")}
          </p>
          <PublicValue label={t("publicKey")} value={key.PublicKey} />
          <PublicValue label={t("keyAddress")} value={key.Address} />
          <small>{t(ledger ? "ledgerPaired" : "keyEncrypted")}</small>
        </>
      ) : blocked || ledger ? (
        <Notice>
          {key?.Message || t(ledger ? "ledgerStorage" : "keyBlocked")}
        </Notice>
      ) : (
        <>
          <p>{t("keyPurpose")}</p>
          {failed && <Notice>{key.Message || t("keyRetryHint")}</Notice>}
          {cancelled && <Notice info>{key.Message}</Notice>}
          {!s.LocalServices && !creating ? (
            <>
              <p>
                {running && t("stopBeforeInstall")}
                {t("inComputerInstall")} {s.LocalNode ? "" : t("octezAnd")}
                {t("bakerServices")}
              </p>
              <button onClick={() => go(running ? 0 : 1)}>
                {running ? t("goToOverview") : t("openComputer")}{" "}
                <ChevronRight />
              </button>
            </>
          ) : (
            <>
              {creating ? (
                <p role="status">{key.Message || t("preparingConsensusKey")}</p>
              ) : (
                <p>
                  {s.Machine.OS === "darwin"
                    ? t("keyMacPrompt")
                    : t("keyLinuxPrompt")}{" "}
                  {t("noTemplePassword")}
                </p>
              )}
              <button
                className="primary"
                disabled={busy || creating}
                aria-busy={creating}
                onClick={create}
              >
                {creating ? <LoaderCircle className="spin" /> : <KeyRound />}
                {creating
                  ? t("creatingKey")
                  : failed
                    ? t("tryCreatingTheKeyAgain")
                    : t("createConsensusKey")}
              </button>
            </>
          )}
        </>
      )}
      {pending && (
        <Notice info={awaitingActivation}>
          {!awaitingActivation && (
            <>
              {t("aDifferentKeyIsPending")} {pending}.{" "}
            </>
          )}
          {wallet.PendingCycle > 0
            ? t("activationInCycle", count(wallet.PendingCycle))
            : t("waitingForTheActivationCycle")}
          {wallet.Cycle > 0 && t("lastCheckCycle", count(wallet.Cycle))}
          {awaitingActivation ? t("keyAlreadyAssigned") : t("checkAssignment")}
        </Notice>
      )}
    </section>
  );
}

function Temple({
  wallet,
  address,
  hint,
  busy,
  launch,
}: {
  wallet: State["Wallet"];
  address: string;
  hint: string;
  busy: boolean;
  launch: (onError: (message: string) => void) => void;
}) {
  const { t, networkTitle } = React.useContext(DesktopContext);
  const [error, showError] = useState("");
  const connected =
    wallet?.Connected && !!address && wallet.Address === address;
  const mismatch = wallet?.Connected && !connected;
  return (
    <section className="panel" aria-labelledby="temple-heading">
      <div className="line">
        <h3 id="temple-heading" className="flex">
          <span className="rowIcon">
            <Wallet />
          </span>
          Temple
        </h3>
        <div role="status">
          {mismatch ? (
            <Tag status="failed" text={t("differentAccount")} />
          ) : wallet?.Busy ? (
            <Tag status="waiting" text={t("awaitingSignature")} />
          ) : connected ? (
            <Tag status="active" text={t("connected")} />
          ) : (
            <Tag status="off" text={t("disconnected")} />
          )}
        </div>
      </div>
      <p>{t("chromeOpensForKeyAssignment")}</p>
      {networkTitle === "Mainnet" && (
        <Notice>{t("mainnetWalletWarning")}</Notice>
      )}
      {error ? (
        <Notice>{error}</Notice>
      ) : mismatch ? (
        <Notice>{t("wrongTempleAccountHint")}</Notice>
      ) : wallet?.Message ? (
        <small role="status">{wallet.Message}</small>
      ) : null}
      {hint && <small>{hint}</small>}
      <button
        className="primary"
        disabled={busy || wallet?.Busy || !!hint}
        aria-busy={wallet?.Busy}
        onClick={() => {
          showError("");
          launch(showError);
        }}
      >
        {wallet?.Busy
          ? t("checkTemple")
          : connected
            ? t("openInChrome")
            : t("connectTemple")}
        {wallet?.Busy ? <LoaderCircle className="spin" /> : <ArrowUpRight />}
      </button>
    </section>
  );
}

function Modal({
  title,
  close,
  children,
}: {
  title: string;
  close: () => void;
  children: ReactNode;
}) {
  const { t } = React.useContext(DesktopContext);
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current!;
    d.showModal();
    return () => d.close();
  }, []);
  return (
    <dialog
      ref={ref}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
    >
      <div className="line">
        <h2>{title}</h2>
        <button className="icon" aria-label={t("close")} onClick={close}>
          <X />
        </button>
      </div>
      {children}
    </dialog>
  );
}
function App() {
  const [view, setView] = useState<"auto" | "node" | "monitor">("auto");
  const [switching, setSwitching] = useState("");
  const [riskAccepted, acceptRisk] = useState(false);
  const [raw, set] = useState<State>(),
    [page, setPage] = useState(0),
    [pop, open] = useState(""),
    [problem, notify] = useState(""),
    [busy, wait] = useState(false),
    [lost, offline] = useState(false),
    [quit, end] = useState(false);
  const [eventEntry, setEventEntry] = useState<{
    tab: "inbox" | "calendar";
    nonce: number;
  }>({ tab: "calendar", nonce: 0 });
  function go(index: number) {
    if (index === 12)
      setEventEntry((v) => ({ tab: "calendar", nonce: v.nonce + 1 }));
    setPage(index);
  }
  const [policy, setPolicy] = useState("ac"),
    [addr, address] = useState(""),
    [editingAddress, editAddress] = useState(false),
    [approval, approveIdentity] = useState(""),
    [vote, setVote] = useState("");
  const lang: Language = raw?.Language || (raw ? "ru" : initialLanguage);
  const mainnet = raw?.NetworkName === "mainnet" || raw?.NetworkID === MAINNET;
  const networkTitle = mainnet ? "Mainnet" : "Shadownet";
  const target = mainnet ? "Shadownet" : "Mainnet";
  const fmt = React.useMemo(
    () => desktopFormat(lang, networkTitle),
    [lang, networkTitle],
  );
  const {
    t,
    locale,
    titles: baseTitles,
    policies,
    count,
    gib,
    size,
    headline,
    powerText,
    storage,
    eta,
    rate,
    coin,
  } = fmt;
  const titles = [
    ...baseTitles,
    payoutTitle(lang),
    "Watchdog",
    updateTitle(lang),
    diagnosticTitle(lang),
    earningsLabels(lang)("title"),
    delegatorLabels(lang).title,
    governanceLabels(lang).title,
    eventLabels(lang).title,
  ];
  const s = React.useMemo(
    () => (raw ? displayState(raw, lang) : undefined),
    [raw, lang],
  );
  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);
  const dark = s?.Config.Theme
    ? s.Config.Theme === "dark"
    : matchMedia("(prefers-color-scheme: dark)").matches;
  const showGovernance = page === 11 && raw?.Config.Wizard === "dashboard";
  const showPayouts = page === 5 && raw?.Config.Wizard === "dashboard";
  useEffect(() => {
    if (
      raw?.Updates?.Restart ||
      raw?.Updates?.Task === "octez" ||
      raw?.Updates?.Task === "apply"
    )
      go(7);
  }, [raw?.Updates?.Restart, raw?.Updates?.Task]);
  const issued = useRef(0);
  const applied = useRef(0);
  useEffect(() => {
    document.documentElement.dataset.theme = dark ? "dark" : "light";
  }, [dark]);
  useEffect(() => {
    if (quit || switching) return;
    let alive = true;
    async function check() {
      const n = ++issued.current;
      try {
        const state = await request(undefined, "", showPayouts, showGovernance);
        // Запоздалый опрос не должен отменять результат более свежего запроса.
        if (alive && n > applied.current) {
          applied.current = n;
          set(state);
          offline(false);
        }
      } catch {
        if (alive && n === issued.current) {
          applied.current = n;
          offline(true);
        }
      }
    }
    function refreshVisible() {
      if (!document.hidden) void check();
    }
    check();
    const id = setInterval(check, 1450);
    window.addEventListener("focus", refreshVisible);
    document.addEventListener("visibilitychange", refreshVisible);
    return () => {
      alive = false;
      clearInterval(id);
      window.removeEventListener("focus", refreshVisible);
      document.removeEventListener("visibilitychange", refreshVisible);
    };
  }, [quit, switching, showPayouts, showGovernance]);
  const policyRequested = useRef(false);
  useEffect(() => {
    document.querySelector("main")?.scrollTo(0, 0);
    if (page === 2 && policyRequested.current)
      document
        .querySelector("main .stakingPolicy")
        ?.scrollIntoView({ block: "start" });
    policyRequested.current = false;
  }, [page, view, raw?.Config.Advanced]);
  useEffect(() => {
    setView("auto");
  }, [raw?.Baker, raw?.Config.Address]);

  async function send(
    cmd: string,
    value = "",
    onError: (message: string) => void = notify,
  ) {
    const n = ++issued.current;
    applied.current = n;
    wait(true);
    notify("");
    try {
      const next = await request(cmd, value, showPayouts, showGovernance);
      if (n === applied.current) {
        set(next);
        offline(false);
      }
      if (cmd === "quit") end(true);
      if (cmd === "network") setSwitching(target);
      return true;
    } catch (e) {
      onError(backend((e as Error).message, lang));
      return false;
    } finally {
      wait(false);
    }
  }
  if (quit || !s || lost || switching)
    return (
      <div className="center">
        <img src="/logo.svg" />
        <h2>
          {switching
            ? t("switchingTo", switching)
            : quit
              ? t("sessionEnded")
              : lost
                ? t("controllerUnavailable")
                : t("connectingToController")}
        </h2>
        <p>{lost && !quit && !switching ? t("offlineHint") : ""}</p>
      </div>
    );
  if (s.LanguageRequired && s.Config.Wizard === "welcome")
    return <LanguagePicker initial={lang} busy={busy} send={send} />;
  const { title, sub, k } = headline(s),
    m = s.Machine,
    node = s.Node,
    stats = s.Metrics,
    c = s.Config,
    rep = s.Report;
  const wizard = c.Wizard !== undefined && c.Wizard !== "dashboard";
  const synced = syncedNetwork(s);
  const monitor =
    !!s.Dashboard &&
    !wizard &&
    page === 0 &&
    (view === "monitor" ||
      (view === "auto" &&
        (s.Baker === "running" || (c.WatchOnly && synced && !!c.Address))));
  const db = labels(lang);
  const delegateReady =
    synced &&
    !!c.Address &&
    rep?.address === c.Address &&
    rep.delegate === "active";
  const setupHint = !c.Address
    ? t("saveBakerAddress")
    : !synced
      ? t("waitForNode")
      : !delegateReady
        ? t("needActiveDelegate")
        : !validLocalKey(s.LocalKey)
          ? t("prepareTheConsensusKeyFirst")
          : c.Address === s.LocalKey.Address
            ? t("requireSeparateKey")
            : "";
  const ledger = !!s.Ledger?.Selected;
  const deviceBusy = ledgerInProgress(s.Ledger);
  const deviceProblem = ledger && ledgerProblem(s.Ledger);
  const managed = s.ManagedSigner || "off";
  const managing = managed === "ready" || managed === "starting";
  const unlockLocksAddress =
    !!s.Unlock &&
    (s.Unlock.Mode !== "manual" || s.Unlock.Saved || s.Unlock.RetryDelete);
  const lockAddress =
    ledger ||
    deviceBusy ||
    busy ||
    unlockLocksAddress ||
    !!s.Unlock?.Busy ||
    !!s.PendingAction ||
    s.DAL !== "off" ||
    managing ||
    !!s.Wallet?.Busy;
  const showAddressEditor = !c.Address || editingAddress;
  const activeKeyReady =
    !!rep?.ready &&
    !rep.forbidden &&
    validLocalKey(s.LocalKey) &&
    rep.consensus === s.LocalKey.Address &&
    !rep.pending &&
    rep.pendingCount === 0 &&
    node.Protocol === PROTOCOL_026 &&
    recent(node.HeadTime) &&
    recent(rep.headTime);
  const ledgerReady =
    ledger &&
    !deviceBusy &&
    !deviceProblem &&
    activeKeyReady &&
    !rep?.companion &&
    s.Ledger?.Address === s.LocalKey?.Address &&
    s.Ledger?.PublicKey === s.LocalKey?.PublicKey;
  const signerHint = c.WatchOnly
    ? t("monitoringHint")
    : s.Baker !== "off"
      ? t("stopTheBakerFirst")
      : deviceBusy
        ? t("ledgerChecking")
        : ledger
          ? deviceProblem
            ? t(deviceProblem)
            : setupHint || (ledgerReady ? "" : t("ledgerRequirements"))
          : mainnet && !managing
            ? setupHint ||
              (!activeKeyReady ? t("mainnetSignerRequirements") : "")
            : !managing && s.Signer === "ready"
              ? t("externalSignerReady")
              : managing
                ? ""
                : setupHint;
  const canBake =
    !deviceBusy &&
    (!ledger || (ledgerReady && managed === "ready")) &&
    !s.LaunchStage &&
    !c.WatchOnly &&
    (!mainnet || (activeKeyReady && managed === "ready")) &&
    delegateReady &&
    rep.ready &&
    !!rep.consensus &&
    rep.consensus !== c.Address &&
    rep.companion !== c.Address &&
    s.Signer === "ready" &&
    s.DAL === "ready" &&
    (!managing ||
      (managed === "ready" && rep.consensus === s.LocalKey?.Address));
  const identity =
    (ledger ? `ledger/${s.Ledger?.Scope}/${s.Ledger?.Stage}/` : "") +
    s.NetworkID +
    "/" +
    (pop === "signer"
      ? `signer/${c.Address}/${s.LocalKey?.Address}/${s.LaunchNonce}`
      : `bake/${c.Address}/${rep?.consensus}/${rep?.companion}/${managed}`);
  const checked = approval === identity;
  const setChecked = (value: boolean) => approveIdentity(value ? identity : "");
  const requirements = s.Offer?.Libraries;
  const working = !!s.Task,
    planned = s.Phase === "planning",
    unavailable = busy || planned || working;
  const next = async (cmd: string, v = "") => {
    if (await send(cmd, v)) {
      open("");
      go(0);
    }
  };
  const atZero =
    s.Phase === "sync" && node.ChainID === s.NetworkID && node.Level === 0;
  const freshStart = s.Fresh && !!s.Version;
  const automatic = s.Offer?.Kind === "planSetup";
  const snapshot = s.Offer?.Kind === "planSnapshot";
  const startDirect = () => (c.Consent ? send("start") : open("power"));
  const askStart = () => {
    if (!s.Version) send("planNode");
    else if (freshStart) send("planSnapshot");
    else startDirect();
  };
  const approve = async () => {
    if (!s.Offer) return;
    if (
      (snapshot || automatic) &&
      !c.Consent &&
      !(await send("policy", policy))
    )
      return;
    if (automatic) return next("confirmSetup", s.Offer.Approval);
    await next("confirm", s.Offer.Kind);
  };
  const alternate = !working && !planned && !!s.Version;
  const showBar = !!node.ChainID && (s.Phase === "sync" || s.Phase === "ready");
  const progress = stats.Progress;
  const downloadPercent =
    s.Total > 0 ? Math.min(100, Math.floor((s.Bytes * 100) / s.Total)) : 0;
  const close = () => {
    open("");
    acceptRisk(false);
    notify("");
    if (s.Offer) send("cancelOffer");
  };
  const right = (x: string, fn: () => void) => (
    <button onClick={fn} className="text">
      {x}
      <ChevronRight />
    </button>
  );
  const mode = () => (
    <div className="radioGroup">
      {Object.entries(policies).map(([v, t]) => (
        <label key={v}>
          <input
            type="radio"
            name="power"
            value={v}
            checked={policy === v}
            onChange={() => setPolicy(v)}
          />
          {t}
        </label>
      ))}
    </div>
  );
  const savePower = async () => {
    if (await send("policy", policy)) await next("start");
  };
  const hero = (
    <section className="hero">
      <Layers active={!!node.ChainID} />
      <div className="heroBody">
        <div className="eyebrow">
          <Blocks size={17} />{" "}
          {s.Version ? "OCTEZ " + s.Version : t("localNode")}
        </div>
        <h2 aria-live="polite">{title}</h2>
        {k === "download" ? (
          <div className="barblock">
            <div className="barlabel">
              <span>
                {size(s.Bytes)} {t("ofTotal")} {size(s.Total)}
              </span>
              <b>{downloadPercent}%</b>
            </div>
            <progress
              aria-label={t("fileDownload")}
              value={s.Bytes}
              max={Math.max(s.Total, 1)}
            />
          </div>
        ) : (
          <>
            <p>{sub}</p>
            {showBar && (
              <div className="barblock">
                <div className="barlabel">
                  <span>
                    {progress < 0
                      ? t("networkHeightUnavailable")
                      : t("nodeSync")}
                  </span>
                  <b>{progress < 0 ? "—" : count(progress) + "%"}</b>
                </div>
                {progress >= 0 && (
                  <progress
                    aria-label={t("nodeSync")}
                    value={progress}
                    max={100}
                  />
                )}
              </div>
            )}
          </>
        )}
        <div className="heroActions">
          {atZero && (
            <button
              className="primary white"
              disabled={busy}
              onClick={() => open("switchSnapshot")}
            >
              <CloudDownload />
              {t("useASnapshot")}
            </button>
          )}
          <button
            className={atZero ? "heroLink" : "primary white"}
            disabled={busy || planned || k === "stopping"}
            onClick={working ? () => open("stop") : askStart}
          >
            {planned || k === "stopping" ? (
              <LoaderCircle className="spin" />
            ) : working ? (
              <Square fill="currentColor" />
            ) : freshStart ? (
              <CloudDownload />
            ) : s.Version ? (
              <Play fill="currentColor" />
            ) : (
              <ArrowDownToLine />
            )}
            {planned
              ? t("checking")
              : k === "stopping"
                ? t("stopping")
                : working
                  ? s.Task === "node"
                    ? t("stopNode")
                    : t("cancel")
                  : freshStart
                    ? t("startWithSnapshot")
                    : s.Version
                      ? t("startNode")
                      : t("installOctezLabel")}
          </button>
          {alternate && (
            <button
              className="heroLink"
              disabled={busy}
              onClick={freshStart ? startDirect : () => send("planSnapshot")}
            >
              {freshStart ? (
                t("withoutSnapshot")
              ) : (
                <>
                  <CloudDownload />
                  {t("useASnapshot")}
                </>
              )}
            </button>
          )}
        </div>
      </div>
    </section>
  );
  const nodeState = (
    <Tag
      status={
        node.Synced
          ? "active"
          : working && s.Task === "node"
            ? "waiting"
            : "off"
      }
      text={
        node.Synced
          ? t("synced")
          : s.Task !== "node"
            ? t("stopped")
            : k === "sync"
              ? t("syncing")
              : k === "waiting"
                ? t("findingPeers")
                : k === "stopping"
                  ? t("stoppingLabel")
                  : t("connecting")
      }
    />
  );
  const powerState = (
    <Tag
      status={s.Protection}
      text={
        {
          active: t("enabled"),
          waiting: t("waiting"),
          off: t("disabled"),
          failed: t("unavailable"),
        }[s.Protection]
      }
    />
  );
  const clock = (
    {
      ok: t("verified"),
      check: t("checkTime"),
      unknown: t("noData"),
    } as Record<string, string>
  )[m.Clock];
  const network = (
    {
      ok: t("available"),
      unknown: t("checking"),
      error: t("invalidResponse"),
      offline: t("noResponse"),
    } as Record<string, string>
  )[m.Network];
  const guardInfo = c.Consent
    ? working
      ? s.ProtectionInfo
      : t("configuredPolicy") + policies[c.Policy].toLowerCase() + "."
    : t("policyHint");
  const quickLaunch =
    !wizard && (s.LaunchStage || canQuickLaunch(s, Date.now())) ? (
      <QuickLaunch s={s} send={send} busy={busy}>
        <Row icon={<Wallet />} name={t("publicAddress")} sub={c.Address}>
          {mainnet ? "Mainnet" : "Shadownet"}
        </Row>
        <Row
          icon={<KeyRound />}
          name={ledger ? t("consensusKey") + " · Ledger" : t("consensusKey")}
          sub={s.LocalKey.Address}
        >
          {rep?.consensus === s.LocalKey.Address ? (
            <Tag status="active" />
          ) : (
            <Tag status="unknown" />
          )}
        </Row>
      </QuickLaunch>
    ) : null;
  const launchNotice =
    !quickLaunch && !c.WatchOnly && s.LaunchError && s.Baker === "off" ? (
      <Notice info={s.LaunchError === "cancelled"}>
        {unlockError(s) ||
          t(
            ledger && s.LaunchError === "signer"
              ? "ledgerFailed"
              : launchErrors[s.LaunchError],
          )}
      </Notice>
    ) : null;
  const home = (
    <>
      {hero}
      {ledger && !c.WatchOnly && (deviceProblem || deviceBusy) && (
        <Notice>
          {t(deviceProblem || "ledgerChecking")}{" "}
          {right(t("details"), () => go(2))}
        </Notice>
      )}
      {quickLaunch}
      {launchNotice}
      <ActivationStatus
        s={s}
        lang={lang}
        resume={() => {
          if (!busy) send("wizard", "new");
        }}
      />
      {s.Problem && <Notice>{s.Problem}</Notice>}
      {s.Protection === "failed" && <Notice>{s.ProtectionInfo}</Notice>}
      {s.ServiceError && (
        <Notice>
          {s.ServiceError} {right(t("openLog"), () => go(3))}
        </Notice>
      )}
      <section className="metrics" aria-label={t("nodeMetrics")}>
        {[
          [
            <Box />,
            t("localBlock"),
            node.ChainID ? count(node.Level) : "—",
            t("localBlockHint"),
          ],
          [
            <Globe2 />,
            t("networkHeight"),
            stats.NetworkLevel > 0 ? count(stats.NetworkLevel) : "—",
            stats.Source || t("networkHeightHint"),
          ],
          [
            <Gauge />,
            t("speed"),
            rate(stats.Speed),
            t("averageBlocksProcessedPerSecond"),
          ],
          [<Clock />, t("timeLeft"), eta(stats.ETA), t("etaHint")],
          [
            <Network />,
            t("connections"),
            node.ChainID && node.Peers >= 0 ? count(node.Peers) : "—",
            t("connectionsToOtherNodes"),
          ],
          [
            <ListEnd />,
            t("behindBy"),
            stats.Remaining >= 0
              ? count(stats.Remaining) + t("blocksSuffix")
              : "—",
            t("blocksBehindHint"),
          ],
          [
            <Database />,
            t("nodeData"),
            storage(stats.NodeBytes),
            t("nodeUsageHint"),
          ],
          [
            <HardDrive />,
            t("freeSpace"),
            storage(m.Disk),
            t("nodeFreeSpaceHint"),
          ],
        ].map(([ic, t, v, hint], i) => (
          <div className="metric" key={i} title={String(hint)}>
            <span>
              {ic}
              {t}
            </span>
            <strong>{v}</strong>
          </div>
        ))}
      </section>
      <div className="pair">
        <section className="panel services">
          <div className="line">
            <h3>{t("services")}</h3>
            {right(t("details"), () => go(2))}
          </div>
          <Row icon={<Server />} name={t("tezosNode")}>
            {nodeState}
          </Row>
          <Row icon={<Layers3 />} name={t("dalNode")}>
            <Tag status={s.DAL} />
          </Row>
          {managed !== "off" && (
            <Row icon={<KeyRound />} name={ledger ? "Ledger" : t("signer")}>
              <Tag status={managed} />
            </Row>
          )}
          <Row icon={<ShieldCheck />} name={t("baker")}>
            <Tag status={s.Baker} />
          </Row>
        </section>
        <section className="panel mode">
          <div className="line">
            <h3>{t("sleepProtection")}</h3>
            {powerState}
          </div>
          <p>{guardInfo}</p>
          <div className="subtle flex">
            <Plug />
            {powerText(s)}
          </div>
          {right(t("configureMode"), () => go(4))}
        </section>
      </div>
    </>
  );
  const system = (
    <>
      <section className="panel">
        <div className="line">
          <h3>{t("computerCheck")}</h3>
          <button
            className="text"
            disabled={busy}
            onClick={() => send("check")}
          >
            <RefreshCw /> {t("check")}
          </button>
        </div>
        <Row icon={<Monitor />} name={t("operatingSystem")}>
          {m.OS === "darwin" ? "macOS" : "Linux"} · {m.Arch}
        </Row>
        <Row icon={<Box />} name={t("logicalCores")} sub={t("coresHint")}>
          {count(m.CPU)}
        </Row>
        <Row icon={<Layers3 />} name={t("memory")} sub={t("memoryHint")}>
          {gib(m.Memory)}
        </Row>
        <Row
          icon={<HardDrive />}
          name={t("freeDiskSpace")}
          sub={t("freeSpaceHint")}
        >
          {gib(m.Disk)}
        </Row>
        <Row
          icon={<Globe2 />}
          name={t("publicNetRpc")}
          sub={
            m.Network === "ok"
              ? t("networkIdMatches")
              : t("checkYourConnectionOrRpc")
          }
        >
          {network}
        </Row>
        <Row icon={<Clock />} name={t("systemTime")} sub={t("clockHint")}>
          {clock}
        </Row>
        <Row icon={<Zap />} name={t("power")}>
          {powerText(s)}
        </Row>
      </section>
      {(m.Memory < 16 * 2 ** 30 || m.Disk < 100e9 || m.CPU < 4) && (
        <Notice>{t("systemRequirementsWarning")}</Notice>
      )}
      <section className="panel">
        <h3>{t("dataAndComponents")}</h3>
        <Row
          icon={<FolderOpen />}
          name={t("netFolder")}
          sub={m.Directory + t("folderHint")}
        >
          <button disabled={unavailable} onClick={() => send("choose")}>
            {t("change")}
          </button>
        </Row>
        <Row
          icon={<Server />}
          name="Octez"
          sub={s.Version ? t("version") + s.Version : s.NodeError}
        >
          {s.Updates?.Octez === "available" ? (
            <button onClick={() => go(7)}>
              {updateTitle(lang)} <ChevronRight />
            </button>
          ) : s.LocalNode ? (
            <Tag status="active" text={t("installed")} />
          ) : (
            <button disabled={unavailable} onClick={() => send("planNode")}>
              {s.Version ? t("installInProfile") : t("install")}
            </button>
          )}
        </Row>
        <Row
          icon={<CloudDownload />}
          name={t("networkSnapshot")}
          sub={t("snapshotHint")}
        >
          <button
            disabled={unavailable || !s.Version}
            onClick={() => send("planSnapshot")}
          >
            {t("checkSnapshot")}
          </button>
        </Row>
        <Row
          icon={<Blocks />}
          name={t("bakerServicesLabel")}
          sub={
            s.LocalNode || s.LocalServices
              ? t("servicesList")
              : t("servicesHint")
          }
        >
          {s.LocalServices ? (
            <Tag status="active" text={t("installedLabel")} />
          ) : (
            <button
              disabled={
                unavailable ||
                !s.LocalNode ||
                (!!s.Updates && s.Updates.Octez !== "current")
              }
              onClick={() => send("planServices")}
            >
              {t("install")}
            </button>
          )}
        </Row>
        {working && <small>{t("stopBeforeChange")}</small>}
        {planned && (
          <p>
            <LoaderCircle className="spin" /> {t("planningHint")}
          </p>
        )}
        {s.Problem && <Notice>{s.Problem}</Notice>}
      </section>
    </>
  );
  const dalInfo =
    s.DAL === "ready"
      ? t("readyConnections", count(s.DALPeers)) +
        (s.DALPort ? t("dalPort", s.DALPort) : "")
      : s.DAL === "off"
        ? s.DALFailure
          ? t("nodeStopped")
          : t("dataAvailabilityCheck")
        : s.DALInfo || t("connectingToDal");
  const bakerError =
    s.ServiceError && s.ServiceError !== s.DALFailure
      ? s.ServiceError
      : s.AccountError;
  const baker = (
    <>
      {quickLaunch}
      {launchNotice}
      {c.WatchOnly ? (
        <Notice info>{t("monitoringHint")}</Notice>
      ) : mainnet ? (
        <Notice>{t("mainnetWarning")}</Notice>
      ) : null}
      <section className="panel account">
        <div className="line">
          <h3>{t("bakerAddress")}</h3>
          {!mainnet && !c.WatchOnly && (
            <button className="text" onClick={() => send("link", "faucet")}>
              {t("testCoins")} <ArrowUpRight />
            </button>
          )}
        </div>
        {!c.Address && (
          <p>
            {mainnet || c.WatchOnly
              ? t("enterPublicAddress")
              : t("testAddressHint")}
          </p>
        )}
        {c.Address && (
          <Row name={c.Address}>
            <div className="flex">
              <button
                className="text"
                disabled={lockAddress && !editingAddress}
                onClick={() => {
                  address("");
                  editAddress(!editingAddress);
                }}
              >
                {editingAddress ? t("cancelLabel") : t("edit")}
              </button>
              <button
                disabled={lockAddress}
                onClick={async () => {
                  if (await send("address", "")) {
                    address("");
                    editAddress(false);
                  }
                }}
              >
                {t("remove")}
              </button>
            </div>
          </Row>
        )}
        {s.PendingAction && <Notice>{t("addressLocked")}</Notice>}
        {unlockLocksAddress && <small>{t("unlockAddressHint")}</small>}
        {ledger && <small>{t("ledgerAddressLocked")}</small>}
        {showAddressEditor && (
          <>
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                if (lockAddress || !addr.trim()) return;
                if (await send("address", addr.trim())) {
                  address("");
                  editAddress(false);
                }
              }}
            >
              <input
                type="text"
                autoComplete="off"
                placeholder="tz1… / tz2… / tz3… / tz4…"
                aria-label={t("publicAddress")}
                disabled={lockAddress}
                spellCheck={false}
                value={addr}
                onChange={(e) => address(e.target.value)}
                maxLength={36}
              />
              <button
                className="primary"
                disabled={!addr.trim() || lockAddress}
              >
                {t("save")}
              </button>
            </form>
            <small>{t("neverEnterAPrivateKey")}</small>
          </>
        )}
        {!c.WatchOnly && !mainnet && (showAddressEditor || !delegateReady) && (
          <button className="text" onClick={() => send("link", "account")}>
            {t("howToPrepareAnAddress")} <ArrowUpRight />
          </button>
        )}
      </section>
      {c.Address && <StakingPolicy s={s} busy={busy} send={send} />}
      {c.Address && !c.WatchOnly && (
        <PayoutFee
          key={[s.NetworkID, c.Address, c.PayoutFee, lang].join(":")}
          s={s}
          busy={busy}
          send={send}
        />
      )}
      {!c.WatchOnly && (
        <>
          <LedgerPanel s={s} busy={busy} go={go} send={send} />
          {!deviceBusy && (
            <ConsensusKey
              s={s}
              busy={busy || ledger}
              create={() => send("createConsensusKey")}
              go={go}
            />
          )}
          <div className="setupGrid">
            <Temple
              key={lang + c.Address}
              wallet={s.Wallet}
              address={c.Address}
              hint={setupHint}
              busy={
                busy ||
                deviceBusy ||
                !!deviceProblem ||
                s.PendingAction === "policy"
              }
              launch={(onError) => send("openTemple", "", onError)}
            />
            <section className="panel" aria-labelledby="signer-heading">
              <div className="line">
                <h3 id="signer-heading" className="flex">
                  <span className="rowIcon">
                    <KeyRound />
                  </span>
                  {ledger ? "Ledger · " + t("signer") : t("signer")}
                </h3>
                <div role="status">
                  <Tag status={managed} />
                </div>
              </div>
              <p>
                {ledger
                  ? t("ledgerKeep")
                  : mainnet
                    ? t("mainnetSigner")
                    : managing
                      ? t("signerAccessHint")
                      : t("signerStartupHint")}
              </p>
              {managed === "failed" ? (
                <Notice>
                  {s.ManagedSignerInfo ||
                    t(ledger ? "ledgerFailed" : "signerFailure")}
                </Notice>
              ) : s.ManagedSignerInfo ? (
                <small role="status">{s.ManagedSignerInfo}</small>
              ) : null}
              {signerHint && <small>{signerHint}</small>}
              {!quickLaunch && (
                <UnlockSettings s={s} busy={busy} send={send} compact />
              )}
              {managing ? (
                <button
                  disabled={busy || s.Baker !== "off"}
                  onClick={() => send("stopSigner")}
                >
                  <Square />{" "}
                  {managed === "starting"
                    ? t("cancelStartup")
                    : t("stopSigner")}
                </button>
              ) : (
                <button
                  disabled={
                    busy || !!s.LaunchStage || !!signerHint || !!s.Unlock?.Busy
                  }
                  onClick={() => {
                    setChecked(false);
                    open("signer");
                  }}
                >
                  <Play /> {t(ledger ? "ledgerSign" : "startSigner")}
                </button>
              )}
            </section>
          </div>
        </>
      )}
      <section className="panel">
        <h3>{c.WatchOnly ? t("monitoring") : t("bakingReadiness")}</h3>
        <Row
          icon={<Server />}
          name={t("localNodeLabel")}
          sub={"RPC · 127.0.0.1:" + s.Port}
        >
          {nodeState}
        </Row>
        <Row
          icon={<Wallet />}
          name={t("delegate")}
          sub={
            rep?.hint ||
            (!c.Address
              ? t("addAnAddress")
              : node.Synced
                ? t("fetchingNetworkData")
                : t("waitForSync"))
          }
        >
          <Tag status={rep?.delegate || "unknown"} />
        </Row>
        {rep && (
          <>
            <Row name={t("availableBalance")}>{coin(rep.balance)} XTZ</Row>
            <Row
              name={t("ownStake")}
              sub={t("thresholdPrefix") + coin(rep.minimumStake) + " XTZ"}
            >
              {coin(rep.staked)} XTZ
            </Row>
            <Row
              name={t("bakingPower")}
              sub={t("thresholdPrefix") + coin(rep.minimumPower) + " XTZ"}
            >
              {coin(rep.power)} XTZ
            </Row>
            <Row
              name={t("activeConsensusKeyOnNet")}
              sub={rep.consensus || t("noData")}
            >
              {rep.companion ? t("dalKeyPresent") : ""}
            </Row>
          </>
        )}
        {!c.WatchOnly && (
          <>
            <Row
              icon={<KeyRound />}
              name={t("accessToActiveKey")}
              sub={
                !rep?.ready
                  ? t("checkSignerWhenReady")
                  : managing && rep.consensus !== s.LocalKey?.Address
                    ? t(ledger ? "ledgerInactive" : "keyNotActive")
                    : ledger
                      ? "Ledger · " + t("privateSigner")
                      : mainnet
                        ? t("privateSigner")
                        : "Octez Signer · 127.0.0.1:6732"
              }
            >
              <Tag
                status={s.Signer}
                text={s.Signer === "ready" ? t("keyAvailable") : undefined}
              />
            </Row>
            <Row icon={<Layers3 />} name={t("dalNode")} sub={dalInfo}>
              {s.DAL !== "off" ? (
                <button disabled={busy} onClick={() => send("dalStop")}>
                  {t("stopDal")}
                </button>
              ) : (
                <button
                  disabled={busy || !!s.LaunchStage || !delegateReady}
                  onClick={() => send("dal")}
                >
                  {s.DALFailure ? t("retryDalStartup") : t("startDal")}
                </button>
              )}
            </Row>
            {s.DALFailure && (
              <Notice>
                {s.DALFailure} {right(t("openLog"), () => go(3))}
              </Notice>
            )}
            {!quickLaunch && (
              <Row
                icon={<Shield />}
                name={t("baker")}
                sub={
                  !delegateReady || !rep.ready
                    ? t("waitForStake")
                    : s.DAL !== "ready"
                      ? t("waitForDal")
                      : !canBake
                        ? t("waitForSigner")
                        : t("checkSigningSettingsBeforeStarting")
                }
              >
                {s.Baker !== "off" ? (
                  <button onClick={() => openAction("stopBaker")}>
                    {t("stopBaker")}
                  </button>
                ) : (
                  <button
                    className="primary"
                    disabled={busy || !canBake}
                    onClick={() => {
                      setVote("");
                      acceptRisk(false);
                      setChecked(false);
                      open("bake");
                    }}
                  >
                    {t("startBaker")}
                  </button>
                )}
              </Row>
            )}
          </>
        )}
        {bakerError && (
          <Notice>
            {bakerError}{" "}
            {bakerError === s.ServiceError && right(t("openLog"), () => go(3))}
          </Notice>
        )}
      </section>
      {rep && (
        <section className="panel">
          <h3>{t("addressActivity")}</h3>
          <Row name={t("nextDuty")}>{rep.next || t("noData")}</Row>
          <Row
            name={t("onChainAttestation")}
            sub={t("accordingToTheLocalNode")}
          >
            {rep.evidence || t("noneDetectedYet")}
          </Row>
          {c.FirstEvidence && (
            <Row
              name={t("firstAttestationSeen")}
              sub={t("sinceAddingThisAddress")}
            >
              {c.FirstEvidence}
            </Row>
          )}
          <Row name={t("missedThisCycle")}>
            {rep.missed < 0 ? "—" : count(rep.missed)}
          </Row>
          <Row name={t("dalParticipation")}>{rep.dal || t("noData")}</Row>
        </section>
      )}
      <Notice info>
        {c.WatchOnly
          ? t("monitoring")
          : ledger
            ? t("ledgerKeep")
            : mainnet
              ? t("mainnetSigner")
              : t("testAccountWarning")}{" "}
        <button className="text" onClick={() => send("link", "docs")}>
          {t("tezosGuide")} <ArrowUpRight />
        </button>
      </Notice>
    </>
  );
  const logs = s.Events.map((e) => e.Time + "  " + e.Message).join("\n");
  const journal = (
    <>
      <section className="panel">
        <div className="line">
          <h3>{t("sessionEvents")}</h3>
          <button
            className="text"
            disabled={!logs}
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(logs);
                notify(t("logCopied"));
              } catch {
                open("copy");
              }
            }}
          >
            <Copy /> {t("copy")}
          </button>
        </div>
        {s.Events.length === 0 ? (
          <div className="empty">
            <FileText />
            <h3>{t("noEventsYet")}</h3>
            <p>{t("emptyLogHint")}</p>
          </div>
        ) : (
          [...s.Events].reverse().map(({ Time, Message }, i) => (
            <div className="entry" key={i}>
              <time>{Time}</time>
              <span>{Message}</span>
            </div>
          ))
        )}
      </section>
      <section className="panel">
        <h3>{t("nodeDetails")}</h3>
        <Row name={t("expectedNetwork")}>{s.NetworkID}</Row>
        <Row name={t("networkHeightSource")}>
          {stats.Source || t("noRecentData")}
        </Row>
        <Row name={t("activeNodeFolder")}>{c.NodeFolder || "node"}</Row>
        <Row name={t("nodeResponse")}>{node.ChainID || t("noData")}</Row>
        <Row name={t("currentProtocol")}>{node.Protocol || "—"}</Row>
        <Row name={t("blockTime")}>
          {node.ChainID ? new Date(node.HeadTime).toLocaleString(locale) : "—"}
        </Row>
      </section>
    </>
  );
  const settings = (
    <>
      {s.Dashboard && <RewardSetting s={s} busy={busy} send={send} />}
      <section className="panel">
        <div className="line">
          <h3>{t("sleepProtection")}</h3>
          {powerState}
        </div>
        <p>{t("sleepPolicyHint")}</p>
        <div className="radioGroup">
          {Object.entries(policies).map(([v, t]) => (
            <label key={v}>
              <input
                type="radio"
                name="policy"
                checked={c.Policy === v}
                onChange={() => send("policy", v)}
              />
              {t}
            </label>
          ))}
        </div>
        <small>{guardInfo}</small>
        <Row icon={<Plug />} name={t("power")} sub={t("lowBatteryShutdown")}>
          {powerText(s)}
        </Row>
        <Notice info>{t("sleepWarning")}</Notice>
      </section>
      <section className="panel">
        <h3>{t("application")}</h3>
        <Row
          icon={<Power />}
          name={t("openAtLogin")}
          sub={t(ledger ? "ledgerNoAuto" : "autoStartHint")}
        >
          <button
            className="switch"
            aria-label={t("autoStart")}
            role="switch"
            aria-checked={c.Login}
            disabled={
              busy || deviceBusy || (ledger && !c.Login) || !!s.Unlock?.Busy
            }
            onClick={() => send("login", c.Login ? "off" : "on")}
          >
            <i />
          </button>
        </Row>
        <Row icon={<Moon />} name={t("darkTheme")}>
          <button
            className="switch"
            aria-label={t("darkThemeLabel")}
            role="switch"
            aria-checked={dark}
            onClick={() => send("theme", dark ? "light" : "dark")}
          >
            <i />
          </button>
        </Row>
        <Row
          icon={<Monitor />}
          name={t("runInBackground")}
          sub={t("backgroundHint")}
        >
          <Tag status="active" text={t("enabledLabel")} />
        </Row>
      </section>
      <UnlockSettings s={s} busy={busy} send={send} />
    </>
  );
  const openAction = (name: string) => {
    approveIdentity("");
    acceptRisk(false);
    setVote("");
    notify("");
    open(name);
  };
  const header = (
    <div className="flex desktopTools">
      <button
        className={"net" + (mainnet ? " liveNetwork" : "")}
        title={t("chooseNetwork")}
        aria-haspopup="dialog"
        disabled={busy}
        onClick={() => openAction("net")}
      >
        <Globe2 />
        {networkTitle}
        <ChevronDown />
      </button>
      <label className="desktopLanguage">
        <Languages />
        <select
          aria-label={t("language")}
          value={lang}
          disabled={busy}
          onChange={(e) => send("language", e.target.value)}
        >
          {Object.entries(languages).map(([v, name]) => (
            <option key={v} lang={v} value={v}>
              {name}
            </option>
          ))}
        </select>
        <ChevronDown />
      </label>
      {!wizard && s.Center?.Scope && (
        <button
          data-testid="events-bell"
          className="icon theme centerBell"
          aria-label={eventLabels(lang).open}
          title={eventLabels(lang).open}
          disabled={
            busy ||
            !!s.Updates?.Restart ||
            s.Updates?.Task === "apply" ||
            s.Updates?.Task === "octez"
          }
          onClick={() => {
            setEventEntry((v) => ({ tab: "inbox", nonce: v.nonce + 1 }));
            setPage(12);
            notify("");
          }}
        >
          <Bell />
          {s.Center.Unread > 0 && (
            <span>{s.Center.Unread > 99 ? "99+" : s.Center.Unread}</span>
          )}
        </button>
      )}
      <button
        className="icon theme"
        aria-label={t("switchTheme")}
        disabled={busy}
        onClick={() => send("theme", dark ? "light" : "dark")}
      >
        {dark ? <Sun /> : <Moon />}
      </button>
    </div>
  );
  const message =
    problem && !s.Offer && !pop ? (
      <div className="problem">
        <Notice info={problem === t("logCopied")}>{problem}</Notice>
        <button
          className="icon"
          aria-label={t("close")}
          onClick={() => notify("")}
        >
          <X />
        </button>
      </div>
    ) : null;
  const dashboard = async (index: number) => {
    if (await send("wizard", "dashboard")) go(index);
  };
  const operationPending = !!s.PendingAction || s.Wallet?.Busy;
  const serviceActive =
    working || managing || s.Baker !== "off" || s.DAL !== "off";
  const canSwitch =
    !deviceBusy &&
    !s.Updates?.Task &&
    !s.Updates?.Restart &&
    !operationPending &&
    !s.Unlock?.Busy &&
    !serviceActive &&
    s.Phase === "idle" &&
    s.LocalKey?.State !== "creating";
  return (
    <DesktopContext.Provider value={fmt}>
      <div
        className={
          wizard ? "app desktopWizard" : monitor ? "app db-active" : "app"
        }
      >
        {wizard ? (
          <Wizard
            s={s}
            lang={lang}
            busy={busy}
            send={send}
            open={openAction}
            go={dashboard}
            askStart={askStart}
            canBake={canBake}
            header={header}
            problem={message}
          />
        ) : (
          <>
            <aside>
              <div className="brand">
                <img src="/logo.svg" />
                <span>Tezos Baker</span>
              </div>
              <nav>
                {[0, 12, 1, 2, 10, 9, 5, 11, 6, 8, 7, 3, 4].map((i) => {
                  const label = titles[i];
                  const Icon = icons[i];
                  return (
                    <button
                      key={i}
                      data-page={i}
                      aria-current={page === i ? "page" : undefined}
                      data-testid={
                        i === 12
                          ? "events-nav"
                          : i === 11
                            ? "governance-nav"
                            : i === 10
                              ? "delegators-nav"
                              : i === 8
                                ? "diagnostic-nav"
                                : i === 9
                                  ? "earnings-nav"
                                  : undefined
                      }
                      disabled={
                        i !== 7 &&
                        (!!s.Updates?.Restart ||
                          s.Updates?.Task === "apply" ||
                          s.Updates?.Task === "octez")
                      }
                      className={page === i ? "selected" : ""}
                      onClick={() => {
                        if (i === 0) setView("auto");
                        go(i);
                        notify("");
                      }}
                    >
                      <Icon />
                      <span>{label}</span>
                      {i === 8 && diagnosticIssues(s).length > 0 && (
                        <i className="updateDot diag-dot" aria-hidden="true" />
                      )}
                      {i === 7 &&
                        (s.Updates?.Latest ||
                          s.Updates?.Octez === "available" ||
                          s.Updates?.Error) && (
                          <i className="updateDot" aria-hidden="true" />
                        )}
                    </button>
                  );
                })}
                <button
                  className="setupGuide"
                  disabled={
                    busy ||
                    deviceBusy ||
                    !!s.Updates?.Restart ||
                    s.Updates?.Task === "apply" ||
                    s.Updates?.Task === "octez"
                  }
                  onClick={() =>
                    send("wizard", c.WatchOnly ? "existing" : "new")
                  }
                >
                  <ListChecks />
                  <span>{t("setupGuide")}</span>
                </button>
              </nav>
              <div className="sideEnd">
                <button onClick={() => send("link", "docs")}>
                  <BookOpen />
                  <span>{t("guide")}</span>
                  <ArrowUpRight className="ext" />
                </button>
                <button onClick={() => open("exit")}>
                  <Power />
                  <span>{t("stopAndQuit")}</span>
                </button>
                <div className="version">Tezos Baker · v{version}</div>
              </div>
            </aside>
            <main>
              <div className="content">
                <header className="line desktopHeader">
                  <div className="db-heading">
                    <h1>{titles[page]}</h1>
                    {page === 0 && <WatchdogBanner s={s} go={go} />}
                    {monitor ? (
                      <DashboardMode s={s} busy={busy} send={send} />
                    ) : page === 0 &&
                      s.Dashboard &&
                      c.Address &&
                      !s.LaunchStage ? (
                      <button
                        className="text"
                        onClick={() => setView("monitor")}
                      >
                        {db("monitor")} <ChevronRight />
                      </button>
                    ) : null}
                  </div>
                  {header}
                </header>
                {message}
                {page === 0 && <DiagnosticBanner s={s} go={go} />}
                {c.WatchOnly && page !== 2 && (
                  <Notice info>{t("monitoringHint")}</Notice>
                )}
                {page === 12 ? (
                  <EventCenter
                    key={s.Center?.Scope + ":" + eventEntry.nonce}
                    initialTab={eventEntry.tab}
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                  />
                ) : page === 11 ? (
                  <Governance
                    key={c.Network + ":" + c.Address}
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                  />
                ) : page === 10 ? (
                  <Delegators
                    key={c.Network + ":" + c.Address}
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                    editPolicy={() => {
                      policyRequested.current = true;
                      go(2);
                    }}
                  />
                ) : page === 9 ? (
                  <Earnings
                    key={c.Network + ":" + c.Address}
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                  />
                ) : page === 8 ? (
                  <Diagnostics
                    key={c.Network + ":" + c.Address}
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                    titles={titles}
                  />
                ) : page === 7 ? (
                  <Updates
                    key={c.Network}
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                  />
                ) : monitor ? (
                  <Dashboard
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                    stop={() => openAction("stopBaker")}
                    nodePanel={() => setView("node")}
                  />
                ) : page === 6 ? (
                  <Watchdog
                    key={c.Network + ":" + c.Address}
                    s={s}
                    busy={busy}
                    send={send}
                    go={go}
                  />
                ) : page === 5 ? (
                  s.Payouts ? (
                    <Payouts
                      key={c.Network + ":" + c.Address}
                      s={s}
                      busy={busy}
                      send={send}
                      go={go}
                    />
                  ) : (
                    <p role="status">{t("waiting")}</p>
                  )
                ) : (
                  [home, system, baker, journal, settings][page]
                )}
              </div>
            </main>
          </>
        )}
        {(pop || s.Offer) && (
          <Modal
            title={
              s.Offer
                ? requirements
                  ? requirements.Brew
                    ? t("octezLibraries")
                    : t("installHomebrew")
                  : automatic
                    ? setupLabels[lang].planTitle
                    : snapshot
                      ? t("netSnapshot")
                      : t("confirmDownload")
                : (
                    {
                      power: t("sleepProtection"),
                      switchSnapshot: t("switchToASnapshot"),
                      net: t("networkSelection"),
                      stop:
                        s.Task === "node"
                          ? t("stopTheNode")
                          : t("cancelTheTask"),
                      exit: t("stopAndQuitLabel"),
                      copy: t("sessionLog"),
                      signer: t(ledger ? "ledgerSign" : "startOctezSigner"),
                      bake: t("startTheBaker"),
                      stopBaker: t("stopBaker"),
                    } as Record<string, string>
                  )[pop]
            }
            close={close}
          >
            {s.Offer && requirements ? (
              <>
                <p>
                  {requirements.Brew
                    ? t("installLibrariesHint")
                    : t("homebrewMissing")}
                </p>
                <div className="packages" aria-label={t("missingLibraries")}>
                  {requirements.Missing.map((name) => (
                    <code key={name}>{name}</code>
                  ))}
                </div>
                {requirements.Brew ? (
                  <>
                    <Notice info>{t("sharedLibrariesHint")}</Notice>
                    <div className="actions">
                      <button onClick={close} disabled={busy}>
                        {t("cancelLabel")}
                      </button>
                      <button
                        className="primary"
                        disabled={busy}
                        onClick={() =>
                          next("installLibraries", s.Offer!.Approval)
                        }
                      >
                        {t("installLibraries")}
                      </button>
                    </div>
                  </>
                ) : (
                  <>
                    <p>
                      {m.Arch === "arm64"
                        ? t("appleSiliconInstaller")
                        : t("intelInstaller")}
                    </p>
                    <button
                      className="text"
                      disabled={busy}
                      onClick={() =>
                        send(
                          "link",
                          m.Arch === "arm64" ? "brewPackage" : "brew",
                        )
                      }
                    >
                      {m.Arch === "arm64"
                        ? t("openInstallerPage")
                        : t("openHomebrewWebsite")}
                      <ArrowUpRight />
                    </button>
                    <button
                      className="primary"
                      disabled={busy}
                      onClick={async () => {
                        const o = s.Offer!;
                        if (!automatic) return send(o.Kind);
                        if (await send("cancelOffer"))
                          await send(
                            "planSetup",
                            o.SkipSnapshot ? "genesis" : "",
                          );
                      }}
                    >
                      <RefreshCw /> {t("checkAgain")}
                    </button>
                  </>
                )}
              </>
            ) : automatic ? (
              <SetupPlan
                s={s}
                busy={busy}
                confirm={approve}
                close={close}
                power={mode()}
              />
            ) : s.Offer ? (
              <>
                <p>{s.Offer.Title}</p>
                <Row name={t("downloadSize")}>{size(s.Offer.Size)}</Row>
                <Row name={t("freeDiskSpace")}>{gib(m.Disk)}</Row>
                {s.Offer.Hash && (
                  <details>
                    <summary>
                      <ChevronRight aria-hidden="true" />
                      {t("blockHashVerified")}
                    </summary>
                    <small>{s.Offer.Hash}</small>
                  </details>
                )}
                {snapshot ? (
                  <>
                    <p>
                      {t("verifySnapshot")} {!s.Fresh && t("oldDatabaseKept")}
                      {t("bakerStaysOff")}
                    </p>
                    {!c.Consent && (
                      <>
                        <h3>{t("preventSleep")}</h3>
                        {mode()}
                        <small>{t("leaveYourLaptopLidOpen")}</small>
                      </>
                    )}
                  </>
                ) : (
                  <p>{t("verifyFiles")}</p>
                )}
                <button disabled={busy} className="primary" onClick={approve}>
                  {snapshot ? (
                    <>
                      <CloudDownload />
                      {t("downloadAndStartNode")}
                    </>
                  ) : (
                    t("downloadAndInstall")
                  )}
                </button>
              </>
            ) : pop === "stopBaker" ? (
              <>
                <p>{db("confirm")}</p>
                <div className="actions">
                  <button onClick={close}>{t("cancelLabel")}</button>
                  <button
                    className="primary"
                    disabled={busy || s.Baker === "off"}
                    onClick={() => next("bakeStop")}
                  >
                    {t("stopBaker")}
                  </button>
                </div>
              </>
            ) : pop === "switchSnapshot" ? (
              <>
                <p>{t("confirmSnapshot")}</p>
                <div className="actions">
                  <button disabled={busy} onClick={close}>
                    {t("cancelLabel")}
                  </button>
                  <button
                    className="primary"
                    disabled={busy}
                    onClick={() => next("switchSnapshot")}
                  >
                    {t("stopAndCheck")}
                  </button>
                </div>
              </>
            ) : pop === "power" ? (
              <>
                <p>{t("sleepPolicy")}</p>
                {mode()}
                <Notice info>
                  {t("startupWarning")} {gib(m.Disk)}.
                </Notice>
                <button className="primary" disabled={busy} onClick={savePower}>
                  {t("applyAndStart")}
                </button>
              </>
            ) : pop === "net" ? (
              <>
                <Row name={t("network")} sub={s.NetworkID}>
                  {networkTitle}
                </Row>
                <p>{t("switchHint")}</p>
                {mainnet ? (
                  <Notice info>{t("testnetInfo")}</Notice>
                ) : (
                  <Notice>{t("mainnetWarning")}</Notice>
                )}
                {!mainnet && (
                  <button
                    className="text"
                    onClick={() => send("link", "network")}
                  >
                    {t("moreOnTeztnets")} <ArrowUpRight />
                  </button>
                )}
                {operationPending ? (
                  <Notice>{t("waitForOperation")}</Notice>
                ) : serviceActive ? (
                  <>
                    <Notice>{t("stopBeforeSwitch")}</Notice>
                    <button
                      disabled={busy || s.Phase === "stopping"}
                      onClick={() => openAction("stop")}
                    >
                      <Square />
                      {s.Task === "node" ? t("stopNode") : t("stop")}
                    </button>
                  </>
                ) : !canSwitch ? (
                  <Notice info>{t("waitForTask")}</Notice>
                ) : (
                  <>
                    {!mainnet && (
                      <label>
                        <input
                          type="checkbox"
                          checked={riskAccepted}
                          onChange={(e) => acceptRisk(e.target.checked)}
                        />
                        {t("mainnetConsent")}
                      </label>
                    )}
                    <div className="actions">
                      <button onClick={close}>{t("cancelLabel")}</button>
                      <button
                        className="primary"
                        disabled={busy || (!mainnet && !riskAccepted)}
                        onClick={() => send("network", target.toLowerCase())}
                      >
                        {t("switchTo", target)}
                      </button>
                    </div>
                  </>
                )}
              </>
            ) : pop === "copy" ? (
              <textarea
                readOnly
                value={logs}
                onFocus={(e) => e.target.select()}
              />
            ) : pop === "signer" ? (
              <>
                <p>
                  {networkTitle} · {c.Address}
                </p>
                <div className="publicValue">
                  <div>
                    <small>
                      {ledger
                        ? "Ledger · " + t("keyAddress")
                        : t("localConsensusKeyAddress")}
                    </small>
                    <code>
                      {validLocalKey(s.LocalKey)
                        ? s.LocalKey.Address
                        : t("unavailable")}
                    </code>
                  </div>
                </div>
                <Notice>
                  {mainnet
                    ? t("mainnetWarning")
                    : ledger
                      ? t("ledgerBakingWarning")
                      : t("signerWarning")}
                </Notice>
                {ledger ? (
                  <p>{t("ledgerKeep")}</p>
                ) : (
                  mainnet && <p>{t("mainnetSigner")}</p>
                )}
                <p>{unlockPrompt(s)}</p>
                <label>
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={(e) => setChecked(e.target.checked)}
                  />
                  {ledger
                    ? t("ledgerLaunchConsent")
                    : mainnet
                      ? t("mainnetSignerConsent")
                      : t("signerConsent")}
                </label>
                {signerHint && <Notice>{signerHint}</Notice>}
                <button
                  className="primary"
                  disabled={
                    busy ||
                    !checked ||
                    !!signerHint ||
                    managing ||
                    !!s.Unlock?.Busy
                  }
                  onClick={async () => {
                    if (await send("startSigner", "confirmed")) open("");
                  }}
                >
                  {t(ledger ? "ledgerSign" : "startOctezSignerLabel")}
                </button>
              </>
            ) : pop === "bake" ? (
              <>
                <p>
                  {networkTitle} · {c.Address}
                </p>
                <div className="publicValue">
                  <div>
                    <small>{t("activeConsensusKey")}</small>
                    <code>{rep?.consensus || t("unavailable")}</code>
                  </div>
                </div>
                {mainnet && <Notice>{t("mainnetWarning")}</Notice>}
                <p>
                  {ledger
                    ? t("ledgerBakingWarning")
                    : mainnet
                      ? t("mainnetBakingWarning")
                      : t("bakingWarning")}
                </p>
                <p>{t("liquidityBakingVote")}</p>
                <select
                  aria-label={t("vote")}
                  value={vote}
                  onChange={(e) => setVote(e.target.value)}
                >
                  <option value="">{t("selectVote")}</option>
                  <option value="pass">{t("abstain")}</option>
                  <option value="on">{t("for")}</option>
                  <option value="off">{t("against")}</option>
                </select>
                <label>
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={(e) => setChecked(e.target.checked)}
                  />
                  {managing ? t("managedConsent") : t("externalConsent")}
                </label>
                {mainnet && (
                  <label>
                    <input
                      type="checkbox"
                      checked={riskAccepted}
                      onChange={(e) => acceptRisk(e.target.checked)}
                    />
                    {t("mainnetConsent")}
                  </label>
                )}
                {!canBake && <Notice>{t("conditionsChanged")}</Notice>}
                <button
                  disabled={
                    busy ||
                    !vote ||
                    !checked ||
                    !canBake ||
                    s.Baker !== "off" ||
                    (mainnet && !riskAccepted)
                  }
                  className="primary"
                  onClick={() => next("bake", "confirmed:" + vote)}
                >
                  {t("startBaker")}
                </button>
              </>
            ) : (
              <>
                <p>
                  {s.Task === "planSnapshot"
                    ? t("stopSnapshotHint")
                    : s.Task === "libraries"
                      ? t("stopHomebrewHint")
                      : working
                        ? t("stopServicesWarning")
                        : t("quitHint")}
                </p>
                {s.Task === "node" && (
                  <p>
                    {mainnet || ledger
                      ? t("stopLocalSignerHint")
                      : t("stopSignerHint")}
                  </p>
                )}
                <div className="actions">
                  <button onClick={close}>{t("cancelLabel")}</button>
                  <button
                    className="primary"
                    disabled={busy}
                    onClick={async () => {
                      if (await send(pop === "exit" ? "quit" : "stop"))
                        open("");
                    }}
                  >
                    {pop === "exit" ? t("stopAndQuit") : t("stop")}
                  </button>
                </div>
              </>
            )}
            {problem && <Notice>{problem}</Notice>}
          </Modal>
        )}
      </div>
    </DesktopContext.Provider>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
