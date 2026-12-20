import { useRef, useState } from "react";
import {
  Activity,
  ArrowUpRight,
  Bell,
  BellOff,
  ChevronRight,
  CircleCheck,
  CirclePause,
  ClipboardList,
  Clock3,
  KeyRound,
  Layers,
  RotateCw,
  Send,
  Server,
  ShieldCheck,
  ShieldAlert,
  TimerReset,
  Trash2,
  TriangleAlert,
} from "lucide-react";
import { desktopFormat } from "./ru";
import type { State } from "./wire";
import type { WatchdogState, TelegramState } from "./watchdogTypes";
import { watchFormat } from "./watchdogLocales";
import "./watchdog.css";

type Common = {
  s: State;
  go: (page: number) => void;
};
type Props = Common & {
  busy: boolean;
  send: (
    cmd: string,
    value?: string,
    onError?: (error: string) => void,
  ) => Promise<boolean>;
};

function format(s: State) {
  const net = s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet";
  const { locale, t, count, service, phases } = desktopFormat(s.Language, net);
  const time = (seconds: number) => {
    const date = new Date(seconds * 1000);
    if (!seconds || !Number.isFinite(date.getTime())) return "—";
    return date.toLocaleString(locale, {
      day: "numeric",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    });
  };
  return { ...watchFormat(s.Language), t, count, service, phases, net, time };
}

function health(status: string) {
  switch (status) {
    case "healthy":
      return { icon: CircleCheck, tone: "good" };
    case "retry":
    case "recovering":
      return { icon: RotateCw, tone: "working" };
    case "off":
    case "idle":
      return { icon: CirclePause, tone: "idle" };
    case "waiting":
      return { icon: Clock3, tone: "warning" };
    default:
      return { icon: ShieldAlert, tone: "warning" };
  }
}

export function WatchdogBanner({ s, go }: Common) {
  const w = s.Watchdog;
  if (!w?.Enabled) return null;
  const { message } = format(s);
  const { icon: Icon, tone } = health(w.Status);
  const label = message(w.Status, "warning");
  return (
    <button
      type="button"
      className={"wd-banner wd-" + tone}
      data-testid="watch-banner"
      title={w.Reason ? message(w.Reason, "warning") : label}
      aria-label={"Watchdog · " + label}
      onClick={() => go(6)}
    >
      <Icon aria-hidden="true" />
      Watchdog
      <ChevronRight aria-hidden="true" />
    </button>
  );
}

function Switch({
  id,
  label,
  active,
  disabled,
  toggle,
}: {
  id: string;
  label: string;
  active: boolean;
  disabled: boolean;
  toggle: () => void;
}) {
  return (
    <button
      type="button"
      className="switch"
      data-testid={id}
      role="switch"
      aria-label={label}
      aria-checked={active}
      disabled={disabled}
      onClick={toggle}
    >
      <i />
    </button>
  );
}

