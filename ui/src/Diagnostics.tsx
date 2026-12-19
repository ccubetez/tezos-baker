import { useEffect, useRef, useState } from "react";
import {
  ArrowRight,
  CircleAlert,
  CircleCheck,
  CircleHelp,
  Download,
  Info,
  LoaderCircle,
  LockKeyhole,
  RefreshCw,
  ShieldAlert,
  TriangleAlert,
  Wrench,
  X,
} from "lucide-react";
import { desktopFormat, type Language } from "./ru";
import type { State } from "./wire";
import type { DiagnosticCheck, Repair } from "./diagnosticTypes";
import { diagnosticItem, diagnosticText } from "./diagnosticLocales";
import "./diagnostics.css";

export { diagnosticTitle } from "./diagnosticLocales";

type Navigation = {
  s: State;
  go: (page: number) => void;
};

type Props = Navigation & {
  busy: boolean;
  send: (
    cmd: string,
    value?: string,
    onError?: (error: string) => void,
  ) => Promise<boolean>;
  titles: string[];
};

function needsAttention(item: DiagnosticCheck) {
  return item.Severity === "error" || item.Severity === "warning";
}

export function diagnosticIssues(s: State) {
  return (s.Diagnostics?.Items ?? [])
    .filter(needsAttention)
    .sort(
      (a, b) => Number(b.Severity === "error") - Number(a.Severity === "error"),
    );
}

export function DiagnosticBanner({ s, go }: Navigation) {
  const issues = diagnosticIssues(s);
  if (!issues.length) return null;
  const l = diagnosticText(s.Language);
  const issue = issues[0];
  return (
    <button
      type="button"
      className="diag-banner"
      data-testid="diagnostic-banner"
      onClick={() => go(8)}
    >
      <TriangleAlert aria-hidden />
      <strong>
        {diagnosticItem(s.Language, issue.ID, issue.Code, issue.Value).label}
      </strong>
      <span>{l("needsAttention")}</span>
      <span className="diag-link">
        {l("title")}
        {issues.length > 1 ? " · " + issues.length : ""}
        <ArrowRight aria-hidden />
      </span>
    </button>
  );
}

const icons = {
  ok: CircleCheck,
  warning: TriangleAlert,
  error: CircleAlert,
  info: Info,
};

function destination({ ID, Code }: DiagnosticCheck) {
  switch (ID) {
    case "octez":
      return Code === "missing" || Code === "services" ? 1 : 7;
    case "network":
    case "clock":
    case "disk":
      return 1;
    case "power":
      return 4;
    case "signer":
    case "delegate":
    case "dal":
      return 2;
    case "attestation":
      return 6;
    case "node":
      return 0;
    default:
      return 3;
  }
}

