import { useId, useState } from "react";
import {
  ChevronDown,
  Fingerprint,
  KeyRound,
  LockKeyhole,
  Power,
} from "lucide-react";
import { desktopFormat } from "./ru";
import { ledgerInProgress } from "./Ledger";
import type { State } from "./wire";
import "./unlock.css";

type Props = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
  compact?: boolean;
};

const errors = {
  unavailable: "unlockUnavailable",
  missing: "unlockMissing",
  cancelled: "unlockCancelled",
  save: "unlockSaveError",
  delete: "unlockDeleteError",
  login: "unlockLoginError",
  profile: "unlockProfileError",
} as const;

function labels(s: State) {
  const net = s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet";
  const { t } = desktopFormat(s.Language, net);
  const store =
    s.Machine.OS === "darwin" ? "macOS Keychain" : "Linux Secret Service";
  const modes = {
    manual: t("unlockManual"),
    touch: "Touch ID",
    auto: t("unlockAuto"),
  };
  return { net, t, store, modes };
}

export function unlockError(s: State) {
  const { t, store } = labels(s);
  const error = s.Unlock?.Error;
  if (!error || s.Ledger?.Selected) return "";
  return t(
    Object.prototype.hasOwnProperty.call(errors, error)
      ? errors[error as keyof typeof errors]
      : "unlockUnavailable",
    store,
  );
}

export function unlockPrompt(s: State) {
  const { t } = labels(s);
  if (s.Ledger?.Selected) return t("ledgerLaunch");
  if (!s.Unlock?.Saved) return t("unlockPrompt");
  return t(s.Unlock.Mode === "touch" ? "unlockTouchHint" : "unlockAutoHint");
}

// A change of profile or consent invalidates every unsent approval.
export function UnlockSettings(props: Props) {
  const { s } = props;
  const u = s.Unlock;
  if (s.Ledger?.Selected || ledgerInProgress(s.Ledger)) return null;
  if (!u || (s.Config.WatchOnly && !u.Saved && !u.RetryDelete)) return null;
  const identity = [
    s.LaunchNonce,
    s.NetworkID,
    s.NetworkName,
    s.Config.Address,
    s.LocalKey?.Address,
    u.Mode,
    u.Saved,
    u.RetryDelete,
  ].join(":");
  return <UnlockPanel key={identity} {...props} />;
}

function UnlockPanel({ s, busy, send, compact }: Props) {
  const { t, net, store, modes } = labels(s);
  const u = s.Unlock;
  const [expanded, setExpanded] = useState(!compact);
  const id = useId();
  const disabled = busy || u.Busy;
  const problem = unlockError(s);
  const status = u.Saved
    ? t("unlockSaved", store)
    : u.Mode !== "manual"
      ? t("unlockPending")
      : "";
  const summary = modes[u.Mode] || t("unavailable");
  const Icon = u.Mode === "touch" ? Fingerprint : LockKeyhole;
  return (
    <section
      className={compact ? "unlockCompact" : "panel unlockSettings"}
      aria-label={t("unlockTitle")}
    >
      {compact ? (
        <button
          type="button"
          className="unlockSummary"
          aria-expanded={expanded}
          aria-controls={id}
          onClick={() => setExpanded(!expanded)}
        >
          <Icon aria-hidden="true" />
          <span>
            {t("unlockTitle")}
            {!expanded && (
              <>
                {" "}
                · <strong>{summary}</strong>
              </>
            )}
          </span>
          <ChevronDown aria-hidden="true" />
        </button>
      ) : (
        <div className="line">
          <h3 className="flex">
            <KeyRound aria-hidden="true" />
            {t("unlockTitle")}
          </h3>
          <span className="tag">{net}</span>
        </div>
      )}
      {problem && (
        <p className="unlockAlert" role="alert">
          {problem}
        </p>
      )}
      {u.Busy && !s.LaunchStage && s.ManagedSigner !== "starting" && (
        <p role="status">{t("unlockBusy")}</p>
      )}
      {!expanded && status && <small role="status">{status}</small>}
      <div id={id} hidden={!expanded}>
        {expanded && (
          <div className="unlockBody">
            <p>{t("unlockHelp")}</p>
            {u.RetryDelete || u.Saved || u.Mode !== "manual" ? (
              <>
                {status && (
                  <div role="status">
                    <strong>{summary}</strong> · {status}
                  </div>
                )}
                {u.Mode !== "manual" && (
                  <p>
                    {t(
                      u.Mode === "touch" ? "unlockTouchHint" : "unlockAutoHint",
                    )}
                  </p>
                )}
                {u.Saved && <small>{t("unlockForgetHint")}</small>}
                <button
                  type="button"
                  className="unlockForget"
                  disabled={disabled}
                  onClick={() => send("forgetUnlock")}
                >
                  {t(
                    u.RetryDelete
                      ? "unlockRetryDelete"
                      : u.Saved
                        ? "unlockForget"
                        : "cancelLabel",
                  )}
                </button>
              </>
            ) : !u.Automatic && !u.Biometric ? (
              <p>
                {t("unlockManualHint")} {t("unlockUnavailable", store)}
              </p>
            ) : !u.CanEnable || !s.LaunchNonce || !!s.PendingAction ? (
              <p>
                {t("unlockManualHint")} {t("unlockSetup")}
              </p>
            ) : (
              <ModeChoice s={s} busy={disabled} send={send} />
            )}
            {!compact && (
              <Login
                key={[u.Login, u.Vote, u.CanLogin, s.Config.Login].join(":")}
                s={s}
                busy={disabled}
                send={send}
              />
            )}
          </div>
        )}
      </div>
    </section>
  );
}

