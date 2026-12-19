import { useMemo, useState, type ReactNode } from "react";
import {
  ArrowDownRight,
  ArrowUpRight,
  BadgePercent,
  ChartNoAxesCombined,
  Check,
  CheckCheck,
  ChevronDown,
  ChevronRight,
  Coins,
  Download,
  History,
  Info,
  LoaderCircle,
  TimerOff,
  Wallet,
} from "lucide-react";
import { desktopFormat, type Language } from "./ru";
import type { State } from "./wire";
import { chartWords } from "./DashboardCharts";
import { rewardStep } from "./dashboardSeries";
import { earningsLabels } from "./earningsLocales";
import {
  earnings,
  participation,
  stakeReturn,
  xtzFormatter,
  type Period,
  type Reward,
  type Amounts,
} from "./earningsMath";
import "./earnings.css";

type Props = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
  go: (page: number) => void;
};

function formats(lang: Language) {
  const { locale } = desktopFormat(lang);
  const number = xtzFormatter(locale);
  const percent = new Intl.NumberFormat(locale, {
    style: "percent",
    maximumFractionDigits: 4,
  });
  const short = new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "short",
  });
  const full = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
  });
  return {
    l: earningsLabels(lang),
    number,
    amount: (n: number | null) => (n == null ? "—" : number(n) + " XTZ"),
    pct: (n: number | null) =>
      n == null
        ? "—"
        : n !== 0 && Math.abs(n) < 0.000001
          ? (n < 0 ? ">−" : "<") + percent.format(0.000001)
          : percent.format(n),
    date: (time: number) => short.format(time * 1000),
    stamp: (time: number) => full.format(time * 1000),
    count: (n: number) => n.toLocaleString(locale),
  };
}
type Formats = ReturnType<typeof formats>;
type Data = NonNullable<ReturnType<typeof earnings>>;

