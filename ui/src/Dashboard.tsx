import { CalendarPreview } from "./EventCenter";
import { useEffect, useState, type ReactNode } from "react";
import {
  Activity,
  Blocks,
  ChevronRight,
  Check,
  CheckCheck,
  Clock3,
  Coins,
  KeyRound,
  Layers3,
  Plug,
  RefreshCw,
  Server,
  ShieldCheck,
  Square,
  Timer,
  TriangleAlert,
  Vote,
  Wallet,
} from "lucide-react";
import { PolicyOverview } from "./BakerFees";
import { Layers } from "./Layers";
import { syncedNetwork } from "./QuickLaunch";
import { fresh } from "./wizardFlow";
import { ledgerProblem } from "./Ledger";
import { desktopFormat } from "./ru";
import type { State } from "./wire";
import { labels } from "./dashboardLocales";
import { ResourceChart, RewardChart } from "./DashboardCharts";
import { rewardSeries } from "./dashboardSeries";
import "./dashboard.css";

type Common = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
};
type Props = Common & {
  go: (page: number) => void;
  stop: () => void;
  nodePanel: () => void;
};
export function DashboardMode({ s, busy, send }: Common) {
  const l = labels(s.Language);
  return (
    <div className="db-mode" role="group" aria-label={l("view")}>
      {(["simple", "advanced"] as const).map((mode) => (
        <button
          key={mode}
          disabled={busy}
          aria-pressed={!!s.Config.Advanced === (mode === "advanced")}
          onClick={() => send("dashboardMode", mode)}
        >
          {l(mode)}
        </button>
      ))}
    </div>
  );
}
export function RewardSetting({ s, busy, send }: Common) {
  const l = labels(s.Language),
    enabled = s.Dashboard.RewardStatus !== "off";
  return (
    <section className="panel">
      <div className="line">
        <h3>{l("rewards")} · TzKT</h3>
        <button
          onClick={() =>
            send(
              "rewards",
              enabled ? "off" : "on:" + s.NetworkName + ":" + s.Config.Address,
            )
          }
          disabled={busy || (!enabled && !s.Config.Address)}
        >
          {l(enabled ? "turnOff" : "turnOn")}
        </button>
      </div>
      <p>{l("privacy")}</p>
      {!s.Config.Address && (
        <small>{desktopFormat(s.Language).t("addAnAddress")}</small>
      )}
    </section>
  );
}
function link(text: string, click: () => void, disabled = false) {
  return (
    <button className="db-link" onClick={click} disabled={disabled}>
      {text}
      <ChevronRight />
    </button>
  );
}
function line(name: ReactNode, value: ReactNode, icon?: ReactNode) {
  return (
    <div className="db-row">
      {icon}
      <span>{name}</span>
      <b>{value}</b>
    </div>
  );
}
export function Dashboard({ s, busy, send, go, stop, nodePanel }: Props) {
  const { t, count, service, locale, coin, phases } = desktopFormat(
    s.Language,
    s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet",
  );
  const l = labels(s.Language);
  const { Dashboard: d, Config: c, Node: n } = s;
  const advanced = c.Advanced,
    running = s.Baker === "running";
  const [tick, setTick] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setTick(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const now = Math.floor(tick / 1000);
  const synced = syncedNetwork(s) && fresh(n.HeadTime, tick);
  const r =
    synced &&
    c.Address &&
    c.Address === s.Report?.address &&
    fresh(s.Report.headTime, tick)
      ? s.Report
      : null;
  const a = r && d.Totals?.cycle === r.cycle ? d.Totals : null;
  const ratio = (part: number, total: number) =>
    total > 0 && part >= 0 && part <= total ? part / total : null;
  const score = a ? ratio(a.successful, a.assigned) : null;
  const dal = r ? ratio(r.dalAttested, r.dalAttestable) : null;
  const pct = (factor: number | null) =>
    factor === null
      ? "—"
      : (factor * 100).toLocaleString(locale, { maximumFractionDigits: 1 }) +
        "%";
  const of = (num: number, total: number) =>
    count(num) + " " + l("from") + " " + count(total);
  const missing = d.Counting ? l("computing") : t("unavailable");
  const att = a
    ? a.assigned
      ? of(a.successful, a.assigned)
      : l("empty")
    : missing;
  const slots =
    dal !== null && r
      ? of(r.dalAttested, r.dalAttestable)
      : r?.dalAttestable === 0
        ? l("empty")
        : t("unavailable");
  const missed = a?.missed ?? r?.missed ?? -1;
  const time = (seconds: number, small = false) => {
    if (seconds < 0) return "—";
    const values = [
      [86400, t("days")],
      [3600, t("hours")],
      [60, t("minutes")],
      [1, t("seconds")],
    ] as const;
    const pieces: string[] = [];
    for (const [unit, name] of values) {
      const value = Math.floor(seconds / unit);
      if (value > 0 || (!pieces.length && unit === 1))
        pieces.push(value + name);
      seconds %= unit;
      if (
        pieces.length === (small ? 2 : 3) ||
        (!small && unit === 60 && pieces.length)
      )
        break;
    }
    return pieces.join(" ");
  };
  const last =
    r && r.evidenceLevel > 0 && r.evidenceLevel <= n.Level
      ? r.evidenceLevel
      : 0;
  const block = (num: number) => l("block") + " " + count(num);
  const hasDuty =
    r && r.nextLevel > n.Level && r.nextKind && r.nextKind !== "none";
  const duty = hasDuty
    ? r.nextKind === "attestation"
      ? l("nextAtt")
      : r.nextKind === "reserve"
        ? l("fallback") + " " + r.nextRound
        : l("nextBlock")
    : t("nextDuty");
  const dutyTime =
    hasDuty && r.nextTime > now ? "≈ " + time(r.nextTime - now, true) : "";
  const upcoming = hasDuty
    ? block(r.nextLevel)
    : r?.nextKind === "none"
      ? l("none")
      : r?.nextLevel && r.nextLevel <= n.Level
        ? l("computing")
        : t("unavailable");
  const ledger = s.Ledger?.Selected;
  const deviceProblem = ledger && ledgerProblem(s.Ledger);
  const signReady =
    !!r &&
    r.ready &&
    s.Signer === "ready" &&
    (!ledger || (!deviceProblem && s.ManagedSigner === "ready"));
  const dalReady = s.DAL === "ready" && s.DALPeers > 0;
  const services = [
    {
      name: t("tezosNode"),
      icon: <Server />,
      ok: synced,
      status: synced
        ? t("synced")
        : s.Phase === "ready"
          ? t("checkingConnection")
          : phases[s.Phase]?.[0],
      sub: t("connections") + " · " + (n.ChainID ? count(n.Peers) : "—"),
    },
    {
      name: t("dalNode"),
      icon: <Layers3 />,
      ok: dalReady,
      status: dalReady
        ? t("connected")
        : s.DAL === "ready"
          ? t("findingPeers")
          : service[s.DAL],
      sub:
        t("connections") + " · " + (s.DAL === "off" ? "—" : count(s.DALPeers)),
    },
    {
      name: ledger ? "Ledger" : t("signer"),
      icon: <KeyRound />,
      ok: signReady,
      status: deviceProblem
        ? t("unavailable")
        : signReady
          ? t("ready")
          : s.Signer === "ready"
            ? t("notChecked")
            : service[s.Signer],
      sub: ledger
        ? s.Ledger?.Model || t("ledgerHardware")
        : s.ManagedSigner === "ready"
          ? l("key")
          : signReady
            ? l("remote")
            : "—",
    },
    {
      name: t("baker"),
      icon: <ShieldCheck />,
      ok: running,
      status: service[s.Baker],
      sub: s.Version ? "Octez " + s.Version : "—",
    },
  ];
  const issues =
    (deviceProblem && t(deviceProblem)) ||
    s.ServiceError ||
    s.Problem ||
    s.DALFailure ||
    (s.Protection === "failed" ? s.ProtectionInfo : "") ||
    s.AccountError;
  const healthy = running && !issues && services.every((item) => item.ok);
  const name = c.WatchOnly
    ? l("observe")
    : running
      ? l("working")
      : s.Baker === "starting"
        ? t("bakerStarting")
        : t("bakerStopped");
  const notice =
    issues ||
    (running && !healthy
      ? l("check")
      : last && (!running || last > s.BakerStartLevel)
        ? l("last") + " · " + block(last)
        : running
          ? l("wait")
          : c.Address
            ? t("accordingToTheLocalNode")
            : t("addAnAddress"));
  const statusTitle = (
    <h2>
      <i className={"db-mark" + (healthy ? " good" : running ? " alert" : "")}>
        {healthy ? <Check /> : running ? <TriangleAlert /> : <Activity />}
      </i>
      {name}
    </h2>
  );
  const address = (
    <div className="db-address">
      <button onClick={() => go(2)} title={c.Address}>
        <Wallet />
        {c.Address
          ? c.Address.slice(0, 6) + "…" + c.Address.slice(-5)
          : t("addAnAddress")}
        <ChevronRight />
      </button>
      {running && d.Started > 0 && (
        <span title={l("uptime")}>
          <Clock3 />
          {time(Math.max(0, now - d.Started))}
        </span>
      )}
    </div>
  );
  const action = running ? (
    <button className="db-stop" onClick={stop} disabled={busy}>
      <Square fill="currentColor" />
      {t("stopBaker")}
    </button>
  ) : (
    <button className="db-stop" onClick={nodePanel}>
      {t("nodeDetails")}
      <ChevronRight />
    </button>
  );
  const servicePanel = (
    <section className="db-panel db-services">
      <div className="line">
        <h3>{l("status")}</h3>
        {advanced
          ? link(l("diagnostics"), nodePanel)
          : link(t("details"), () => send("dashboardMode", "advanced"), busy)}
      </div>
      <div className="db-service-list">
        {services.map((item) => (
          <div key={item.name} className="db-service">
            <div className="rowIcon">{item.icon}</div>
            <div>
              <b>{item.name}</b>
              {advanced && <small>{item.sub}</small>}
            </div>
            <span className={item.ok ? "ok" : ""}>{item.status || "—"}</span>
          </div>
        ))}
      </div>
    </section>
  );
  const week =
    d.RewardStatus === "ready" ? rewardSeries(d.Rewards, d.RewardTime) : null;
  const vote =
    d.Vote === "on"
      ? t("for")
      : d.Vote === "off"
        ? t("against")
        : d.Vote === "pass"
          ? t("abstain")
          : "—";
  const lag =
    s.Metrics.NetworkLevel > 0 && s.Metrics.Remaining >= 0
      ? t("behindBy") + " · " + count(s.Metrics.Remaining) + t("blocksSuffix")
      : t("networkHeight") + " · —";
  const protection =
    s.Protection === "active"
      ? t("enabledLabel")
      : s.Protection === "waiting"
        ? t("waiting")
        : s.Protection === "off"
          ? t("disabled")
          : t("error");
  const kpi = (
    icon: ReactNode,
    label: ReactNode,
    value: ReactNode,
    caption: ReactNode,
  ) => (
    <section className="db-panel db-kpi">
      <div>
        {icon}
        {label}
      </div>
      <strong>{value}</strong>
      <small>{caption}</small>
    </section>
  );
  return (
    <div className={advanced ? "db-advanced" : "db-simple"}>
      {advanced ? (
        <>
          <div className="db-bar">
            <div>
              {statusTitle}
              {address}
            </div>
            <div>
              <span>
                <ShieldCheck />
                {l("last")}
              </span>
              <b>{last ? block(last) : t("waiting")}</b>
            </div>
            <div>
              <span>
                <Timer />
                {duty}
              </span>
              <b title={r?.next || upcoming}>{dutyTime || upcoming}</b>
            </div>
            {action}
          </div>
          {(issues || (running && !healthy)) && (
            <div className="db-notice" role="status">
              {notice} {link(t("openLog"), () => go(3))}
            </div>
          )}
          <div className="db-kpis">
            {kpi(
              <Blocks />,
              t("localBlock"),
              n.ChainID === s.NetworkID ? count(n.Level) : "—",
              lag,
            )}
            {kpi(
              <CheckCheck />,
              l("att"),
              a ? (
                <>
                  {count(a.successful)}
                  <em> / {count(a.assigned)}</em>
                </>
              ) : (
                "—"
              ),
              a ? (
                <span title={block(a.level)}>
                  {score === null
                    ? l("empty")
                    : pct(score) + " · " + l("cycle")}
                </span>
              ) : (
                missing
              ),
            )}
            {kpi(<Layers3 />, t("dalParticipation"), pct(dal), slots)}
            {kpi(
              <Coins />,
              link(l("week"), () => go(9)),
              week ? (
                <>
                  {week.total.toLocaleString(locale, {
                    maximumFractionDigits: 6,
                  })}{" "}
                  <em>XTZ</em>
                </>
              ) : (
                "—"
              ),
              week ? (
                week.change !== null ? (
                  <>
                    <span className={week.change >= 0 ? "db-ok" : "db-warn"}>
                      {week.change > 0 ? "+" : ""}
                      {week.change.toLocaleString(locale)}%
                    </span>{" "}
                    {l("compare")}
                  </>
                ) : (
                  "TzKT"
                )
              ) : (
                link(
                  d.RewardStatus === "off"
                    ? l("turnOn") + " · TzKT"
                    : l("rewards"),
                  () => go(9),
                  busy,
                )
              ),
            )}
          </div>
          {s.Center?.Scope && (
            <CalendarPreview
              s={s}
              busy={busy}
              send={send}
              go={go}
              advanced={true}
            />
          )}
          <div className="db-pair">
            <ResourceChart s={s} />
            {servicePanel}
          </div>
          <div className="db-pair">
            <section className="db-panel db-list">
              <div className="line">
                <h3>{l("events")}</h3>
                {link(t("log"), () => go(3))}
              </div>
              {s.Events.slice(-3)
                .reverse()
                .map(({ Message, Time }, i) => (
                  <div className="db-event" key={i}>
                    <time>{Time}</time>
                    <Activity />
                    <span title={Message}>{Message}</span>
                  </div>
                ))}
              {!s.Events.length && <p>{t("emptyLogHint")}</p>}
            </section>
            <section className="db-panel db-list">
              <div className="line">
                <h3>{l("config")}</h3>
                {link(l("all"), () => go(2))}
              </div>
              {line(
                t("ownStake"),
                r?.staked ? coin(r.staked) + " XTZ" : "—",
                <Wallet />,
              )}
              {line("Liquidity Baking", vote, <Vote />)}
              {line(
                t("sleepProtection"),
                <button
                  onClick={() => go(4)}
                  className={s.Protection === "active" ? "db-ok" : ""}
                >
                  {protection}
                </button>,
                <Plug />,
              )}
            </section>
          </div>
          <PolicyOverview s={s} go={go} week={week?.total ?? null} />
        </>
      ) : (
        <>
          <section className="hero db-hero">
            <Layers active={healthy} />
            <div>
              {address}
              {statusTitle}
              <p>{notice}</p>
              {action}
            </div>
          </section>
          {s.Center?.Scope && (
            <CalendarPreview
              s={s}
              busy={busy}
              send={send}
              go={go}
              advanced={false}
            />
          )}
          <div className="db-pair">
            <RewardChart
              onDetails={() => go(9)}
              s={s}
              busy={busy || !c.Address}
              send={send}
            />
            <section className="db-panel db-participation">
              <div className="line">
                <h3>{l("activity")}</h3>
                <small>
                  {l("cycle")} {r ? count(r.cycle) : ""}
                </small>
              </div>
              <div className="db-ratio">
                <div
                  className="db-ring"
                  style={{
                    background:
                      score === null
                        ? "var(--line)"
                        : "conic-gradient(var(--db-teal) " +
                          100 * score +
                          "%, #edae51 0)",
                  }}
                >
                  <div>
                    <strong>{pct(score)}</strong>
                    <small>{l("success")}</small>
                  </div>
                </div>
                <div title={a ? block(a.level) : undefined}>
                  {line(l("att"), att)}
                  {line(
                    l("missed"),
                    <span className={missed > 0 ? "db-warn" : ""}>
                      {missed >= 0 ? count(missed) : "—"}
                    </span>,
                  )}
                  {line(l("slots"), slots)}
                </div>
              </div>
              <div className="db-duty">
                <span className="rowIcon">
                  <Timer />
                </span>
                <div>
                  <b>{duty}</b>
                  <small title={r?.next}>{upcoming}</small>
                </div>
                <b>{dutyTime}</b>
              </div>
            </section>
          </div>
          {servicePanel}
        </>
      )}
      <div className="db-updated">
        <span>
          <RefreshCw />
          {l("updated")} {new Date(d.Updated * 1000).toLocaleTimeString(locale)}
        </span>
        {link(t("nodeDetails"), nodePanel)}
      </div>
    </div>
  );
}
