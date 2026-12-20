import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  ArrowDownToLine,
  ArrowRight,
  CalendarClock,
  ChevronRight,
  CircleCheck,
  FlaskConical,
  FolderOpen,
  Info,
  LoaderCircle,
  PackageOpen,
  Power,
  RefreshCw,
  Server,
  ShieldCheck,
  TriangleAlert,
  type LucideIcon,
} from "lucide-react";
import { desktopFormat } from "./ru";
import type { State } from "./wire";
import type { UpdateState } from "./updateTypes";
import { updateText, type UpdateMessage } from "./updateLocales";
import "./updates.css";

export { updateTitle } from "./updateLocales";

type Props = {
  s: State;
  busy: boolean;
  send: (
    cmd: string,
    value?: string,
    onError?: (error: string) => void,
  ) => Promise<boolean>;
  go: (page: number) => void;
};

const errors: Record<Exclude<UpdateState["Error"], "">, UpdateMessage> = {
  network: "networkError",
  integrity: "integrityError",
  disk: "diskError",
  install: "installError",
  config: "configError",
  cancelled: "cancelled",
  manual: "manualHint",
  octez: "octezError",
  stale: "stale",
  busy: "busy",
};
const descriptions: Record<UpdateState["Octez"], UpdateMessage> = {
  current: "approved",
  available: "approved",
  external: "externalInfo",
  missing: "missingInfo",
  invalid: "invalidInfo",
  newer: "newerInfo",
  blocked: "blockedInfo",
};
const tasks = {
  check: "checking",
  download: "downloading",
  apply: "installing",
  octez: "upgrading",
} as const;

function Product({
  name,
  source,
  status,
  label,
  from,
  to,
  children,
}: {
  name: string;
  source: string;
  status: UpdateMessage;
  label: string;
  from: string;
  to?: string;
  children: ReactNode;
}) {
  const octez = name === "Octez";
  const tone =
    status === "ready" || status === "installed" || status === "current"
      ? "active"
      : status === "manual" || status === "invalid" || status === "blocked"
        ? "waiting"
        : status === "available"
          ? "up-available"
          : "";
  return (
    <section
      className="panel up-product"
      data-testid={octez ? "updates-octez" : "updates-app"}
    >
      <div className="up-heading">
        {octez ? (
          <span className="up-logo">
            <Server aria-hidden />
          </span>
        ) : (
          <img src="/logo.svg" alt="" width="42" height="42" />
        )}
        <div>
          <h3>{name}</h3>
          <small>{source}</small>
        </div>
        <span className={"tag " + tone}>
          {tone === "active" ? <CircleCheck aria-hidden /> : <i />}
          {label}
        </span>
      </div>
      {(from || to) && (
        <div className="up-versions">
          {from && <strong>{from}</strong>}
          {to && to !== from && (
            <>
              {from && <ArrowRight aria-hidden />}
              <strong className="up-next">{to}</strong>
            </>
          )}
        </div>
      )}
      {children}
    </section>
  );
}

function Option({
  checked,
  disabled,
  label,
  hint,
  icon: Icon,
  name,
  send,
}: {
  checked: boolean;
  disabled: boolean;
  label: string;
  hint: string;
  icon: LucideIcon;
  name: "Daily" | "Download" | "Previews" | "Automatic";
  send: Props["send"];
}) {
  const id = "updates-" + name.toLowerCase();
  return (
    <div className="row up-option">
      <Icon aria-hidden />
      <div className="rowName">
        <b>{label}</b>
        <small id={id + "-hint"}>{hint}</small>
      </div>
      <button
        className="switch"
        role="switch"
        aria-label={label}
        aria-describedby={id + "-hint"}
        aria-checked={checked}
        disabled={disabled}
        data-testid={id}
        onClick={() => send("update" + name, checked ? "off" : "on")}
      >
        <i />
      </button>
    </div>
  );
}

function Confirm({
  title,
  body,
  preview,
  cancel,
  confirm,
  onConfirm,
  onCancel,
}: {
  title: string;
  body: string;
  preview: string;
  cancel: string;
  confirm: string;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-labelledby="up-title"
      aria-describedby="up-note"
      onCancel={onCancel}
    >
      <h2 id="up-title">{title}</h2>
      <p id="up-note">{body}</p>
      {preview && (
        <div className="notice">
          <TriangleAlert aria-hidden />
          {preview}
        </div>
      )}
      <div className="actions">
        <button onClick={onCancel}>{cancel}</button>
        <button
          className="primary"
          data-testid="updates-confirm"
          onClick={onConfirm}
        >
          {confirm}
        </button>
      </div>
    </dialog>
  );
}