function Health({
  s,
  busy,
  send,
  go,
  watch: w,
}: Props & { watch: WatchdogState }) {
  const { l, message, net, t, time, count, service, phases } = format(s);
  const status = w.Enabled ? w.Status : "off";
  const { icon: Icon, tone } = health(status);
  const wait = Math.ceil(w.Next - Date.now() / 1000);
  const nodeStatus = s.Task === "node" ? s.Phase : "idle";
  const metrics = [
    [
      Server,
      t("tezosNode"),
      phases[nodeStatus]?.[0],
      nodeStatus === "ready" && s.Node?.Synced,
    ],
    [Layers, t("dalNode"), service[s.DAL], s.DAL === "ready" && s.DALPeers > 0],
    [KeyRound, t("signer"), service[s.Signer], s.Signer === "ready"],
    [ShieldCheck, t("baker"), service[s.Baker], s.Baker === "running"],
  ] as const;
  return (
    <section
      className={"panel wd-health wd-" + tone}
      data-testid="watch-health"
    >
      <div className="wd-summary">
        <span className="wd-status-icon">
          <Icon aria-hidden="true" />
        </span>
        <div>
          <div className="wd-kicker">
            {net}
            {w.Enabled && w.Since > 0 && (
              <span>{l("since", time(w.Since))}</span>
            )}
          </div>
          <h2 role="status">{message(status, "warning")}</h2>
        </div>
        <div className="wd-control">
          {l("monitoring")}
          <Switch
            id="watch-toggle"
            label={l("monitoring")}
            active={w.Enabled}
            disabled={busy}
            toggle={() =>
              send(
                "watchdog",
                s.Config.Network + ":" + (w.Enabled ? "off" : "on"),
              )
            }
          />
        </div>
      </div>
      <p>
        {!w.Enabled
          ? l("intro")
          : w.Reason && w.Reason !== status
            ? message(w.Reason, "watching")
            : status === "blocked"
              ? l("check")
              : l("watching")}
        {status === "blocked" && (
          <button type="button" className="text" onClick={() => go(3)}>
            {t("openLog")}
            <ChevronRight aria-hidden="true" />
          </button>
        )}
      </p>
      {w.Enabled && (w.Attempts > 0 || wait > 0) && (
        <div className="wd-attempts" data-testid="watch-countdown">
          <TimerReset aria-hidden="true" />
          {w.Attempts > 0 && <span>{l("attempts", count(w.Attempts))}</span>}
          {wait > 0 && <span>{l("next", count(wait))}</span>}
        </div>
      )}
      <div className="wd-services">
        {metrics.map(([Symbol, title, value, ready]) => (
          <div key={title}>
            <div>
              <Symbol aria-hidden="true" />
              {title}
            </div>
            <strong className={ready ? "wd-good" : ""}>
              {value || t("unavailable")}
            </strong>
          </div>
        ))}
      </div>
    </section>
  );
}

function Resume({
  s,
  busy,
  send,
  watch: w,
  go,
}: Props & { watch: WatchdogState }) {
  const { l, t, net } = format(s);
  const [sole, setSole] = useState(false);
  const [risk, setRisk] = useState(false);
  const mainnet = s.NetworkName === "mainnet";
  const vote =
    w.Vote === "on"
      ? t("for")
      : w.Vote === "off"
        ? t("against")
        : w.Vote === "pass"
          ? t("abstain")
          : "";
  const eligible =
    w.Enabled &&
    w.Recovery &&
    w.CanArm &&
    !!s.LaunchNonce &&
    !!s.NetworkID &&
    !!s.Config.Address &&
    !!s.LocalKey?.Address &&
    !!vote &&
    s.Baker === "running" &&
    s.ManagedSigner === "ready" &&
    s.Unlock?.Mode === "auto" &&
    s.Unlock?.Saved &&
    !s.Config.WatchOnly;
  const allowed =
    !busy && (w.Armed || (eligible && sole && (!mainnet || risk)));
  const grant = () => {
    if (!allowed) return;
    setSole(false);
    setRisk(false);
    send(
      "watchArm",
      w.Armed
        ? s.Config.Network + ":off"
        : [
            mainnet ? "watch-confirmed-mainnet" : "watch-confirmed",
            s.NetworkID,
            s.Config.Address,
            s.LocalKey.Address,
            w.Vote,
            s.Config.Network,
            s.LaunchNonce,
          ].join(":"),
    );
  };
  return (
    <div className="wd-resume">
      <h4>
        <ShieldCheck aria-hidden="true" />
        {l("resume")}
      </h4>
      {w.Armed || eligible ? (
        <>
          {w.Armed && (
            <span className="tag active">
              <i />
              {l("granted")}
            </span>
          )}
          <p>{l("grant")}</p>
          <div className="wd-profile">
            <small>
              {net} · {t("publicAddress")}
            </small>
            <code>{s.Config.Address}</code>
            <small>{t("consensusKey")}</small>
            <code>{s.LocalKey.Address}</code>
            <small>Liquidity Baking · {vote || t("unavailable")}</small>
          </div>
          {!w.Armed && (
            <>
              <label>
                <input
                  data-testid="watch-consent"
                  type="checkbox"
                  checked={sole}
                  disabled={busy}
                  onChange={(e) => setSole(e.target.checked)}
                />
                {l("confirm")}
              </label>
              {mainnet && (
                <label className="wd-note">
                  <input
                    data-testid="watch-mainnet"
                    type="checkbox"
                    checked={risk}
                    disabled={busy}
                    onChange={(e) => setRisk(e.target.checked)}
                  />
                  {t("mainnetConsent")}
                </label>
              )}
            </>
          )}
          <button
            type="button"
            data-testid="watch-arm"
            disabled={!allowed}
            className={w.Armed ? "" : "primary"}
            onClick={grant}
          >
            {l(w.Armed ? "revoke" : "arm")}
          </button>
        </>
      ) : (
        <>
          <p>{l("requires")}</p>
          <button
            type="button"
            className="text"
            onClick={() =>
              go(s.Unlock?.Mode === "auto" && s.Unlock.Saved ? 0 : 4)
            }
          >
            {s.Unlock?.Mode === "auto" && s.Unlock.Saved
              ? t("goToOverview")
              : t("settings")}
            <ChevronRight aria-hidden="true" />
          </button>
        </>
      )}
    </div>
  );
}

