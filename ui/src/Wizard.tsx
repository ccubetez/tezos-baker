import { useEffect, useState, type ReactNode } from "react";
import {
  AlertTriangle,
  ArrowRight,
  Bell,
  Blocks,
  Box,
  Check,
  CheckCheck,
  ChevronRight,
  Clock3,
  Coins,
  Eye,
  Globe2,
  HardDrive,
  Info,
  KeyRound,
  Layers3,
  Monitor,
  Plug,
  FolderOpen,
  Network,
  Power,
  ScrollText,
  Server,
  ShieldCheck,
  Wallet,
  type LucideIcon,
} from "lucide-react";
import type { State } from "./wire";

import { desktopFormat } from "./ru";
import { Layers } from "./Layers";
import { deriveStep, estimateActivation, fresh, steps } from "./wizardFlow";
import { en, ru } from "./wizardText";
import { es } from "./wizardEs";
import { fr } from "./wizardFr";
import { ja } from "./wizardJa";
import { StakingPolicy } from "./StakingPolicy";
import { LedgerPanel, ledgerInProgress, ledgerProblem } from "./Ledger";
import {
  QuickLaunch,
  canQuickLaunch,
  launchErrors,
  PROTOCOL_026,
} from "./QuickLaunch";
import { setupLabels } from "./SetupPlan";
import { UnlockSettings, unlockPrompt } from "./UnlockSettings";
import { updateTitle } from "./updateLocales";
import "./wizard.css";

type Props = {
  s: State;
  lang: State["Language"];
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
  open: (modal: string) => void;
  go: (page: number) => void;
  askStart: () => void;
  canBake: boolean;
  header: ReactNode;
  problem: ReactNode;
};
function Row({
  icon: Icon,
  label,
  sub,
  children,
}: {
  icon: LucideIcon;
  label: string;
  sub?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="wizRow">
      <Icon />
      <div>
        {label}
        {sub && <small>{sub}</small>}
      </div>
      <strong>{children}</strong>
    </div>
  );
}
function badge(text: string) {
  return (
    <span className="wizBadge">
      <Check />
      {text}
    </span>
  );
}

const wizardWords = { ru, en, fr, es, ja };
export function ActivationStatus({
  s,
  lang,
  resume,
}: {
  s: State;
  lang: State["Language"];
  resume: () => void;
}) {
  const r = s.Report,
    t = wizardWords[lang],
    now = Date.now();
  if (
    !r ||
    s.Config.WatchOnly ||
    r.address !== s.Config.Address ||
    s.LocalKey?.State !== "ready" ||
    s.Node.ChainID !== s.NetworkID ||
    !s.Node.Synced ||
    s.Phase !== "ready" ||
    !fresh(s.Node.HeadTime, now) ||
    !fresh(r.headTime, now)
  )
    return null;
  const matching =
    !!r.pending && r.pendingCount === 1 && r.pending === s.LocalKey.Address;
  const active = s.Notification && r.consensus === s.LocalKey.Address;
  if (!matching && !active) return null;
  const clock = matching ? estimateActivation(r, now) : null;
  return (
    <div className="wizSummary">
      <Clock3 />
      <div>
        {matching ? t.timer : t.activated}
        {matching && (
          <small>
            {t.cycle} {r.cycle} → {r.pendingCycle}
          </small>
        )}
      </div>
      <strong>{matching ? (clock?.clock ?? t.await) : ""}</strong>
      <button onClick={resume}>
        {t.next}
        <ChevronRight />
      </button>
    </div>
  );
}