export function Updates({ s, busy, send, go }: Props) {
  const u = s.Updates;
  const l = updateText(s.Language);
  const { locale, size, t } = desktopFormat(s.Language);
  const [approval, setApproval] = useState("");
  const appBlocked = !!u?.Block && u.Block !== "watch";
  // Повторное подтверждение после смены версии или возобновления работы.
  useEffect(() => {
    if (appBlocked || u?.Task || !u?.Ready || u?.Nonce !== approval)
      setApproval("");
  }, [appBlocked, u?.Task, u?.Ready, u?.Nonce, approval]);
  if (!u) return <p role="status">{l("loading")}</p>;
  const net = s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet";
  const mac = s.Machine.OS === "darwin";
  const channel = u.Previews ? "previewChannel" : "stable";
  const check = u.Task === "check";
  const locked = busy || !!u.Task || u.Restart;
  const appReady =
    !!u.Latest && u.Ready && !u.Restart && u.Error !== "integrity";
  const offerApp = !!u.Latest && !u.Restart;
  const canInstall =
    appReady && !appBlocked && !u.Manual && !locked && !!u.Nonce;
  const managed = u.Octez === "available" || u.Octez === "current";
  const watchOnly = s.Config?.WatchOnly || u.Block === "watch";
  const upgrade = u.Octez === "available" && !u.Restart;
  const progress =
    u.Total > 0
      ? Math.max(0, Math.min(100, Math.floor((u.Done / u.Total) * 100)))
      : null;
  const status: UpdateMessage = u.Restart
    ? "installed"
    : u.Manual
      ? "manual"
      : appReady
        ? "ready"
        : offerApp
          ? "available"
          : u.Checked &&
              !check &&
              u.Error !== "network" &&
              u.Error !== "integrity"
            ? "current"
            : "unchecked";
  const updated = u.Updated && u.Octez === "current" && !u.Block;
  const octezStatus = updated ? "installed" : u.Octez;
  const notice =
    !u.Task &&
    !u.Restart &&
    u.Block &&
    (u.Block === "watch" || appReady || upgrade);
  const recent = new Date(u.Checked * 1000);
  const appInfo = u.Restart
    ? mac
      ? "restartMac"
      : "restartLinux"
    : u.Manual
      ? "manualHint"
      : appReady
        ? "downloaded"
        : offerApp
          ? "beforeDownload"
          : "source";
  const date =
    u.Checked > 0 && Number.isFinite(recent.getTime())
      ? recent.toLocaleString(locale, {
          day: "numeric",
          month: "short",
          hour: "2-digit",
          minute: "2-digit",
        })
      : "";
  return (
    <div className="up-page" data-testid="updates-page">
      <div className="up-summary">
        <div>
          <h3>{l(channel)}</h3>
          <small>{date ? l("checked") + " · " + date : l("never")}</small>
        </div>
        {u.Task
          ? u.Task !== "apply" && (
              <button
                disabled={busy}
                data-testid="updates-cancel"
                onClick={() => send("updateCancel")}
              >
                {l("cancel")}
              </button>
            )
          : !u.Restart && (
              <button
                disabled={busy}
                className="primary"
                data-testid="updates-check"
                onClick={() => send("updateCheck")}
              >
                <RefreshCw aria-hidden />
                {l("check")}
              </button>
            )}
      </div>
      {u.Task && (
        <div className="up-progress" data-testid="updates-progress">
          <div className="up-heading">
            <LoaderCircle className="spin" aria-hidden />
            <strong role="status">{l(tasks[u.Task])}</strong>
            {progress !== null && (
              <span>
                {size(u.Done)} / {size(u.Total)} · {progress}%
              </span>
            )}
          </div>
          {progress !== null && (
            <progress
              max={100}
              value={progress}
              aria-label={l(tasks[u.Task])}
            />
          )}
        </div>
      )}
      {u.Error && !u.Task && !(u.Error === "manual" && u.Manual) && (
        <div
          className={u.Error === "cancelled" ? "notice info" : "notice"}
          role="alert"
          data-testid="updates-error"
        >
          {u.Error === "cancelled" ? (
            <Info aria-hidden />
          ) : (
            <TriangleAlert aria-hidden />
          )}
          {l(errors[u.Error])}
        </div>
      )}
      <div className="up-products">
        <Product
          name="Tezos Baker"
          source={[
            mac ? "macOS" : "Linux",
            s.Machine.Arch === "arm64"
              ? mac
                ? "Apple Silicon"
                : "ARM64"
              : mac
                ? "Intel"
                : "x86-64",
          ].join(" · ")}
          status={status}
          label={l(status)}
          from={u.Current}
          to={u.Latest}
        >
          {u.Current === "1.0.0" && !offerApp && !u.Restart && (
            <p>{l("firstStable")}</p>
          )}
          <p>
            {u.Preview && u.Latest && (
              <b className="up-preview">{l("preview")} · </b>
            )}
            {l(appInfo)}
          </p>
          {u.Restart ? (
            <div className="up-actions">
              <button
                className="primary"
                disabled={busy}
                data-testid="updates-quit"
                onClick={() => send("quit")}
              >
                <Power aria-hidden />
                {l("quit")}
              </button>
            </div>
          ) : (
            offerApp && (
              <div className="up-actions">
                {appReady || u.Manual ? (
                  <>
                    {!u.Manual && (
                      <button
                        className="primary"
                        disabled={!canInstall}
                        data-testid="updates-apply"
                        onClick={() => setApproval(u.Nonce)}
                      >
                        <PackageOpen aria-hidden />
                        {l("apply")}
                      </button>
                    )}
                    <button
                      disabled={locked}
                      data-testid="updates-reveal"
                      onClick={() => send("updateReveal")}
                    >
                      <FolderOpen aria-hidden />
                      {l("reveal")}
                    </button>
                  </>
                ) : (
                  <button
                    className="primary"
                    disabled={locked || !u.Nonce}
                    data-testid="updates-fetch"
                    onClick={() => send("updateFetch", u.Nonce)}
                  >
                    <ArrowDownToLine aria-hidden />
                    {l("fetch")}
                    {u.Size > 0 && " · " + size(u.Size)}
                  </button>
                )}
              </div>
            )
          )}
        </Product>
        <Product
          name="Octez"
          source={net}
          status={octezStatus}
          label={l(octezStatus)}
          from={u.Installed}
          to={upgrade ? u.Target : undefined}
        >
          <p>{l(updated ? "updated" : descriptions[u.Octez], u.Target)}</p>
          {upgrade && (
            <div className="up-actions">
              <button
                className="primary"
                data-testid="updates-upgrade"
                disabled={locked || watchOnly || !!u.Block || !u.Nonce}
                onClick={() => send("updateOctez", u.Nonce)}
              >
                <RefreshCw aria-hidden />
                {l("upgrade")}
              </button>
            </div>
          )}
        </Product>
      </div>
      {notice && u.Block && u.Block !== "restart" && (
        <div className="notice info up-notice">
          <Info aria-hidden />
          <span>{l(u.Block)}</span>
          {u.Block === "running" && (
            <button
              className="text"
              data-testid="updates-overview"
              onClick={() => go(0)}
            >
              {t("overview")}
              <ChevronRight aria-hidden />
            </button>
          )}
        </div>
      )}
      <section className="panel up-prefs">
        <div className="up-heading">
          <h3>{l("preferences")}</h3>
          <span className="tag">{net}</span>
        </div>
        <Option
          name="Daily"
          checked={u.Daily}
          disabled={locked}
          label={l("daily")}
          hint={l("dailyHint")}
          icon={CalendarClock}
          send={send}
        />
        <Option
          name="Download"
          checked={u.Download}
          disabled={locked || !u.Daily}
          label={l("download")}
          hint={l(u.Daily ? "downloadHint" : "needDaily")}
          icon={ArrowDownToLine}
          send={send}
        />
        <Option
          name="Previews"
          checked={u.Previews}
          disabled={locked}
          label={l("previews")}
          hint={l("previewHint")}
          icon={FlaskConical}
          send={send}
        />
        <Option
          name="Automatic"
          checked={u.Automatic}
          disabled={locked || (!u.Automatic && (!managed || watchOnly))}
          label={l("automatic")}
          hint={l(
            watchOnly
              ? "watch"
              : managed
                ? "automaticHint"
                : descriptions[u.Octez],
          )}
          icon={ShieldCheck}
          send={send}
        />
      </section>
      {canInstall && approval === u.Nonce && (
        <Confirm
          title={l("confirmation", u.Latest)}
          body={l(mac ? "confirmMac" : "confirmLinux")}
          preview={u.Preview ? l("previewRisk") : ""}
          cancel={l("cancel")}
          confirm={l("confirm")}
          onCancel={() => setApproval("")}
          onConfirm={() => {
            setApproval("");
            void send("updateApply", approval);
          }}
        />
      )}
    </div>
  );
}