function Recovery(props: Props & { watch: WatchdogState }) {
  const { s, busy, send, watch: w } = props;
  const { l } = format(s);
  // Смена профиля, ключа или сессии сбрасывает оба согласия.
  const scope = [
    s.NetworkID,
    s.Config.Address,
    s.LocalKey?.Address,
    s.LaunchNonce,
    s.Baker,
    s.ManagedSigner,
    s.Unlock?.Mode,
    s.Unlock?.Saved,
    w.Vote,
    w.Armed,
    w.CanArm,
    w.Enabled,
    w.Recovery,
  ].join(":");
  return (
    <section className="panel wd-section">
      <div className="wd-row">
        <h3>
          <RotateCw aria-hidden="true" />
          {l("recovery")}
        </h3>
        <Switch
          id="watch-recover"
          active={w.Recovery}
          label={l("recovery")}
          disabled={
            busy ||
            !w.Enabled ||
            s.Config.WatchOnly ||
            !!s.Ledger?.Selected ||
            !!s.Ledger?.Busy
          }
          toggle={() =>
            send(
              "watchRecovery",
              s.Config.Network + ":" + (w.Recovery ? "off" : "on"),
            )
          }
        />
      </div>
      {s.Config.WatchOnly ? (
        <p>{l("observeOnly")}</p>
      ) : s.Ledger?.Selected ? (
        <p>{format(s).t("ledgerNoAuto")}</p>
      ) : (
        <>
          <p>{l("recoveryHelp")}</p>
          {!w.Enabled && <small>{l("monitoringFirst")}</small>}
          <Resume key={scope} {...props} />
        </>
      )}
    </section>
  );
}

const valid = (token: string, chat: string) =>
  /^[1-9][0-9]{0,15}:[A-Za-z0-9_-]{20,80}$/.test(token) &&
  /^-?[1-9][0-9]{0,15}$/.test(chat) &&
  Math.abs(Number(chat)) <= 4503599627370495;