function ModeChoice({ s, busy, send }: Props) {
  const { t, store, modes } = labels(s);
  const [mode, choose] = useState<State["Unlock"]["Mode"]>("manual");
  const [risk, acceptRisk] = useState(false);
  const confirmRisk = s.NetworkName === "mainnet" && mode === "auto";
  const name = useId();
  const available = {
    manual: true,
    touch: s.Machine.OS === "darwin" && s.Unlock.Biometric,
    auto: s.Unlock.Automatic,
  };
  function enable() {
    if (busy || (confirmRisk && !risk) || mode === "manual" || !available[mode])
      return;
    acceptRisk(false);
    send(
      "unlockMode",
      [
        confirmRisk ? "confirmed-mainnet" : "confirmed",
        s.NetworkID,
        s.Config.Address,
        s.LocalKey.Address,
        mode,
        s.LaunchNonce,
      ].join(":"),
    );
  }
  return (
    <>
      <div
        role="radiogroup"
        aria-label={t("unlockTitle")}
        className="unlockModes"
      >
        {(["manual", "touch", "auto"] as const).map(
          (m) =>
            available[m] && (
              <label key={m}>
                <input
                  type="radio"
                  name={name}
                  value={m}
                  checked={mode === m}
                  disabled={busy}
                  onChange={() => {
                    choose(m);
                    acceptRisk(false);
                  }}
                />
                {modes[m]}
              </label>
            ),
        )}
      </div>
      {mode === "manual" ? (
        <p>{t("unlockManualHint")}</p>
      ) : (
        <>
          <p>
            {t("unlockTrust", store)}{" "}
            {t(mode === "auto" ? "unlockAutoHint" : "unlockTouchHint")}
          </p>
          {confirmRisk && (
            <>
              <p className="unlockAlert">{t("mainnetWarning")}</p>
              <label>
                <input
                  className="unlockMainnet"
                  type="checkbox"
                  checked={risk}
                  disabled={busy}
                  onChange={(event) => acceptRisk(event.target.checked)}
                />
                {t("mainnetConsent")}
              </label>
            </>
          )}
          <button
            type="button"
            className="unlockSave"
            disabled={busy || (confirmRisk && !risk)}
            onClick={enable}
          >
            {t("unlockSave")}
          </button>
        </>
      )}
    </>
  );
}

function Login({ s, busy, send }: Props) {
  const { t } = labels(s);
  const u = s.Unlock;
  const [approved, approve] = useState(false);
  const [risk, acceptRisk] = useState(false);
  const mainnet = s.NetworkName === "mainnet";
  const vote =
    u.Vote === "pass"
      ? t("abstain")
      : u.Vote === "on"
        ? t("for")
        : u.Vote === "off"
          ? t("against")
          : "";
  const eligible =
    u.CanLogin &&
    u.Mode === "auto" &&
    u.Saved &&
    s.Config.Login &&
    !!s.LaunchNonce &&
    !!vote &&
    s.Baker === "running" &&
    !s.Config.WatchOnly;
  const allowed =
    !busy && (u.Login || (eligible && approved && (!mainnet || risk)));
  function toggle() {
    if (!allowed) return;
    approve(false);
    acceptRisk(false);
    send(
      "autoBake",
      u.Login
        ? "off"
        : [
            mainnet ? "confirmed-mainnet" : "confirmed",
            s.NetworkID,
            s.Config.Address,
            s.LocalKey.Address,
            u.Vote,
            s.NetworkName,
            s.LaunchNonce,
          ].join(":"),
    );
  }

  return (
    <div className="unlockLogin">
      <div className="line">
        <h3 className="flex">
          <Power aria-hidden="true" />
          {t("unlockLoginTitle")}
        </h3>
        <span className={u.Login ? "tag active" : "tag"} role="status">
          {t(u.Login ? "enabled" : "disabled")}
        </span>
      </div>
      {!u.Login && !eligible ? (
        <p>{t("unlockLoginNeeds")}</p>
      ) : (
        <>
          <p>{t("unlockLoginHint")}</p>
          <div className="unlockProfile">
            <span>
              {t("publicAddress")} · {s.Config.Address}
            </span>
            <span>
              {t("consensusKey")} · {s.LocalKey.Address}
            </span>
            <strong>
              {t("vote")} · Liquidity Baking · {vote || t("unavailable")}
            </strong>
          </div>
          {!u.Login && (
            <>
              <label>
                <input
                  type="checkbox"
                  checked={approved}
                  disabled={busy}
                  onChange={(e) => approve(e.target.checked)}
                />
                {t("unlockLoginConsent")}
              </label>
              {mainnet && (
                <label>
                  <input
                    type="checkbox"
                    className="unlockMainnet"
                    checked={risk}
                    disabled={busy}
                    onChange={(e) => acceptRisk(e.target.checked)}
                  />
                  {t("mainnetConsent")}
                </label>
              )}
            </>
          )}
          <button
            type="button"
            className="unlockLoginToggle"
            disabled={!allowed}
            onClick={toggle}
          >
            {t(u.Login ? "unlockLoginDisable" : "unlockLoginEnable")}
          </button>
        </>
      )}
    </div>
  );
}