export function Wizard({
  s,
  lang,
  busy,
  send,
  open,
  go,
  askStart,
  canBake,
  header,
  problem,
}: Props) {
  const [now, setTime] = useState(Date.now),
    [address, enter] = useState(""),
    [edit, setEdit] = useState(false),
    [manual, setManual] = useState(false);
  useEffect(() => {
    const timer = setInterval(() => setTime(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const t = wizardWords[lang],
    c = s.Config,
    r = s.Report,
    k = s.LocalKey,
    watch = c.WatchOnly,
    main = s.NetworkName === "mainnet",
    net = main ? "Mainnet" : "Shadownet";
  const {
    t: tr,
    locale,
    count,
    coin,
    storage,
    service,
    phases,
    eta,
    rate,
    powerText,
  } = desktopFormat(lang, net);
  const xtz = (v: string) => (v ? coin(v) + " XTZ" : "—");
  const labels = setupLabels[lang];
  const ledger = !!s.Ledger?.Selected;
  const deviceBusy = ledgerInProgress(s.Ledger);
  const deviceProblem = ledger && ledgerProblem(s.Ledger);
  const hardwareMismatch =
    ledger && (s.Node.Protocol !== PROTOCOL_026 || !!r?.companion);
  const signerTitle = ledger ? "Ledger · " + tr("signer") : t.signer;
  const updateNeeded =
    s.LocalNode && !s.LocalServices && s.Updates?.Octez === "available";
  const mode = deriveStep(s, now),
    canSetup =
      !updateNeeded &&
      !watch &&
      !s.Task &&
      s.Phase === "idle" &&
      ["install", "servicesInstall", "snapshot"].includes(mode),
    quick =
      !watch &&
      (!!s.LaunchStage ||
        (["start", "dal", "signer", "launch"].includes(mode) &&
          canQuickLaunch(s, now))),
    n = mode === "previous" && s.PendingAction === "bind" ? 5 : steps[mode],
    names = watch
      ? [t.computer, t.node, t.account]
      : [t.computer, t.node, t.account, t.stake, t.key, t.services, t.launch];
  const done =
    mode === "observe" || (mode === "baking" && s.Baker === "running")
      ? names.length
      : Math.max(n - 1, 0);
  const welcome = mode === "welcome",
    key = k.Address;
  const blocked =
    deviceBusy ||
    busy ||
    !!s.Offer ||
    !!s.LaunchStage ||
    s.Wallet.Busy ||
    k.State === "creating" ||
    s.ManagedSigner === "starting";
  const act = (
    label: string,
    run: () => void,
    Icon: LucideIcon = ArrowRight,
    disabled = false,
  ) => (
    <button
      type="button"
      className="wizPrimary"
      disabled={blocked || disabled}
      onClick={run}
    >
      {label}
      <Icon />
    </button>
  );
  const check = act(t.again, () => send("check"));
  const showDetails = act(t.details, () => go(2));
  const netRow = (
    <Row icon={Globe2} label={t.network} sub={s.NetworkID}>
      {net}
    </Row>
  );
  const addrRow = (
    <Row icon={Wallet} label={t.address} sub={c.Address}>
      {!ledger &&
        !s.Wallet.Busy &&
        s.DAL === "off" &&
        s.Baker === "off" &&
        s.ManagedSigner !== "ready" &&
        !s.PendingAction && (
          <button
            className="wizLink"
            disabled={blocked}
            onClick={() => send("address", "")}
          >
            {t.change}
          </button>
        )}
    </Row>
  );
  const delegateRows = r && (
    <>
      {addrRow}
      <Row icon={ShieldCheck} label={t.delegate}>
        {r.delegate === "active"
          ? badge(t.active)
          : r.delegate === "inactive"
            ? t.inactive
            : t.unregistered}
      </Row>
      <Row icon={Coins} label={t.balance}>
        {xtz(r.balance)}
      </Row>
    </>
  );
  const keyRow = (
    <Row icon={KeyRound} label={ledger ? t.key + " · Ledger" : t.key} sub={key}>
      {mode === "countdown"
        ? badge(t.assigned)
        : r?.consensus === key && key
          ? badge(t.active)
          : null}
    </Row>
  );
  const serviceRows = (
    <>
      {keyRow}
      <Row
        icon={Layers3}
        label={t.dal}
        sub={s.DAL === "ready" ? t.connections + " · " + s.DALPeers : ""}
      >
        {s.DAL === "ready" ? badge(t.ready) : service[s.DAL]}
      </Row>
      <Row icon={KeyRound} label={signerTitle}>
        {s.Signer === "ready" && s.ManagedSigner === "ready"
          ? badge(t.ready)
          : s.ManagedSigner === "ready"
            ? t.waiting
            : service[s.ManagedSigner]}
      </Row>
    </>
  );
  let title = "",
    text = "",
    note = "",
    trouble = "",
    meta = net,
    hero: ReactNode,
    rows: ReactNode,
    action: ReactNode;
  let progress = -1;
  switch (mode) {
    case "welcome":
      title = t.welcome;
      text = t.installText;
      break;
    case "install":
    case "servicesInstall":
      title = t.install;
      text = t.installText;
      rows = (
        <>
          <Row
            icon={Monitor}
            label={t.computer}
            sub={
              tr("memory") +
              " · " +
              storage(s.Machine.Memory) +
              " · " +
              tr("logicalCores") +
              " · " +
              s.Machine.CPU
            }
          >
            {s.Machine.OS === "darwin" ? "macOS" : "Linux"} · {s.Machine.Arch}
          </Row>
          <Row icon={FolderOpen} label={t.disk} sub={s.Machine.Directory}>
            {storage(s.Machine.Disk)}{" "}
            <button
              className="wizLink"
              disabled={blocked}
              onClick={() => send("choose")}
            >
              {tr("change")}
            </button>
          </Row>
          <Row
            icon={Globe2}
            label={tr("publicNetRpc")}
            sub={
              tr("systemTime") +
              " · " +
              (s.Machine.Clock === "ok"
                ? tr("verified")
                : s.Machine.Clock === "check"
                  ? tr("checkTime")
                  : tr("noData"))
            }
          >
            {s.Machine.Network === "ok"
              ? badge(tr("available"))
              : s.Machine.Network === "error"
                ? tr("invalidResponse")
                : s.Machine.Network === "offline"
                  ? tr("noResponse")
                  : t.waiting}
          </Row>
          <Row icon={Plug} label={tr("power")}>
            {powerText(s)}
          </Row>
          <Row icon={Box} label="Octez">
            {s.LocalNode ? badge(s.Version) : "—"}
          </Row>
        </>
      );
      if (
        s.Machine.Memory < 16 * 2 ** 30 ||
        s.Machine.Disk < 100e9 ||
        s.Machine.CPU < 4
      )
        note = tr("systemRequirementsWarning");
      action =
        mode === "install"
          ? act(t.installNode, () => send("planNode"))
          : updateNeeded
            ? act(updateTitle(lang), () => go(7))
            : act(t.installServices, () => send("planServices"));
      break;
    case "preparing":
    case "download":
      title = phases[s.Phase]?.[0] || t.waiting;
      text =
        s.Task === "planSetup" && s.Phase === "planning"
          ? labels.planning
          : s.Step || phases[s.Phase]?.[1] || t.waiting;
      progress = s.Total > 0 ? Math.min(100, (s.Bytes * 100) / s.Total) : -1;
      rows = (
        <>
          {netRow}
          <Row icon={HardDrive} label={t.disk}>
            {storage(s.Machine.Disk)}
          </Row>
          {s.Total > 0 && (
            <Row icon={Box} label={t.progress}>
              {storage(s.Bytes)} / {storage(s.Total)}
            </Row>
          )}
        </>
      );
      break;
    case "snapshot":
    case "start":
      title = mode === "snapshot" ? t.sync : t.node;
      text = mode === "snapshot" ? t.snapText : t.startText;
      rows = (
        <>
          {netRow}
          <Row icon={Box} label="Octez">
            {s.Version}
          </Row>
          <Row icon={HardDrive} label={t.disk}>
            {storage(s.Machine.Disk)}
          </Row>
        </>
      );
      action = act(mode === "snapshot" ? t.snap : t.start, askStart);
      break;
    case "sync":
      title = s.Phase === "ready" ? t.waiting : phases[s.Phase]?.[0] || t.sync;
      text = s.Phase === "sync" ? t.syncText : s.Step || t.syncText;
      progress = s.Metrics.Progress;
      rows = (
        <>
          <Row icon={Blocks} label={t.level} sub={s.Node.ChainID || "—"}>
            {count(s.Node.Level)} /{" "}
            {s.Metrics.NetworkLevel > 0 ? count(s.Metrics.NetworkLevel) : "—"}
          </Row>
          <Row icon={Network} label={t.connections}>
            {s.Node.Peers}
          </Row>
          <Row icon={Clock3} label={t.progress} sub={rate(s.Metrics.Speed)}>
            {eta(s.Metrics.ETA)}
          </Row>
        </>
      );
      action =
        s.Phase === "sync" &&
        s.Node.ChainID === s.NetworkID &&
        s.Node.Level === 0
          ? act(t.snapshot, () => open("switchSnapshot"))
          : check;
      break;
    case "address": {
      const manual = watch || edit;
      title = watch ? t.watchTitle : t.choose;
      text = watch ? t.watchText : t.addressText;
      const valid = /^tz[1-4][1-9A-HJ-NP-Za-km-z]{33}$/.test(address.trim());
      const submit = async () => {
        if (valid && (await send("address", address.trim()))) {
          enter("");
          setEdit(false);
        }
      };
      rows = (
        <>
          {netRow}
          {manual && (
            <label className="wizInput">
              {t.address}
              <input
                autoFocus
                value={address}
                onChange={(e) => enter(e.target.value.trim())}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !blocked) void submit();
                }}
                maxLength={36}
                autoComplete="off"
                spellCheck={false}
                placeholder="tz1… / tz2… / tz3… / tz4…"
              />
            </label>
          )}
          {!watch && (
            <button className="wizLink wizAlt" onClick={() => setEdit(!edit)}>
              {manual ? t.connect : t.manual}
            </button>
          )}
        </>
      );
      action = manual
        ? act(t.save, submit, ArrowRight, !valid)
        : act(t.connect, () => send("openTemple", "connect"), Wallet);
      note = watch ? t.addressText : s.Wallet.Message;
      break;
    }
    case "checking":
      title = t.checking;
      text = t.waiting;
      rows = (
        <>
          {netRow}
          {addrRow}
        </>
      );
      action = check;
      trouble = s.AccountError;
      break;
    case "observe":
      title = t.watchTitle;
      text = t.watchText;
      rows = (
        <>
          {delegateRows}
          <Row icon={KeyRound} label={t.current} sub={r?.consensus}>
            {r?.pendingCycle ? t.cycle + " " + r.pendingCycle : ""}
          </Row>
        </>
      );
      action = showDetails;
      break;
    case "fund":
    case "register":
      title = mode === "fund" ? t.fund : t.register;
      text = mode === "fund" ? t.fundText : t.registerText;
      rows = delegateRows;
      note = r!.hint;
      action =
        mode === "fund"
          ? main
            ? check
            : act(t.faucet, () => send("link", "faucet"))
          : act(t.guide, () => send("link", "account"));
      break;
    case "stake": {
      title = t.stakeNow;
      text = t.stakeText;
      note = r!.hint;
      rows = (
        <>
          {addrRow}
          <Row icon={Wallet} label={t.balance}>
            {xtz(r!.balance)}
          </Row>
          <Row
            icon={Coins}
            label={t.staked}
            sub={t.minimum + " · " + xtz(r!.minimumStake)}
          >
            {xtz(r!.staked)}
          </Row>
          <Row
            icon={Blocks}
            label={t.power}
            sub={t.minimum + " · " + xtz(r!.minimumPower)}
          >
            {xtz(r!.power)}
          </Row>
        </>
      );
      const need =
        r!.staked &&
        r!.power &&
        r!.minimumStake &&
        r!.minimumPower &&
        (Number(r!.staked) < Number(r!.minimumStake) ||
          Number(r!.power) < Number(r!.minimumPower));
      action = need
        ? act(t.stakeBtn, () => send("openTemple", "stake"), Wallet)
        : check;
      break;
    }
    case "previous":
      title = t.pending;
      text = t.pendingText;
      rows = delegateRows;
      note = s.Wallet.Message;
      action = act(
        t.checkWallet,
        () => send("openTemple", s.PendingAction),
        Wallet,
      );
      break;
    case "journal":
    case "restricted":
    case "foreign":
    case "blocked":
    case "missing":
      title = t.blocked;
      text =
        mode === "missing"
          ? t.stopFirst
          : mode === "journal"
            ? t.journal
            : mode === "foreign"
              ? t.different
              : t.invalid;
      rows = (
        <>
          {delegateRows}
          {r?.pending && (
            <Row icon={KeyRound} label={t.assigned} sub={r.pending}>
              {t.cycle + " " + r.pendingCycle}
            </Row>
          )}
        </>
      );
      trouble =
        mode === "blocked" ? k.Message : mode === "restricted" ? r!.hint : "";
      action =
        mode === "missing"
          ? act(t.stop, () => open("stop"), Power)
          : mode === "journal"
            ? act(t.logs, () => go(3))
            : showDetails;
      break;
    case "create":
      title = s.Ledger ? tr("ledgerChoose") : t.create;
      text = s.Ledger ? tr("ledgerChoice") : t.createText;
      rows = (
        <>
          {addrRow}
          <Row icon={Coins} label={t.staked}>
            {xtz(r!.staked)}
          </Row>
          {netRow}
        </>
      );
      if (k.State === "failed") trouble = k.Message;
      else note = k.Message;
      action = act(
        k.State === "creating" ? t.waiting : t.create,
        () => send("createConsensusKey"),
        KeyRound,
      );
      break;
    case "bind":
      title = ledger ? tr("ledgerBind") : t.bind;
      text = t.bindText;
      rows = (
        <>
          {addrRow}
          {keyRow}
          <Row icon={KeyRound} label={t.publicKey} sub={k.PublicKey}>
            {null}
          </Row>
        </>
      );
      note = s.Wallet.Message;
      action = act(
        t.bindBtn,
        () => send("openTemple", "bind"),
        Wallet,
        !!deviceProblem || hardwareMismatch,
      );
      break;
    case "countdown": {
      const rep = r!,
        clock = estimateActivation(rep, now),
        remind = c.RemindCycle === rep.pendingCycle && c.RemindKey === key;
      title = t.timer;
      meta = t.cycle + " " + rep.cycle + " → " + rep.pendingCycle;
      hero = clock && <div className="wizTime">{clock.clock}</div>;
      text = clock
        ? t.estimate +
          " " +
          new Date(clock.time).toLocaleString(locale, {
            day: "numeric",
            month: "long",
            hour: "2-digit",
            minute: "2-digit",
            timeZoneName: "short",
          })
        : t.await;
      rows = (
        <>
          {keyRow}
          <Row icon={Coins} label={t.staked}>
            {xtz(rep.staked)}
          </Row>
          <Row icon={Blocks} label={t.target}>
            {rep.activationLevel > 0 ? count(rep.activationLevel) : "—"}
          </Row>
        </>
      );
      note = t.waitHint + " " + t.reminder;
      action = act(
        remind ? t.cancel : t.remind,
        () => send("remind", remind ? "off" : "on"),
        Bell,
        rep.pendingCycle <= rep.cycle && !remind,
      );
      break;
    }
    case "dal":
    case "signer":
      title = mode === "dal" ? t.dal : signerTitle;
      text =
        mode === "dal"
          ? t.dalText
          : ledger || s.Unlock?.Saved
            ? unlockPrompt(s)
            : t.signerText;
      rows = serviceRows;
      note =
        mode === "dal"
          ? s.DALInfo
          : s.ManagedSigner === "failed"
            ? ""
            : s.ManagedSignerInfo;
      trouble =
        s.DALFailure ||
        s.ServiceError ||
        (s.ManagedSigner === "failed"
          ? s.ManagedSignerInfo
          : s.ManagedSigner === "ready"
            ? s.AccountError
            : "");
      if (mode === "dal")
        action = s.DAL === "off" ? act(t.dalStart, () => send("dal")) : check;
      else if (s.ManagedSigner === "ready" || s.ManagedSigner === "starting")
        action = check;
      else
        action =
          s.Signer === "ready"
            ? showDetails
            : act(
                ledger ? tr("ledgerSign") : t.signerStart,
                () => open("signer"),
                KeyRound,
                !!deviceProblem || hardwareMismatch,
              );
      break;
    case "launch":
      title = s.ServiceError ? tr("bakerStopped") : t.final;
      text = t.safety;
      rows = (
        <>
          <Row icon={Wallet} label={t.address} sub={c.Address}>
            {net}
          </Row>
          {serviceRows}
        </>
      );
      trouble = s.ServiceError;
      action = act(t.startBake, () => open("bake"), Power, !canBake);
      break;
    case "baking": {
      const seen =
        s.Baker === "running" &&
        s.BakerStartLevel > 0 &&
        r!.evidenceLevel > s.BakerStartLevel;
      title = s.Baker === "running" ? t.running : tr("bakerStarting");
      text =
        s.Baker !== "running"
          ? tr("checkingBaker")
          : seen
            ? t.verified + " · " + t.level + " " + count(r!.evidenceLevel)
            : t.verify;
      rows = (
        <>
          {serviceRows}
          <Row icon={ShieldCheck} label={tr("baker")} sub={r?.next}>
            {s.Baker === "running" ? badge(service.running) : service[s.Baker]}
          </Row>
        </>
      );
      action = act(tr("stopBaker"), () => send("bakeStop"), Power);
      break;
    }
  }
  if (canSetup && !manual) {
    title = labels.auto;
    text = labels.intro;
    action = (
      <button
        type="button"
        className="wizPrimary setupAuto"
        disabled={blocked}
        onClick={() => send("planSetup")}
      >
        {labels.auto}
        <ArrowRight />
      </button>
    );
  }
  if (quick) {
    title = labels.launchTitle;
    const cold = mode === "start" || s.LaunchStage === "node";
    text = cold
      ? labels.resume
      : ledger
        ? tr("ledgerQuick")
        : labels.launchHint;
    rows = (
      <>
        <Row icon={Wallet} label={t.address} sub={c.Address}>
          {net}
        </Row>
        {cold && (
          <Row icon={Server} label={tr("localNodeLabel")} sub={s.Version}>
            {phases[s.Phase]?.[0] || t.waiting}
          </Row>
        )}
        {serviceRows}
      </>
    );
    note = s.LaunchStage === "signer" ? s.ManagedSignerInfo : "";
    trouble =
      s.ServiceError ||
      (s.ManagedSigner === "failed"
        ? s.ManagedSignerInfo
        : s.LaunchError === "signer"
          ? s.AccountError
          : "");
    action =
      mode === "start" ? (
        <button className="wizLink" disabled={blocked} onClick={askStart}>
          {tr("startNode")}
        </button>
      ) : null;
  }
  const showLedger =
    !welcome &&
    !watch &&
    !!s.Ledger &&
    (deviceBusy ||
      !!deviceProblem ||
      [
        "create",
        "bind",
        "countdown",
        "foreign",
        "blocked",
        "dal",
        "signer",
        "launch",
      ].includes(mode) ||
      (ledger && mode === "start"));
  const chooseKey = mode === "create" && showLedger;
  const showChoices = chooseKey && !deviceBusy && !ledger;
  const screen = quick ? "quick" : mode;
  useEffect(() => {
    document.querySelector(".wizMain")?.scrollTo(0, 0);
  }, [screen]);
  const alert = trouble && (
    <div role="alert" className="wizAlert">
      <AlertTriangle />
      <div>
        <div>{trouble}</div>
        {trouble === s.ServiceError && (
          <button
            type="button"
            className="wizLink"
            onClick={() => go(3)}
            disabled={busy}
          >
            {tr("openLog")}
          </button>
        )}
      </div>
    </div>
  );
  return (
    <div className="wiz">
      <div className="wizTop">
        <div className="wizLogo">
          <img src="/logo.svg" alt="" />
          Tezos Baker
        </div>
        {header}
      </div>
      <div className={"wizLayout" + (welcome ? " wizWelcome" : "")}>
        {!welcome && (
          <div className="wizRail">
            <div className="wizTrack">
              <b>{watch ? t.watchTitle : t.setup}</b>
              <small>
                {t.done} {done}/{names.length}
              </small>
            </div>
            <ol>
              {names.map((name, i) => (
                <li
                  className={
                    i < done ? "complete" : i === n - 1 ? "current" : ""
                  }
                  aria-current={i === n - 1 ? "step" : undefined}
                  key={i}
                >
                  <span>{i < done ? <Check /> : i + 1}</span>
                  {name}
                </li>
              ))}
            </ol>
            <div className="wizBottom">
              <div>
                <CheckCheck />
                {t.saved}
              </div>
              <button
                className="wizLink"
                disabled={deviceBusy}
                onClick={() => go(3)}
              >
                <ScrollText />
                {t.logs}
              </button>
              {s.Task && (
                <button
                  className="wizLink"
                  disabled={busy || s.Phase === "stopping"}
                  onClick={() => open("stop")}
                >
                  <Power />
                  {t.stop}
                </button>
              )}
              <button
                className="wizLink"
                disabled={busy}
                onClick={() => open("exit")}
              >
                {t.exit}
              </button>
            </div>
          </div>
        )}
        <div className="wizMain">
          <div className="wizPanel">
            {!welcome && (
              <div className="wizStep">
                {t.step} {n} / {names.length}
                <span>{names[n - 1]}</span>
              </div>
            )}
            {problem}
            {!quick &&
              !watch &&
              !welcome &&
              s.LaunchError &&
              s.Baker === "off" && (
                <div role="status" className="wizNote">
                  <Info />
                  {tr(
                    ledger && s.LaunchError === "signer"
                      ? "ledgerFailed"
                      : launchErrors[s.LaunchError],
                  )}
                </div>
              )}
            {s.Problem && (
              <div role="alert" className="wizAlert">
                <AlertTriangle />
                {s.Problem}
              </div>
            )}
            {s.Protection === "failed" && s.ProtectionInfo && (
              <div className="wizAlert">
                <AlertTriangle />
                {s.ProtectionInfo}
              </div>
            )}
            {main && (
              <div className="wizAlert">
                <AlertTriangle />
                {t.risk}
              </div>
            )}
            {s.Notification && r?.consensus === key && key && (
              <div className="wizNote">
                <Check />
                {ledger ? tr("ledgerActive") : t.activated}
              </div>
            )}
            <div className="wizHero">
              <div className="wizCopy">
                <span>
                  {mode === "countdown" ? <Clock3 /> : <Globe2 />}
                  {meta}
                </span>
                <h1>{title}</h1>
                {hero}
                <p>{text}</p>
                {progress >= 0 && (
                  <div className="wizMeter">
                    <progress value={progress} max={100} />
                    {count(Math.floor(progress * 100) / 100)}%
                  </div>
                )}
              </div>
              <Layers active={!!s.Task} />
            </div>
            {mode === "launch" && alert}
            {welcome ? (
              <div className="wizChoices">
                {(
                  [
                    ["new", t.first, labels.intro, Server],
                    ["existing", t.watch, t.watchHint, Eye],
                  ] as const
                ).map(([m, label, hint, Icon]) => (
                  <button
                    key={m}
                    disabled={busy || (ledger && m === "existing")}
                    onClick={async () => {
                      setManual(false);
                      if (
                        (await send("wizard", m)) &&
                        m === "new" &&
                        !s.Task &&
                        s.Phase === "idle" &&
                        (!s.LocalNode || !s.LocalServices || s.Fresh)
                      ) {
                        if (updateNeeded) go(7);
                        else await send("planSetup");
                      }
                    }}
                  >
                    <Icon />
                    <span>
                      <b>{label}</b>
                      <small>
                        {ledger && m === "existing"
                          ? tr("ledgerAddressLocked")
                          : hint}
                      </small>
                    </span>
                    <ChevronRight />
                  </button>
                ))}
              </div>
            ) : (
              <div className="wizRows">{rows}</div>
            )}
            {showLedger && (
              <div className={showChoices ? "ledgerChoices" : undefined}>
                {showChoices && (
                  <section className="panel consensus">
                    <h3 className="flex">
                      <span className="rowIcon">
                        <KeyRound aria-hidden />
                      </span>
                      {tr("ledgerLocalKey")}
                    </h3>
                    <p>{t.createText}</p>
                    {action}
                  </section>
                )}
                <LedgerPanel s={s} busy={busy} send={send} go={go} />
              </div>
            )}
            {hardwareMismatch && showLedger && !deviceBusy && (
              <div role="alert" className="wizAlert">
                <AlertTriangle />
                {tr("ledgerRequirements")}
              </div>
            )}
            {note && (
              <div className="wizNote">
                <Info />
                {note}
              </div>
            )}
            {mode !== "launch" && alert}
            {!watch &&
              c.Wizard === "new" &&
              c.Address &&
              !s.PendingAction &&
              !deviceBusy &&
              !s.LaunchStage &&
              r?.address === c.Address &&
              r.delegate === "active" &&
              !r.forbidden &&
              [
                "stake",
                "create",
                "bind",
                "countdown",
                "signer",
                "dal",
                "launch",
              ].includes(mode) && (
                <StakingPolicy s={s} busy={busy} send={send} compact />
              )}
            {quick && <QuickLaunch s={s} send={send} busy={busy} />}
            {!quick && mode === "signer" && (
              <UnlockSettings s={s} send={send} busy={busy} compact />
            )}
            {canSetup && (
              <div className="setupOptions">
                <button
                  type="button"
                  className="wizLink"
                  disabled={blocked}
                  onClick={() => setManual(!manual)}
                >
                  {manual ? labels.auto : labels.manual}
                </button>
                {!manual && s.Fresh && (
                  <button
                    type="button"
                    className="wizLink setupGenesis"
                    disabled={blocked}
                    onClick={() => send("planSetup", "genesis")}
                  >
                    {labels.genesis}
                  </button>
                )}
              </div>
            )}
            <div className="wizFoot">
              <button
                className="wizLink"
                onClick={() => go(0)}
                disabled={busy || deviceBusy}
              >
                {t.overview}
              </button>
              {welcome ? (
                <button className="wizLink" onClick={() => open("exit")}>
                  {t.exit}
                </button>
              ) : (
                !s.Wallet.Busy &&
                s.Baker === "off" &&
                s.DAL === "off" &&
                s.ManagedSigner !== "ready" &&
                !s.PendingAction && (
                  <button
                    className="wizLink"
                    onClick={() => send("wizard", "welcome")}
                    disabled={blocked}
                  >
                    {t.back}
                  </button>
                )
              )}
              {!chooseKey && !deviceBusy && action}
            </div>
            {!welcome && s.Task && (
              <button
                className="wizLink wizMobile"
                onClick={() => open("stop")}
              >
                {t.stop}
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
