import { useId, useState } from "react";
import {
  ArrowUpRight,
  ChevronDown,
  Clock3,
  Globe2,
  LockKeyhole,
  Percent,
  Pencil,
  ShieldCheck,
  TriangleAlert,
} from "lucide-react";
import { desktopFormat } from "./ru";
import { PROTOCOL_026, syncedNetwork } from "./QuickLaunch";
import { fresh } from "./wizardFlow";
import type { State, StakingPolicy as Policy, Report } from "./wire";
import {
  capacity,
  fieldText,
  formatXTZ,
  maxEdge,
  policyETA,
  target,
} from "./policyMath";
import { policyLabels } from "./policyLocales";
import "./stakingPolicy.css";

type Props = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
  compact?: boolean;
};
type Data = Props & { p: Policy; r: Report };
const formattable = (n: number) =>
  Number.isInteger(n) && n >= 0 && n <= 2147483647;
function supported(p?: Policy | null): p is Policy {
  return (
    !!p &&
    formattable(p.Limit) &&
    formattable(p.Edge) &&
    p.Edge <= maxEdge &&
    formattable(p.MaxLimit) &&
    p.MaxLimit > 0 &&
    formattable(p.Delay) &&
    (p.Pending === null ||
      (Array.isArray(p.Pending) &&
        p.Pending.every(
          (q) =>
            q &&
            formattable(q.Cycle) &&
            formattable(q.Limit) &&
            formattable(q.Edge) &&
            q.Edge <= maxEdge,
        )))
  );
}
function ready(s: State, now: number) {
  const r = s.Report;
  return (
    !!s.Config.Address &&
    s.Config.Network === s.NetworkName &&
    (s.NetworkName === "shadownet" || s.NetworkName === "mainnet") &&
    syncedNetwork(s) &&
    fresh(s.Node.HeadTime, now) &&
    !!r &&
    r.address === s.Config.Address &&
    fresh(r.headTime, now)
  );
}
function Stat({ name, value }: { name: string; value: string }) {
  return (
    <div>
      <small>{name}</small>
      <strong>{value}</strong>
    </div>
  );
}

export function StakingPolicy(props: Props) {
  const { s, compact, busy, send } = props;
  const { t } = desktopFormat(s.Language);
  const l = policyLabels(s.Language);
  const [expanded, expand] = useState<boolean>();
  const title = useId(),
    body = useId();
  const r = s.Report,
    p = r?.policy,
    now = Date.now();
  const valid = ready(s, now);
  const active = valid && r?.delegate === "active" && !r.forbidden;
  const readable =
    valid && r && supported(p) && s.Node.Protocol === PROTOCOL_026;
  const recover = s.PendingAction === "policy";
  const blocked =
    !!s.Config.WatchOnly ||
    !active ||
    !!s.LaunchStage ||
    !!s.Wallet?.Busy ||
    !!s.Unlock?.Busy;
  const pending = !!(readable && p.Pending?.length);
  const show = !compact || (expanded ?? (recover || pending));
  const summary = readable ? l(p.Limit ? "public" : "private") : "";
  const disabled = busy || blocked;
  return (
    <section
      className={
        compact ? "stakingPolicy policyCompact" : "panel stakingPolicy"
      }
      aria-labelledby={title}
    >
      {compact ? (
        <button
          type="button"
          className="policyDetails"
          id={title}
          aria-expanded={show}
          aria-controls={show ? body : undefined}
          onClick={() => expand(!show)}
        >
          <Percent aria-hidden="true" />
          {l("title")}
          <span>{!show && pending ? l("pending") : summary}</span>
          <ChevronDown aria-hidden="true" />
        </button>
      ) : (
        <div className="policyHead">
          <h3 id={title}>
            <Percent aria-hidden="true" />
            {l("title")}
          </h3>
          {summary && p && (
            <span className="policyStatus">
              {p.Limit ? <Globe2 /> : <LockKeyhole />}
              {summary}
            </span>
          )}
        </div>
      )}
      {show && (
        <div id={body} className="policyBody">
          {readable && p && r ? (
            <PolicySummary {...props} p={p} r={r} />
          ) : (
            <p>
              {!s.Config.Address
                ? t("addAnAddress")
                : !valid
                  ? l("stale")
                  : !active
                    ? t("needActiveDelegate")
                    : l("unsupported")}
            </p>
          )}
          {s.Config.WatchOnly ? (
            <p>{l("observe")}</p>
          ) : recover ? (
            <div className="policyActions">
              <p>{l("wait")}</p>
              <button
                type="button"
                className="policyRecover"
                disabled={disabled || !readable}
                onClick={() => send("openTemple", "policy")}
              >
                {l("recover")} <ArrowUpRight />
              </button>
            </div>
          ) : s.PendingAction ? (
            <p>{l("wait")}</p>
          ) : readable && r && p && !p.Pending?.length && active ? (
            <PolicyEditor
              {...props}
              key={[
                s.NetworkID,
                s.Config.Address,
                p.Limit,
                p.Edge,
                p.MaxLimit,
                p.Delay,
              ].join(":")}
              p={p}
              r={r}
              busy={disabled}
            />
          ) : null}
        </div>
      )}
    </section>
  );
}