function TelegramSetup({
  s,
  busy,
  send,
  store,
  failure,
  cancel,
}: Props & {
  store: string;
  failure: (failed: boolean) => void;
  cancel: () => void;
}) {
  const { l, t, net } = format(s);
  // Токен остаётся в поле до явной отправки. В React храним только флаги.
  const token = useRef<HTMLInputElement>(null);
  const chat = useRef<HTMLInputElement>(null);
  const [ready, setReady] = useState(false);
  const [agreed, setAgreed] = useState(false);
  const [invalid, setInvalid] = useState(false);
  function check(blur: boolean) {
    const secret = token.current?.value.trim() || "";
    const id = chat.current?.value.trim() || "";
    const ok = valid(secret, id);
    setReady(ok);
    setInvalid(blur && !!secret && !!id && !ok);
    if (!blur) setAgreed(false);
  }
  function save() {
    const Token = token.current?.value.trim() || "";
    const ChatID = chat.current?.value.trim() || "";
    if (busy || !agreed || !valid(Token, ChatID)) return;
    if (token.current) token.current.value = "";
    if (chat.current) chat.current.value = "";
    setAgreed(false);
    setReady(false);
    failure(false);
    send(
      "telegramSet",
      JSON.stringify({ Network: s.Config.Network, Token, ChatID }),
      () => failure(true),
    );
  }
  return (
    <div className="wd-setup">
      <p>{l("botInfo")}</p>
      <button
        className="text"
        type="button"
        disabled={busy}
        onClick={() => send("link", "botfather")}
      >
        @BotFather
        <ArrowUpRight aria-hidden="true" />
      </button>
      <label className="wd-field">
        {l("token")}
        <input
          type="password"
          ref={token}
          data-testid="tg-token"
          disabled={busy}
          autoComplete="new-password"
          data-lpignore="true"
          data-1p-ignore="true"
          autoCapitalize="off"
          autoCorrect="off"
          spellCheck={false}
          onInput={() => check(false)}
          onBlur={() => check(true)}
        />
      </label>
      <label className="wd-field">
        {l("chat")}
        <input
          type="text"
          ref={chat}
          data-testid="tg-chat"
          disabled={busy}
          autoComplete="off"
          inputMode="text"
          data-lpignore="true"
          data-1p-ignore="true"
          spellCheck={false}
          autoCorrect="off"
          autoCapitalize="off"
          onInput={() => check(false)}
          onBlur={() => check(true)}
        />
      </label>
      {invalid && <small className="wd-note">{l("invalid")}</small>}
      <details>
        <summary>{l("findId")}</summary>
        <small>{l("findIdHelp")}</small>
      </details>
      <label>
        <input
          type="checkbox"
          data-testid="tg-confirm"
          checked={agreed}
          disabled={busy || !ready}
          onChange={(e) => setAgreed(e.target.checked)}
        />
        {l("secret", store, net)}
      </label>
      <div className="wd-actions">
        <button
          className="primary"
          type="button"
          data-testid="tg-save"
          disabled={busy || !ready || !agreed}
          onClick={save}
        >
          <Send aria-hidden="true" />
          {l("save")}
        </button>
        <button type="button" disabled={busy} onClick={cancel}>
          {t("cancelLabel")}
        </button>
      </div>
    </div>
  );
}