// Два способа разложить одну сумму. Цвета совпадают с порядком в легенде.
function Breakdown({
  f,
  data,
  shares,
}: {
  f: Formats;
  data: Amounts;
  shares: boolean;
}) {
  const { l, amount } = f;
  const items: [string, number][] = shares
    ? [
        [l("own"), data.Own],
        [l("edge"), data.Edge],
        [l("delegated"), data.Delegated],
      ]
    : [
        [l("blocks"), data.Blocks],
        [l("attestations"), data.Attestations],
        ["DAL", data.DAL],
        [l("randomness"), data.Revelations],
      ];
  return (
    <div className="earn-mix">
      <div className="earn-stack" aria-hidden="true">
        {items.map(([name, value]) => (
          <i
            key={name}
            style={{
              width: (data.Amount ? (value / data.Amount) * 100 : 0) + "%",
            }}
          />
        ))}
      </div>
      <dl>
        {items.map(([name, value]) => (
          <div key={name}>
            <dt>
              <i />
              {name}
            </dt>
            <dd>{amount(value)}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

function RewardBars({
  f,
  rows,
  open,
}: {
  f: Formats;
  rows: Reward[];
  open: (cycle: number) => void;
}) {
  const [selected, select] = useState<number | null>(null);
  const { l, date, stamp, amount, number } = f;
  const index = rows.findIndex((item) => item.Cycle === selected);
  const item = rows[index];
  const high = Math.max(...rows.map((r) => r.Amount));
  const step = Math.round(rewardStep(high / 1e6) * 1e6);
  const ticks = [
    ...new Set([0, Math.floor((rows.length - 1) / 2), rows.length - 1]),
  ];
  return (
    <div className="earn-plot">
      <div className="earn-axis" aria-hidden="true">
        {[4, 3, 2, 1, 0].map((t) => (
          <span key={t}>{number(t * step)}</span>
        ))}
      </div>
      <div className="earn-grid">
        <div className="earn-guides" aria-hidden="true">
          {[0, 1, 2, 3, 4].map((t) => (
            <i key={t} />
          ))}
        </div>
        <div
          className="earn-bars"
          data-testid="earnings-bars"
          role="group"
          aria-label={l("chart")}
          onMouseLeave={() => select(null)}
        >
          {rows.map((r, i) => (
            <button
              type="button"
              key={r.Cycle}
              aria-label={[
                l("cycle") + " " + r.Cycle,
                stamp(r.Time),
                amount(r.Amount),
                l("detail"),
              ].join(", ")}
              className={index === i ? "active" : ""}
              tabIndex={i === (index < 0 ? rows.length - 1 : index) ? 0 : -1}
              onMouseEnter={() => select(r.Cycle)}
              onFocus={() => select(r.Cycle)}
              onBlur={() => select(null)}
              onClick={() => open(r.Cycle)}
              onKeyDown={(e) => {
                if (e.key === "Escape") {
                  select(null);
                  return;
                }
                const next =
                  e.key === "Home"
                    ? 0
                    : e.key === "End"
                      ? rows.length - 1
                      : e.key === "ArrowLeft"
                        ? i - 1
                        : e.key === "ArrowRight"
                          ? i + 1
                          : null;
                if (next === null) return;
                e.preventDefault();
                const parent = e.currentTarget.parentElement;
                parent
                  ?.querySelectorAll("button")
                  [Math.min(rows.length - 1, Math.max(0, next))]?.focus();
              }}
            >
              <i
                style={{
                  height: (r.Amount / (step * 4)) * 100 + "%",
                  minHeight: r.Amount ? 2 : 0,
                }}
              />
            </button>
          ))}
        </div>
        {item && (
          <div
            className="earn-tip"
            aria-hidden="true"
            style={{
              left:
                "clamp(82px, " +
                ((index + 0.5) / rows.length) * 100 +
                "%, 100% - 82px)",
            }}
          >
            <span>
              {l("cycle")} {item.Cycle} · {date(item.Time)}
            </span>
            <strong>{amount(item.Amount)}</strong>
          </div>
        )}
        <div className="earn-dates" aria-hidden="true">
          {ticks.map((i) => (
            <span key={i}>{date(rows[i].Time)}</span>
          ))}
        </div>
      </div>
    </div>
  );
}

function Analytics({ data, f }: { data: Data; f: Formats }) {
  const [showAll, expand] = useState(false);
  const [selected, select] = useState<number | null>(null);
  const [shares, setShares] = useState(false);
  const { l, number, pct, amount, date, stamp, count } = f;
  const { rows, totals, change } = data;
  const desc = rows.slice().reverse();
  function open(cycle: number) {
    if (desc.findIndex((r) => r.Cycle === cycle) >= 8) expand(true);
    select(cycle);
    requestAnimationFrame(() => {
      const button = document.getElementById("earn-row-" + cycle);
      button?.focus({ preventScroll: true });
      button?.scrollIntoView({ block: "start" });
    });
  }
  function metric(
    icon: ReactNode,
    name: string,
    value: string,
    testID?: string,
  ) {
    return (
      <div>
        <span>
          {icon}
          {name}
        </span>
        <strong data-testid={testID}>{value}</strong>
      </div>
    );
  }
  const slots = (r: Reward) =>
    r.Attested == null || r.MissedAttestations == null
      ? "—"
      : count(r.Attested) + " / " + count(r.Attested + r.MissedAttestations);
  return (
    <>
      {data.gap && (
        <p className="earn-warning" role="status">
          {l("gap")}
        </p>
      )}
      <div className="earn-panels">
        <section className="earn-card earn-rewards">
          <div className="earn-heading">
            <h3>{l("gross")}</h3>
            <span>
              {l("cycles")} · {count(rows.length)}
            </span>
          </div>
          <div className="earn-value">
            <strong data-testid="earnings-total">
              {number(totals.Amount)} <small>XTZ</small>
            </strong>
            {change !== null && (
              <span
                role="img"
                className={"db-chart-trend" + (change < 0 ? " down" : "")}
                title={l("previous")}
                aria-label={pct(change) + " " + l("previous")}
              >
                {change > 0 ? (
                  <ArrowUpRight />
                ) : change < 0 ? (
                  <ArrowDownRight />
                ) : null}
                {pct(change)}
              </span>
            )}
          </div>
          <p>{l("before")}</p>
          <RewardBars f={f} rows={rows} open={open} />
        </section>
        <section className="earn-card earn-split">
          <div className="earn-heading">
            <h3>{l(shares ? "byShare" : "bySource")}</h3>
          </div>
          <Breakdown f={f} data={totals} shares={shares} />
          <button
            type="button"
            className="db-link"
            data-testid="earnings-split"
            onClick={() => setShares(!shares)}
          >
            {l(shares ? "bySource" : "byShare")}
            <ChevronRight />
          </button>
        </section>
      </div>
      <section className="earn-card earn-kpis">
        {metric(<Coins />, l("average"), amount(data.average))}
        {metric(
          <BadgePercent />,
          l("yield"),
          pct(data.ownReturn),
          "earnings-yield",
        )}
        {metric(
          <CheckCheck />,
          l("participation"),
          pct(data.rate),
          "earnings-rate",
        )}
        {metric(<TimerOff />, l("missed"), amount(totals.Missed))}
      </section>
      <section className="earn-card earn-history">
        <div className="earn-heading">
          <h3>{l("history")}</h3>
          <span>
            {date(rows[0].Time)} – {date(desc[0].Time)}
          </span>
        </div>
        <div className="earn-columns" aria-hidden="true">
          <span>{l("cycle")}</span>
          <span>{l("closed")}</span>
          <span>{l("gross")}</span>
          <span>{l("yield")}</span>
          <span>{l("participation")}</span>
        </div>
        {(showAll ? desc : desc.slice(0, 8)).map((r) => {
          const active = selected === r.Cycle;
          return (
            <div key={r.Cycle} className="earn-entry">
              <button
                id={"earn-row-" + r.Cycle}
                type="button"
                className="earn-columns"
                data-testid="earnings-row"
                aria-expanded={active}
                onClick={() => select(active ? null : r.Cycle)}
              >
                <span>
                  <span className="earn-sr">{l("cycle")} </span>#{r.Cycle}
                </span>
                <time
                  dateTime={new Date(r.Time * 1000).toISOString()}
                  title={stamp(r.Time)}
                >
                  {date(r.Time)}
                </time>
                <strong>
                  <span className="earn-sr">{l("gross")} </span>
                  {amount(r.Amount)}
                </strong>
                <span>
                  <span className="earn-sr">{l("yield")} </span>
                  {pct(stakeReturn(r))}
                </span>
                <span>
                  <span className="earn-sr">{l("participation")} </span>
                  {pct(participation(r))}
                </span>
                <ChevronDown aria-hidden="true" />
              </button>
              {active && (
                <div className="earn-detail" data-testid="earnings-detail">
                  <section>
                    <h4>{l("bySource")}</h4>
                    <Breakdown f={f} data={r} shares={false} />
                  </section>
                  <section>
                    <h4>{l("byShare")}</h4>
                    <Breakdown f={f} data={r} shares />
                  </section>
                  <dl>
                    <div className="earn-compact">
                      <dt>{l("yield")}</dt>
                      <dd>{pct(stakeReturn(r))}</dd>
                    </div>
                    <div className="earn-compact">
                      <dt>{l("participation")}</dt>
                      <dd>{pct(participation(r))}</dd>
                    </div>
                    <div>
                      <dt>{l("closed")}</dt>
                      <dd>{stamp(r.Time)}</dd>
                    </div>
                    <div>
                      <dt>{l("stake")}</dt>
                      <dd>{amount(r.OwnStake)}</dd>
                    </div>
                    <div>
                      <dt>{l("slots")}</dt>
                      <dd>{slots(r)}</dd>
                    </div>
                    <div>
                      <dt>{l("missed")}</dt>
                      <dd>{amount(r.Missed)}</dd>
                    </div>
                  </dl>
                </div>
              )}
            </div>
          );
        })}
        {rows.length > 8 && (
          <button
            className="earn-more db-link"
            aria-expanded={showAll}
            onClick={() => {
              expand(!showAll);
              select(null);
            }}
          >
            {showAll
              ? l("fewer")
              : l("more") + " (" + count(rows.length - 8) + ")"}{" "}
            <ChevronDown />
          </button>
        )}
      </section>
    </>
  );
}

export function Earnings({ s, busy, send, go }: Props) {
  const [days, period] = useState<Period>(30);
  const [saved, setSaved] = useState("");
  const { RewardStatus: status, Rewards, RewardTime: end } = s.Dashboard;
  const f = useMemo(() => formats(s.Language), [s.Language]);
  const { l, stamp } = f;
  const { t } = desktopFormat(s.Language);
  const w = chartWords[s.Language];
  const address = s.Config.Address;
  const data =
    status === "ready" && address ? earnings(Rewards, end, days) : null;
  const enabled = status !== "off";
  const request = [s.NetworkName, address, end, days].join(":");
  const unavailable =
    status === "off" ? w.consent : status === "ready" ? w.error : w[status];
  return (
    <div className="earnings">
      <div className="earn-tools">
        <div className="earn-account">
          <Wallet />
          <div>
            <b title={address}>
              {address
                ? address.slice(0, 9) + "…" + address.slice(-7)
                : t("addAnAddress")}
            </b>
            <small>TzKT{data && " · " + l("updated") + " " + stamp(end)}</small>
          </div>
        </div>
        {data && (
          <div className="earn-actions">
            <div
              className="db-chart-period"
              role="group"
              aria-label={l("period")}
            >
              {([7, 30, 60] as const).map((n) => (
                <button
                  key={n}
                  data-testid={"period-" + n}
                  aria-pressed={n === days}
                  onClick={() => {
                    period(n);
                    setSaved("");
                  }}
                >
                  {l(n === 7 ? "days7" : n === 30 ? "days30" : "days60")}
                </button>
              ))}
            </div>
            {!!data.rows.length && (
              <button
                data-testid="earnings-export"
                disabled={busy}
                onClick={async () => {
                  setSaved("");
                  if (await send("rewardsCSV", request)) setSaved(request);
                }}
              >
                {saved === request ? (
                  <>
                    <Check />
                    {l("saved")}
                  </>
                ) : (
                  <>
                    <Download />
                    {l("csv")}
                  </>
                )}
              </button>
            )}
          </div>
        )}
      </div>
      {!data ? (
        <section className="earn-card earn-empty" role="status">
          {status === "loading" ? (
            <LoaderCircle className="spin" />
          ) : (
            <ChartNoAxesCombined />
          )}
          <h2>{l("history")}</h2>
          <p>{address ? unavailable : t("addAnAddress")}</p>
          {!address ? (
            <button className="primary" onClick={() => go(2)}>
              {t("baker")}
              <ChevronRight />
            </button>
          ) : (
            !enabled && (
              <button
                className="primary"
                data-testid="earnings-enable"
                disabled={busy}
                onClick={() =>
                  send("rewards", "on:" + s.NetworkName + ":" + address)
                }
              >
                {w.on}
              </button>
            )
          )}
        </section>
      ) : !data.rows.length ? (
        <section
          className="earn-card earn-empty"
          data-testid="earnings-empty"
          role="status"
        >
          <History />
          <p>{l("empty")}</p>
        </section>
      ) : (
        <Analytics key={days} data={data} f={f} />
      )}
      <div className="earn-footer">
        <details>
          <summary>
            <Info />
            {l("info")}
          </summary>
          <p>{l("explanation")}</p>
          <p>{l("formula")}</p>
          <p>{l("missedNote")}</p>
        </details>
        {enabled && (
          <button
            className="db-link"
            data-testid="earnings-disable"
            disabled={busy}
            onClick={() => {
              setSaved("");
              void send("rewards", "off");
            }}
          >
            {w.off}
          </button>
        )}
      </div>
    </div>
  );
}