function PolicySummary({ s, r, p }: Data) {
  const { locale, count, eta } = desktopFormat(s.Language),
    l = policyLabels(s.Language);
  const fmt = (n: bigint | null) => formatXTZ(n, locale);
  const { max, used, free, over } = capacity(
    r.staked,
    p.External,
    Math.min(p.Limit, p.MaxLimit),
  );
  const now = Date.now();
  return (
    <>
      <div className="policySummary" role="group" aria-label={l("now")}>
        <Stat name={l("fee")} value={fieldText(p.Edge, 7, locale) + "%"} />
        <Stat name={l("factor")} value={"×" + fieldText(p.Limit, 6, locale)} />
        <Stat name={l("limit")} value={fmt(max)} />
        <Stat name={l("available")} value={fmt(free)} />
      </div>
      {p.Limit > p.MaxLimit && (
        <small>
          {l("max")} ×{fieldText(p.MaxLimit, 6, locale)}
        </small>
      )}
      {used !== null && (used > 0n || p.Limit > 0) && (
        <div className="policyMeter">
          <span>{l("used")}</span>
          <progress
            aria-label={l("used")}
            max={100}
            value={
              over
                ? 100
                : max && max > 0n
                  ? Number((used * 10000n) / max) / 100
                  : 0
            }
          />
          <b>{fmt(used)}</b>
        </div>
      )}
      {!p.Limit && <p>{l("privateInfo")}</p>}
      {over && (
        <p className="policyWarn">
          <TriangleAlert />
          {l("tooMuch")}
        </p>
      )}
      {p.Pending?.map((q) => {
        const seconds = policyETA(r, q.Cycle, now);
        return (
          <div className="policyPending" key={q.Cycle}>
            <Clock3 />
            <div>
              <b>
                {l("pending")} · {l("cycle")} {count(q.Cycle)}
              </b>
              <span>
                {l("fee")} {fieldText(q.Edge, 7, locale)}% · {l("factor")} ×
                {fieldText(q.Limit, 6, locale)}
              </span>
            </div>
            {seconds !== null && <strong>{eta(seconds)}</strong>}
          </div>
        );
      })}
    </>
  );
}