// Подтверждение привязано к конкретной проверке, сети и виду восстановления.
type Approval = { id: string; code: string; fix: Repair; nonce: string };
function Confirm({
  lang,
  approval,
  network,
  cancel,
  confirm,
}: {
  lang: Language;
  approval: Approval;
  network: string;
  cancel: () => void;
  confirm: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  const l = diagnosticText(lang);
  return (
    <dialog
      ref={ref}
      aria-labelledby="diag-title"
      aria-describedby="diag-body"
      onCancel={cancel}
    >
      <h2 id="diag-title">{l("repair")}</h2>
      <p id="diag-body">
        <b>{network}</b> · {l(approval.fix)}
      </p>
      <div className="actions">
        <button onClick={cancel}>{desktopFormat(lang).t("cancel")}</button>
        <button
          data-testid="diagnostic-confirm"
          className="primary"
          onClick={confirm}
        >
          <Wrench aria-hidden />
          {l("repair")}
        </button>
      </div>
    </dialog>
  );
}

export function Diagnostics({ s, busy, send, go, titles }: Props) {
  const d = s.Diagnostics;
  const lang = s.Language;
  const l = diagnosticText(lang);
  const { locale, count, t } = desktopFormat(lang);
  const [approval, approve] = useState<Approval | null>(null);
  const [notice, setNotice] = useState<
    "exportSuccess" | "exportError" | "stale" | "checkError" | ""
  >("");
  const [dismissed, dismissResult] = useState(false);
  useEffect(() => dismissResult(false), [d?.Repair, d?.Result]);
  const loading = !!d?.Busy;
  const pending = d?.Result === "started";
  const locked = busy || loading || pending;
  const nonce = d?.Nonce;
  const canRepair = !!nonce && !s.Config.WatchOnly && !locked;
  const issues = diagnosticIssues(s);
  const checks = (d?.Items ?? []).filter((item) => !needsAttention(item));
  const valid =
    approval &&
    canRepair &&
    nonce === approval.nonce &&
    issues.some(
      (it) =>
        it.ID === approval.id &&
        it.Code === approval.code &&
        it.Fix === approval.fix,
    );
  useEffect(() => {
    if (approval && !valid) {
      approve(null);
      setNotice("stale");
    }
  }, [approval, valid]);
  if (!d) return <p role="status">{l("noData")}</p>;
  const net = s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet";
  const recent = new Date(d.Checked * 1000);
  const last =
    d.Checked > 0 && Number.isFinite(recent.getTime())
      ? recent.toLocaleString(locale, {
          hour: "2-digit",
          minute: "2-digit",
          second: "2-digit",
        })
      : "";
  const summary = loading
    ? "checking"
    : issues.length
      ? "foundIssues"
      : last && nonce && checks.some((i) => i.Severity === "ok")
        ? "noIssues"
        : "noData";
  const Status = {
    checking: LoaderCircle,
    foundIssues: ShieldAlert,
    noIssues: CircleCheck,
    noData: CircleHelp,
  }[summary];
  const updated = [
    d.UpdatedFrom && l("updatedFrom", d.UpdatedFrom),
    d.OctezUpdated && l("octezUpdated"),
  ]
    .filter(Boolean)
    .join(" · ");
  const showResult =
    !dismissed &&
    (d.Result !== "recovered" ||
      checks.some((item) => item.ID === d.Repair && item.Code !== "idle"));
  const repair = (action: Approval) => {
    approve(null);
    setNotice("");
    void send("diagnosticRepair", action.fix + ":" + action.nonce, () =>
      setNotice("stale"),
    );
  };
  const save = async () => {
    setNotice("");
    if (
      await send("diagnosticExport", s.NetworkName, () =>
        setNotice("exportError"),
      )
    )
      setNotice("exportSuccess");
  };
  function row(item: DiagnosticCheck) {
    const { ID, Severity, Code, Value, Fix } = item;
    const Icon = icons[Severity];
    const { label, detail } = diagnosticItem(lang, ID, Code, Value);
    const attention = needsAttention(item);
    const shortcut =
      (ID === "octez" && ["missing", "services", "update"].includes(Code)) ||
      (ID === "delegate" && ["unconfigured", "pending"].includes(Code));
    const page = destination(item);
    const fix =
      ID === Fix &&
      !s.Config.WatchOnly &&
      (Fix === "node" || Fix === "power" || Fix === "dal")
        ? Fix
        : "";
    return (
      <li
        key={ID}
        data-testid={"diagnostic-item-" + ID}
        className={"diag-row diag-" + Severity}
      >
        <Icon aria-hidden />
        <div>
          <h3>
            {label}
            <span className="diag-sr">{", " + l(Severity)}</span>
          </h3>
          <p>{detail}</p>
        </div>
        {(attention || shortcut) &&
          (fix ? (
            <button
              data-testid={"diagnostic-fix-" + ID}
              className="primary"
              disabled={!canRepair}
              aria-label={l("repair") + " · " + label}
              onClick={() =>
                nonce && approve({ id: ID, code: Code, fix, nonce })
              }
            >
              <Wrench aria-hidden />
              {l("repair")}
            </button>
          ) : (
            <button
              className="text"
              onClick={() => go(page)}
              aria-label={label + " · " + titles[page]}
            >
              {titles[page]} <ArrowRight aria-hidden />
            </button>
          ))}
      </li>
    );
  }
  return (
    <div className="diag-page" data-testid="diagnostic-page">
      <section className="panel diag-summary" aria-labelledby="diag-health">
        <div className="diag-top">
          <span className={"diag-icon diag-" + summary}>
            <Status className={loading ? "spin" : ""} aria-hidden />
          </span>
          <div className="diag-status">
            <h2 id="diag-health" aria-live="polite">
              {l(summary)}
            </h2>
            <small className="diag-schedule">
              {last && (
                <span>
                  {l("checked")} · {last}
                </span>
              )}
              <span>{l("automatic")}</span>
            </small>
          </div>
          <div className="diag-actions">
            <button
              type="button"
              data-testid="diagnostic-scan"
              className="primary"
              disabled={locked}
              aria-busy={loading}
              onClick={() => {
                setNotice("");
                void send("diagnosticCheck", "", () => setNotice("checkError"));
              }}
            >
              <RefreshCw aria-hidden className={loading ? "spin" : ""} />
              {l("check")}
            </button>
            <button
              type="button"
              data-testid="diagnostic-export"
              disabled={locked || !last || !nonce}
              onClick={save}
            >
              <Download aria-hidden />
              {l("export")}
            </button>
          </div>
        </div>
        {updated && (
          <small className="diag-updated" data-testid="diagnostic-updated">
            {updated}
          </small>
        )}
        <small className="diag-privacy">
          <LockKeyhole aria-hidden />
          {l("privacy")}
        </small>
      </section>
      {notice && (
        <div
          role="status"
          data-testid="diagnostic-notice"
          className={
            "notice diag-notice " +
            (notice === "exportSuccess" ? "diag-success" : "")
          }
        >
          {notice === "exportSuccess" ? (
            <CircleCheck aria-hidden />
          ) : (
            <TriangleAlert aria-hidden />
          )}
          <span>{l(notice)}</span>
          <button
            className="text"
            aria-label={t("close")}
            onClick={() => setNotice("")}
          >
            <X aria-hidden />
          </button>
        </div>
      )}
      {d.Result && showResult && (
        <div
          role="status"
          data-testid="diagnostic-result"
          className={
            "notice diag-notice " +
            (pending ? "info" : d.Result === "recovered" ? "diag-success" : "")
          }
        >
          {pending ? (
            <LoaderCircle aria-hidden className="spin" />
          ) : d.Result === "recovered" ? (
            <CircleCheck aria-hidden />
          ) : (
            <TriangleAlert aria-hidden />
          )}
          <span>
            {d.Repair && (
              <strong>
                {diagnosticItem(lang, d.Repair, "unknown").label} ·{" "}
              </strong>
            )}
            {l(d.Result)}
          </span>
          {!pending && (
            <button
              className="text"
              aria-label={t("close")}
              onClick={() => dismissResult(true)}
            >
              <X aria-hidden />
            </button>
          )}
        </div>
      )}
      {!!issues.length && (
        <section
          className="panel diag-issues"
          data-testid="diagnostic-issues"
          aria-labelledby="diag-issues"
        >
          <h2 id="diag-issues">
            {l("attention")}
            <span>{count(issues.length)}</span>
          </h2>
          <ul>{issues.map(row)}</ul>
        </section>
      )}
      {!!checks.length && (
        <section
          className="panel diag-checks"
          data-testid="diagnostic-checks"
          aria-labelledby="diag-checks"
        >
          <h2 id="diag-checks">
            {l(issues.length ? "checks" : "allChecks")}
            <span>{count(checks.length)}</span>
          </h2>
          <ul>{checks.map(row)}</ul>
        </section>
      )}
      {approval && valid && (
        <Confirm
          lang={lang}
          network={net}
          approval={approval}
          cancel={() => approve(null)}
          confirm={() => repair(approval)}
        />
      )}
    </div>
  );
}
