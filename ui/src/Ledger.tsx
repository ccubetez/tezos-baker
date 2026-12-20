import { useId, useState } from "react";
import {
  Cable,
  CircleCheck,
  Fingerprint,
  KeyRound,
  LoaderCircle,
  RefreshCw,
  ShieldCheck,
  TriangleAlert,
  Usb,
} from "lucide-react";
import { desktopFormat } from "./ru";
import type { State, LedgerState } from "./wire";
import { MAINNET, SHADOWNET } from "./wizardFlow";
import "./ledger.css";

const problems = {
  missing: "ledgerMissing",
  multiple: "ledgerMultiple",
  app: "ledgerApp",
  denied: "ledgerDenied",
  changed: "ledgerChanged",
  chain: "ledgerChain",
  path: "ledgerWrongPath",
  unsafe: "ledgerUnsafe",
  timeout: "ledgerTimeout",
  unsupported: "ledgerUnsupported",
  install: "ledgerInstall",
  failed: "ledgerFailed",
  storage: "ledgerStorage",
  lost: "ledgerLost",
} as const;
const blocks = {
  watch: "monitoringHint",
  install: "ledgerInstall",
  vault: "ledgerVault",
  busy: "ledgerBusy",
  account: "ledgerAccount",
  pending: "ledgerPending",
} as const;

export function ledgerProblem(d?: LedgerState) {
  if (!d?.Problem) return d?.Stage === "lost" ? "ledgerLost" : "";
  return Object.prototype.hasOwnProperty.call(problems, d.Problem)
    ? problems[d.Problem as keyof typeof problems]
    : "ledgerFailed";
}

export function ledgerInProgress(d?: LedgerState) {
  return (
    !!d &&
    (d.Busy || ["scan", "review", "authorize", "check"].includes(d.Stage))
  );
}

type Props = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
  go: (index: number) => void;
};

// A pending approval never survives a change of network, account, review or device.
export function LedgerPanel(props: Props) {
  const { s } = props;
  const d = s.Ledger;
  if (!d || s.Config.WatchOnly) return null;
  const id = [
    s.NetworkID,
    s.NetworkName,
    s.Config.Network,
    s.Config.Address,
    d.Scope,
    d.Stage,
    d.Selected,
    d.Model,
    d.Version,
    d.Index,
    d.PublicKey,
    d.Address,
    d.Authorized,
    d.Block,
    d.Problem,
  ].join(":");
  return <LedgerControls key={id} {...props} d={d} />;
}