function PolicyEditor({ s, busy, send, p, r }: Data) {
  const { t, locale, count } = desktopFormat(s.Language),
    l = policyLabels(s.Language);
  const id = useId();
  const [editing, edit] = useState(false),
    [opened, mark] = useState(false);
  const [isPublic, choose] = useState(p.Limit > 0),
    [edge, setEdge] = useState(""),
    [limit, setLimit] = useState("");
  const network = s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet";
  const draft = target(limit, edge, isPublic, p);
  const preview = capacity(r.staked, p.External, draft.Limit);
  const edgeError = draft.Edge === null && !!edge,
    limitError = !draft.Limit && !!limit;
  const fee = draft.Edge;
  const cap = fieldText(p.MaxLimit, 6, locale);
  const begin = () => {
    choose(p.Limit > 0);
    setEdge(p.Limit ? fieldText(p.Edge, 7, locale) : "");
    setLimit(p.Limit ? fieldText(p.Limit, 6, locale) : "");
    edit(true);
    mark(false);
  };
  const review = async () => {
    if (!draft.valid || busy || !ready(s, Date.now())) return;
    const value = [
      "policy",
      s.NetworkName,
      s.Config.Address,
      p.Limit,
      p.Edge,
      p.MaxLimit,
      p.Delay,
      draft.Limit,
      draft.Edge,
    ].join(":");
    if (await send("openTemple", value)) {
      edit(false);
      mark(true);
    }
  };
  if (!editing)
    return (
      <div className="policyActions">
        <small role="status">
          {opened ? l("opened") : network + " · " + l("now")}
        </small>
        <button
          type="button"
          className="policyEdit"
          disabled={busy}
          onClick={begin}
        >
          <Pencil />
          {l("edit")}
        </button>
      </div>
    );
  return (
    <div className="policyDraft">
      <div role="group" aria-label={l("title")} className="policyModes">
        <button
          type="button"
          disabled={busy}
          className="policyPrivate"
          aria-pressed={!isPublic}
          onClick={() => choose(false)}
        >
          <LockKeyhole />
          {l("private")}
        </button>
        <button
          type="button"
          disabled={busy}
          className="policyPublic"
          aria-pressed={isPublic}
          onClick={() => choose(true)}
        >
          <Globe2 />
          {l("public")}
        </button>
      </div>
      <p>{l(isPublic ? "publicInfo" : p.Limit ? "closing" : "choosePublic")}</p>
      {isPublic && (
        <>
          <div className="policyFields">
            <label>
              <b>{l("fee")}</b>
              <span>
                <input
                  type="text"
                  inputMode="decimal"
                  autoComplete="off"
                  disabled={busy}
                  className="policyEdge"
                  value={edge}
                  aria-invalid={edgeError}
                  aria-describedby={id + "Fee"}
                  placeholder="0 – 100"
                  onChange={(e) => setEdge(e.target.value)}
                />
                <i>%</i>
              </span>
              <small id={id + "Fee"} className={edgeError ? "invalid" : ""}>
                {l("edgeError")}
              </small>
            </label>
            <label>
              <b>{l("factor")}</b>
              <span>
                <input
                  type="text"
                  inputMode="decimal"
                  autoComplete="off"
                  disabled={busy}
                  className="policyLimit"
                  value={limit}
                  aria-invalid={limitError}
                  aria-describedby={id + "Limit"}
                  placeholder={"≤ " + cap}
                  onChange={(e) => setLimit(e.target.value)}
                />
                <i>×</i>
              </span>
              <small id={id + "Limit"} className={limitError ? "invalid" : ""}>
                {l("limitError")} {cap}
              </small>
            </label>
          </div>
          {fee === maxEdge && (
            <p className="policyWarn">
              <TriangleAlert />
              {l("feeWarning")}
            </p>
          )}
          {fee !== null && (
            <div className="policyExample">
              <small>{l("example")}</small>
              <div>
                <span>
                  {l("baker")} <b>{fieldText(fee, 7, locale)} XTZ</b>
                </span>
                <span>
                  {l("stakers")}{" "}
                  <b>{fieldText(maxEdge - fee, 7, locale)} XTZ</b>
                </span>
              </div>
              <progress aria-label={l("fee")} max={maxEdge} value={fee} />
            </div>
          )}
          {draft.Limit !== null && draft.Limit > 0 && (
            <div className="policyProjection">
              <Stat name={l("limit")} value={formatXTZ(preview.max, locale)} />
              <Stat
                name={l("available")}
                value={formatXTZ(preview.free, locale)}
              />
            </div>
          )}
        </>
      )}
      {preview.over && (
        <p className="policyWarn">
          <TriangleAlert />
          {l("tooMuch")}
        </p>
      )}
      <div className="policyCheck">
        <ShieldCheck />
        <div>
          <b>
            {network} · {l("eta")} {count(r.cycle + p.Delay + 1)}
          </b>
          <p>{l("review")}</p>
        </div>
      </div>
      <div className="policyActions">
        <button
          type="button"
          className="policyCancel"
          disabled={busy}
          onClick={() => edit(false)}
        >
          {t("cancelLabel")}
        </button>
        <button
          type="button"
          className="primary policyReview"
          disabled={!draft.valid || busy}
          onClick={review}
        >
          {l("open")}
          <ArrowUpRight />
        </button>
      </div>
    </div>
  );
}
