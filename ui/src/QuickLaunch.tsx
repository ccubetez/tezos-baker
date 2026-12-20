import { useId, useRef, useState } from "react";
import { Power, ShieldAlert, Zap } from "lucide-react";
import { desktopFormat } from "./ru";
import type { State } from "./wire";
import { fresh, MAINNET, SHADOWNET } from "./wizardFlow";
import { ledgerInProgress, ledgerProblem } from "./Ledger";
import { UnlockSettings } from "./UnlockSettings";
import "./quickLaunch.css";

export { MAINNET, SHADOWNET } from "./wizardFlow";
export const PROTOCOL_026 =
  "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy";

export function validLocalKey(key: State["LocalKey"]) {
  return (
    key?.State === "ready" &&
    /^tz1[1-9A-HJ-NP-Za-km-z]{33}$/.test(key.Address) &&
    /^edpk[1-9A-HJ-NP-Za-km-z]{50}$/.test(key.PublicKey)
  );
}

export function syncedNetwork(s: State) {
  return (
    s.Task === "node" &&
    s.Phase === "ready" &&
    s.Node.Synced &&
    s.Node.ChainID === (s.NetworkName === "mainnet" ? MAINNET : SHADOWNET) &&
    s.NetworkID === s.Node.ChainID
  );
}

// Presentation guard only. The controller rechecks the chain and signer before signing.
function hasLaunchProfile(s: State): boolean {
  const { Config: c, LocalKey: key, Wallet: wallet } = s;
  return (
    !!s.LaunchNonce &&
    !s.LaunchStage &&
    !ledgerInProgress(s.Ledger) &&
    (!s.Ledger?.Selected ||
      (!ledgerProblem(s.Ledger) &&
        s.Ledger.Address === key?.Address &&
        s.Ledger.PublicKey === key?.PublicKey)) &&
    !c.WatchOnly &&
    !s.PendingAction &&
    !wallet?.Busy &&
    !wallet?.Pending &&
    (!wallet?.Connected || wallet.Address === c.Address) &&
    s.Baker === "off" &&
    s.LocalNode &&
    s.LocalServices &&
    (s.NetworkName === "mainnet" || s.NetworkName === "shadownet") &&
    c.Network === s.NetworkName &&
    s.NetworkID === (s.NetworkName === "mainnet" ? MAINNET : SHADOWNET) &&
    !!c.Address &&
    validLocalKey(key) &&
    key.Address !== c.Address
  );
}

export function canColdLaunch(s: State): boolean {
  const c = s.Config;
  return (
    hasLaunchProfile(s) &&
    c.Consent &&
    (c.Wizard === "new" || c.Wizard === "dashboard") &&
    /^tz[1-4][1-9A-HJ-NP-Za-km-z]{33}$/.test(c.Address) &&
    s.Phase === "idle" &&
    !s.Task &&
    !s.Fresh &&
    !s.Offer &&
    !s.Report &&
    s.DAL === "off" &&
    (s.ManagedSigner === "off" || s.ManagedSigner === "failed") &&
    s.Signer !== "ready"
  );
}

export function canQuickLaunch(s: State, now: number): boolean {
  if (!s.Task) return canColdLaunch(s);
  const { Config: c, Report: r } = s;
  return (
    hasLaunchProfile(s) &&
    s.ManagedSigner !== "starting" &&
    (s.Signer !== "ready" || s.ManagedSigner === "ready") &&
    syncedNetwork(s) &&
    (!s.Ledger?.Selected || !r?.companion) &&
    ((s.NetworkName !== "mainnet" && !s.Ledger?.Selected) ||
      s.Node.Protocol === PROTOCOL_026) &&
    fresh(s.Node.HeadTime, now) &&
    !!r &&
    r.address === c.Address &&
    r.delegate === "active" &&
    r.ready &&
    !r.forbidden &&
    !r.pending &&
    r.pendingCount === 0 &&
    fresh(r.headTime, now) &&
    r.consensus === s.LocalKey.Address &&
    r.companion !== c.Address
  );
}

const stages = {
  node: [0, "quickNode"],
  dal: [1, "quickDal"],
  signer: [2, "quickSigner"],
  verify: [3, "quickVerify"],
  baker: [4, "quickBaker"],
} as const;

export const launchErrors = {
  interrupted: "quickInterrupted",
  timeout: "quickTimeout",
  signer: "signerFailure",
  dal: "quickDalError",
  changed: "conditionsChanged",
  failed: "quickFailed",
  cancelled: "cancelled",
} as const;

type Props = {
  children?: React.ReactNode;
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
};