function LedgerControls({ s, busy, send, d, go }: Props & { d: LedgerState }) {
  const heading = useId();
  const [consent, approve] = useState(false);
  const [switching, setSwitch] = useState(false);
  const net = s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet";
  const { t } = desktopFormat(s.Language, net);
  const working = ledgerInProgress(d);
  const review = d.Stage === "review";
  const selected = d.Selected;
  const signerActive = selected && s.ManagedSigner === "ready";
  const verified =
    selected && d.Verified && !working && !d.Problem && d.Stage !== "lost";
  const error = ledgerProblem(d);
  const block =
    d.Block &&
    (Object.prototype.hasOwnProperty.call(blocks, d.Block)
      ? blocks[d.Block as keyof typeof blocks]
      : "ledgerBusy");
  // Unlock.Busy also covers Ledger review. Block is the controller's
  // separate guard for hardware commands and excludes that review.
  const locked =
    busy || !d.Scope || !!s.LaunchStage || s.LocalKey?.State === "creating";
  const disabled = locked || !!block;
  const localDisabled =
    locked || (!!block && !["install", "account", "vault"].includes(d.Block));
  const path = "m/44'/1729'/" + d.Index + "'/0'";
  const canPair =
    review &&
    !selected &&
    !d.Busy &&
    s.Config.Network === s.NetworkName &&
    ((s.NetworkName === "mainnet" && s.NetworkID === MAINNET) ||
      (s.NetworkName === "shadownet" && s.NetworkID === SHADOWNET)) &&
    /^tz[1-4][1-9A-HJ-NP-Za-km-z]{33}$/.test(s.Config.Address) &&
    d.Address !== s.Config.Address &&
    /^tz1[1-9A-HJ-NP-Za-km-z]{33}$/.test(d.Address) &&
    /^edpk[1-9A-HJ-NP-Za-km-z]{50}$/.test(d.PublicKey) &&
    d.Index === (net === "Mainnet" ? 1 : 2) &&
    !error;
  const status = review
    ? t("ledgerReview")
    : working
      ? t("ledgerChecking")
      : error
        ? t("unavailable")
        : verified
          ? t(signerActive ? "connected" : "ledgerChecked")
          : selected
            ? t("ledgerWaiting")
            : "";
  const sendScoped = (
    cmd:
      | "ledgerCancel"
      | "ledgerCheck"
      | "ledgerPair"
      | "ledgerScan"
      | "ledgerLocal",
  ) => {
    if (busy || !d.Scope) return;
    if (
      cmd !== "ledgerCancel" &&
      (cmd === "ledgerLocal" ? localDisabled : disabled)
    )
      return;
    if (cmd === "ledgerPair" && (!canPair || !consent)) return;
    if (cmd === "ledgerLocal" && (!selected || !switching)) return;
    approve(false);
    setSwitch(false);
    void send(cmd, d.Scope);
  };
  return (
    <section
      className="panel ledgerPanel"
      data-testid="ledger-panel"
      aria-labelledby={heading}
    >
      <div className="ledgerHeading">
        <h3 id={heading} className="flex">
          <span className="rowIcon">
            <Usb aria-hidden />
          </span>
          <span>
            Ledger <small>{t("ledgerExperimental")}</small>
          </span>
        </h3>
        {status && (
          <span
            role="status"
            className={"tag " + (verified ? "active" : "waiting")}
          >
            {working && !review ? (
              <LoaderCircle aria-hidden className="spin" />
            ) : verified ? (
              <CircleCheck aria-hidden />
            ) : (
              <i />
            )}
            {status}
          </span>
        )}
      </div>
      {!working && !selected && (
        <div>
          <small className="ledgerModels">
            Nano S Plus · Nano X · Stax · Flex · Tezos Baking 2.x
          </small>
          <p>{t("ledgerSetup")}</p>
          <small>{t("ledgerPrivate")}</small>
        </div>
      )}
      {(selected || review || working) && (
        <div className="ledgerDetails">
          {(d.Model || d.Version) && (
            <div>
              <small>Ledger</small>
              <span>{[d.Model, d.Version].filter(Boolean).join(" · ")}</span>
            </div>
          )}
          <div>
            <small>{net}</small>
            <code>{s.NetworkID}</code>
          </div>
          <div>
            <small>{t("ledgerPath")} · Ed25519</small>
            <code>{path}</code>
          </div>
          {review && (
            <div>
              <small>{t("publicAddress")}</small>
              <code>{s.Config.Address}</code>
            </div>
          )}
          {!!d.Address && (
            <div>
              <small>{t("keyAddress")}</small>
              <code>{d.Address}</code>
            </div>
          )}
          {review && (
            <div>
              <small>{t("publicKey")}</small>
              <code>{d.PublicKey}</code>
            </div>
          )}
        </div>
      )}
      {working && !review && (
        <p role="status">
          {t(
            d.Stage === "authorize"
              ? "ledgerApproving"
              : d.Stage === "check"
                ? "ledgerChecking"
                : "ledgerScanning",
          )}
        </p>
      )}
      {selected && !working && !switching && (
        <p>{t(verified ? "ledgerKeep" : "ledgerNeedCheck")}</p>
      )}
      {review && (
        <>
          <p>{t("ledgerApproving")}</p>
          {net === "Mainnet" && (
            <div className="ledgerAlert">
              <TriangleAlert aria-hidden />
              {t("mainnetWarning")}
            </div>
          )}
          <label className="ledgerConsent">
            <input
              data-testid="ledger-consent"
              type="checkbox"
              checked={consent}
              disabled={disabled || !canPair}
              onChange={(e) => approve(e.target.checked)}
            />
            {t("ledgerConsent")}
          </label>
        </>
      )}
      {(error || (review && !canPair)) && (
        <div data-testid="ledger-problem" className="ledgerAlert" role="alert">
          <TriangleAlert aria-hidden />
          {t(error || "ledgerUnsafe")}
        </div>
      )}
      {block && (!working || review) && (
        <div data-testid="ledger-block" className="ledgerBlock">
          <span>{t(block)}</span>
          {d.Block === "vault" && (
            <button className="text" onClick={() => go(4)}>
              {t("settings")}
            </button>
          )}
          {d.Block === "install" && (
            <button className="text" onClick={() => go(1)}>
              {t("openComputer")}
            </button>
          )}
        </div>
      )}
      {switching && (
        <div className="ledgerAlert" role="status">
          <TriangleAlert aria-hidden />
          {t("ledgerLocalConfirm")}
        </div>
      )}
      <div className="ledgerActions">
        {working ? (
          <>
            {d.Stage !== "authorize" && (d.Busy || review) && (
              <button
                type="button"
                data-testid="ledger-cancel"
                disabled={busy || !d.Scope}
                onClick={() => sendScoped("ledgerCancel")}
              >
                {t("cancelLabel")}
              </button>
            )}
            {review && (
              <button
                type="button"
                className="primary"
                data-testid="ledger-pair"
                disabled={disabled || !canPair || !consent}
                onClick={() => sendScoped("ledgerPair")}
              >
                <ShieldCheck aria-hidden />
                {t(d.Authorized ? "ledgerPair" : "ledgerAuthorize")}
              </button>
            )}
          </>
        ) : switching ? (
          <>
            <button type="button" onClick={() => setSwitch(false)}>
              {t("cancelLabel")}
            </button>
            <button
              type="button"
              className="primary"
              data-testid="ledger-local-confirm"
              disabled={localDisabled}
              onClick={() => sendScoped("ledgerLocal")}
            >
              <KeyRound aria-hidden />
              {t("ledgerLocal")}
            </button>
          </>
        ) : selected ? (
          <>
            <button
              type="button"
              data-testid="ledger-check"
              disabled={disabled || s.LocalKey?.State !== "ready"}
              onClick={() => sendScoped("ledgerCheck")}
            >
              <RefreshCw aria-hidden />
              {t("ledgerCheck")}
            </button>
            <button
              type="button"
              className="text"
              data-testid="ledger-local"
              disabled={localDisabled}
              onClick={() => setSwitch(true)}
            >
              <KeyRound aria-hidden />
              {t("ledgerLocal")}
            </button>
          </>
        ) : (
          <button
            type="button"
            data-testid="ledger-scan"
            disabled={disabled}
            onClick={() => sendScoped("ledgerScan")}
          >
            <Cable aria-hidden />
            {t("ledgerScan")}
          </button>
        )}
      </div>
      {selected && !working && !switching && (
        <small className="ledgerNote">
          <Fingerprint aria-hidden />
          {t("ledgerNoAuto")}
        </small>
      )}
    </section>
  );
}