function Telegram(props: Props & { telegram: TelegramState }) {
  const { s, busy, send, telegram: a } = props;
  const { l, message, time, net } = format(s);
  const [setup, setSetup] = useState(false);
  const [error, setError] = useState(false);
  const store =
    s.Machine.OS === "darwin" ? "macOS Keychain" : "Linux Secret Service";
  const locked = busy || (a.Busy && a.Status !== "sending");
  const status = a.Status === "retry" ? "retryAlert" : a.Status;
  const err =
    a.Error === "save"
      ? "saveError"
      : a.Error === "delete"
        ? "deleteError"
        : a.Error;
  const BannerIcon = a.Enabled ? Bell : BellOff;
  return (
    <section className="panel wd-section">
      <div className="wd-row">
        <h3>
          <BannerIcon aria-hidden="true" />
          Telegram
        </h3>
        {a.Saved && (
          <Switch
            label={l("notices")}
            active={a.Enabled}
            disabled={
              locked || err === "deleteError" || (!a.Available && !a.Enabled)
            }
            id="tg-toggle"
            toggle={() =>
              send(
                "telegramToggle",
                s.Config.Network + ":" + (a.Enabled ? "off" : "on"),
              )
            }
          />
        )}
      </div>
      {!setup && !a.Saved && <p>{l("delivery")}</p>}
      {!s.Watchdog?.Enabled && (a.Enabled || !a.Saved) && (
        <small>{l("noMonitoring")}</small>
      )}
      <div className="wd-delivery" role="status" data-testid="tg-status">
        {err || error ? (
          <div className="wd-note">
            <TriangleAlert aria-hidden="true" />
            <span>
              {message(err, "unavailable", store)}
              {status === "retryAlert" && <> {l("retryAlert")}</>}
            </span>
          </div>
        ) : status ? (
          <span>{message(status, "unavailable")}</span>
        ) : null}
        {a.LastSent > 0 && (
          <small>
            {l("lastSent")} · {time(a.LastSent)}
          </small>
        )}
      </div>
      {a.Saved ? (
        <>
          <p>{l("vault", store, net)}</p>
          <div className="wd-actions">
            <button
              type="button"
              disabled={busy || a.Busy || !a.Available || err === "deleteError"}
              onClick={() => send("telegramTest", s.Config.Network)}
              data-testid="tg-test"
            >
              <Send aria-hidden="true" />
              {l("test")}
            </button>
            <button
              type="button"
              disabled={locked}
              onClick={() => send("telegramForget", s.Config.Network)}
              data-testid="tg-disconnect"
            >
              <Trash2 aria-hidden="true" />
              {l("forget")}
            </button>
          </div>
        </>
      ) : !a.Available ? (
        <small className="wd-note">{l("noVault", store)}</small>
      ) : setup ? (
        <TelegramSetup
          {...props}
          busy={locked}
          store={store}
          failure={setError}
          cancel={() => {
            setError(false);
            setSetup(false);
          }}
        />
      ) : (
        <button
          className="primary"
          type="button"
          data-testid="tg-setup"
          disabled={locked}
          onClick={() => setSetup(true)}
        >
          <Send aria-hidden="true" />
          {l("connect")}
        </button>
      )}
    </section>
  );
}

function History({ s, go, watch: w }: Common & { watch: WatchdogState }) {
  const { l, message, time, t } = format(s);
  return (
    <section
      className="panel wd-section wd-history"
      data-testid="watch-history"
    >
      <div className="wd-row">
        <h3>
          <ClipboardList aria-hidden="true" />
          {l("history")}
        </h3>
        <button className="text" type="button" onClick={() => go(3)}>
          {t("openLog")}
          <ChevronRight aria-hidden="true" />
        </button>
      </div>
      {!w.History?.length ? (
        <p>{l("noEvents")}</p>
      ) : (
        <ol className="wd-events">
          {w.History.slice()
            .reverse()
            .map(({ At, Code }, idx) => {
              const success = [
                "recovered",
                "started",
                "enabled",
                "armed",
              ].includes(Code);
              const info = [
                "manual",
                "disabled",
                "disarmed",
                "retry",
                "wake",
                "payout",
              ].includes(Code);
              const EventIcon = success
                ? CircleCheck
                : info
                  ? Activity
                  : TriangleAlert;
              return (
                <li key={At + "-" + idx}>
                  <time>{time(At)}</time>
                  <EventIcon
                    className={success ? "wd-good" : info ? "" : "wd-warning"}
                    aria-hidden="true"
                  />
                  <span>{message(Code, "warning")}</span>
                </li>
              );
            })}
        </ol>
      )}
    </section>
  );
}

export function Watchdog(props: Props) {
  const { s } = props;
  const watch = s.Watchdog;
  if (!watch) return <p role="status">{format(s).t("waiting")}</p>;
  return (
    <div className="wd-page" data-testid="watch-panel">
      <Health {...props} watch={watch} />
      <div
        className={
          s.Telegram && (watch.Armed || watch.CanArm)
            ? "wd-columns wd-docked"
            : "wd-columns"
        }
      >
        <Recovery {...props} watch={watch} />
        {s.Telegram && (
          <Telegram
            key={[s.Config.Network, s.Config.Address, s.Telegram.Saved].join(
              ":",
            )}
            {...props}
            telegram={s.Telegram}
          />
        )}
        <History {...props} watch={watch} />
      </div>
    </div>
  );
}