export function QuickLaunch(props: Props) {
  const { s, send } = props;
  const { t } = desktopFormat(
    s.Language,
    s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet",
  );
  const title = useId();
  const [cancelling, setCancelling] = useState(false);
  const stage = s.LaunchStage && stages[s.LaunchStage];
  const error = s.LaunchError && launchErrors[s.LaunchError];
  const progressText =
    stage &&
    (s.LaunchStage === "signer" && s.Ledger?.Selected
      ? t("ledgerChecking")
      : s.LaunchStage === "signer" && s.Unlock?.Saved
        ? t(
            s.Unlock.Mode === "touch"
              ? "unlockVerifyTouch"
              : "unlockVerifyAuto",
          )
        : t(stage[1]));
  const identity = [
    s.LaunchNonce,
    s.Ledger?.Selected,
    s.Ledger?.Scope,
    s.Ledger?.Stage,
    s.Ledger?.Problem,
    s.Ledger?.Verified,
    s.Unlock?.Mode,
    s.Unlock?.Saved,
    s.Task,
    s.NetworkID,
    s.Config.Address,
    s.LocalKey?.Address,
    s.LocalKey?.PublicKey,
    s.Report?.companion,
  ].join(":");
  return (
    <section className="quickLaunch" aria-labelledby={title}>
      <h3 id={title}>
        <Zap aria-hidden="true" />
        {t("quickTitle")}
      </h3>
      {props.children}
      {stage ? (
        <div className="quickProgress">
          <div role="status" aria-atomic="true">
            {stage[0] > 0 && <strong>{stage[0]} / 4 </strong>}
            {progressText || undefined}
            <progress
              aria-label={progressText || undefined}
              max={4}
              value={stage[0] || undefined}
            />
          </div>
          <button
            type="button"
            disabled={cancelling}
            onClick={async () => {
              setCancelling(true);
              try {
                await send("cancelLaunch");
              } finally {
                setCancelling(false);
              }
            }}
          >
            {t("cancelStartup")}
          </button>
        </div>
      ) : (
        <>
          {error && !s.Unlock?.Error && (
            <p className="quickFeedback" role="status">
              {t(
                s.Ledger?.Selected && s.LaunchError === "signer"
                  ? "ledgerFailed"
                  : error,
              )}
            </p>
          )}
          <UnlockSettings s={s} send={send} busy={props.busy} compact />
          {canQuickLaunch(s, Date.now()) ? (
            <LaunchApproval key={identity} {...props} t={t} />
          ) : (
            !error && <p role="status">{t("conditionsChanged")}</p>
          )}
        </>
      )}
    </section>
  );
}

function LaunchApproval({
  s,
  busy,
  send,
  t,
}: Props & { t: ReturnType<typeof desktopFormat>["t"] }) {
  const [vote, setVote] = useState("");
  const [approved, approve] = useState(false);
  const [risk, acceptRisk] = useState(false);
  const submitting = useRef(false);
  const mainnet = s.NetworkName === "mainnet";
  const cold = canColdLaunch(s);
  const allowed =
    !busy &&
    !s.Unlock?.Busy &&
    approved &&
    (!mainnet || risk) &&
    ["pass", "on", "off"].includes(vote);

  async function launch() {
    if (!allowed || submitting.current || !canQuickLaunch(s, Date.now()))
      return;
    submitting.current = true;
    approve(false);
    acceptRisk(false);
    setVote("");
    try {
      await send(
        cold ? "launchCold" : "launch",
        [
          "confirmed",
          s.NetworkID,
          s.Config.Address,
          s.LocalKey.Address,
          s.Report?.companion || "",
          vote,
          mainnet ? "mainnet" : "shadownet",
          s.LaunchNonce,
        ].join(":"),
      );
    } finally {
      submitting.current = false;
    }
  }

  return (
    <>
      <p>
        {t(
          cold
            ? "quickColdHint"
            : s.Ledger?.Selected
              ? "ledgerQuick"
              : "quickHint",
        )}
      </p>
      {s.Ledger?.Selected && (
        <p>
          {t("ledgerLaunch")} {t("ledgerKeep")}
        </p>
      )}
      <p className="quickWarning">
        <ShieldAlert aria-hidden="true" />
        <span>
          {mainnet && t("mainnetWarning") + " "}
          {t(
            s.Ledger?.Selected
              ? "ledgerBakingWarning"
              : mainnet
                ? "mainnetBakingWarning"
                : "bakingWarning",
          )}
        </span>
      </p>
      <div>
        <label>
          <input
            type="checkbox"
            checked={approved}
            onChange={(event) => approve(event.target.checked)}
          />
          {t(s.Ledger?.Selected ? "ledgerLaunchConsent" : "quickConsent")}
        </label>
        {mainnet && (
          <label>
            <input
              type="checkbox"
              checked={risk}
              onChange={(event) => acceptRisk(event.target.checked)}
            />
            {t("mainnetConsent")}
          </label>
        )}
      </div>
      <div className="quickActions">
        <label>
          {t("liquidityBakingVote")}
          <select
            value={vote}
            onChange={(event) => setVote(event.target.value)}
          >
            <option value="">{t("selectVote")}</option>
            <option value="pass">{t("abstain")}</option>
            <option value="on">{t("for")}</option>
            <option value="off">{t("against")}</option>
          </select>
        </label>
        <button
          type="button"
          className="primary quickStart"
          disabled={!allowed}
          onClick={launch}
        >
          <Power aria-hidden="true" />
          {t("startBaker")}
        </button>
      </div>
    </>
  );
}
