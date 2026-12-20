import { useId, useState } from "react";
import {
  Users,
  Coins,
  Layers as Stack,
  HandCoins,
  ArrowRight,
  ChevronDown,
  Settings2,
  TrendingUp,
  TrendingDown,
  ChartNoAxesCombined,
} from "lucide-react";
import { Layers } from "./Layers";
import type { Language } from "./ru";
import type { Report } from "./wire";
import { delegatorLabels } from "./delegatorLocales";
import type { Point, Period, Summary } from "./delegatorTypes";
import { policyLabels } from "./policyLocales";
import { capacity, formatXTZ } from "./policyMath";
import { xtzFormatter } from "./earningsMath";
import { segments } from "./dashboardSeries";
import "./delegators.css";

type Props = {
  lang: Language;
  data: readonly Summary[];
  days: Period;
  setDays: (value: Period) => void;
  report: Report | null;
  due: number | null;
  openPayout: () => void;
  edit: () => void;
  showTable: () => void;
};
type ChartKey = "total" | "delegated" | "staked";
type Series = { series: readonly Point[]; days: Period };
const utcDay = (time: number) => Math.floor(time / 86400);

export function Trend({
  series,
  days,
  lang,
  count = false,
}: Series & { lang: Language; count?: boolean }) {
  const last = series[series.length - 1];
  if (!last) return null;
  const first = series.find((p) => utcDay(p.time) === utcDay(last.time) - days);
  if (!first || (!count && !first.value)) return null;
  const delta = last.value - first.value;
  const n = count ? delta : delta / first.value;
  const value = n.toLocaleString(lang, {
    style: count ? "decimal" : "percent",
    ...(!count && n && Math.abs(n) < 0.001
      ? { maximumSignificantDigits: 2 }
      : { maximumFractionDigits: count ? 0 : 1 }),
    signDisplay: "exceptZero",
  });
  return (
    <span className={"trend " + (n > 0 ? "pos" : n < 0 ? "neg" : "equal")}>
      {n > 0 ? (
        <TrendingUp aria-hidden />
      ) : n < 0 ? (
        <TrendingDown aria-hidden />
      ) : null}
      {value}
    </span>
  );
}

export function Amount({
  value,
  lang,
  count = false,
}: {
  value: number | null;
  lang: Language;
  count?: boolean;
}) {
  if (value === null) return <>—</>;
  const amount = count ? value.toLocaleString(lang) : xtzFormatter(lang)(value);
  return (
    <>
      <span className={amount.length > 11 ? "long" : ""}>{amount}</span>
      {!count && <small>XTZ</small>}
    </>
  );
}

// Шкала хранит целые мьютезы. Округление применяем только к подписям оси.
function scale(series: readonly Point[]) {
  const values = series.map((p) => p.value);
  const high = Math.max(...values),
    low = Math.min(...values);
  const raw = Math.max((high - low) / 4, high * 0.008, 1);
  const unit = 10 ** Math.floor(Math.log10(raw));
  for (const factor of [
    1, 1.25, 1.5, 2, 2.5, 3, 4, 5, 6, 7.5, 8, 10, 12.5, 15, 20,
  ]) {
    const step = Math.ceil(factor * unit);
    if (step < raw) continue;
    const bottom = Math.floor(low / step) * step;
    if (bottom + 4 * step >= high) return { bottom, step };
  }
  return { bottom: 0, step: Math.ceil(high / 4) || 1 };
}
const X = 600,
  Y = 160;
function Coordinates({
  series,
  days,
  spark = false,
}: Series & { spark?: boolean }) {
  const gradient = useId();
  const end = utcDay(series[series.length - 1].time);
  const { bottom, step } = scale(series);
  const x = (i: number) => ((utcDay(series[i].time) - end + days) * X) / days;
  const y = (amount: number) => (1 - (amount - bottom) / (4 * step)) * Y;
  // Отсутствие снимка не означает нулевой баланс. Разрываем график на пропущенных днях.
  const parts = segments(
    series.map((p, i) => ({
      ...p,
      gap: i > 0 && utcDay(p.time) - utcDay(series[i - 1].time) > 1,
    })),
    "value",
  );
  return (
    <>
      <svg
        className={spark ? "spark" : "chartline"}
        viewBox={"0 0 " + X + " " + Y}
        preserveAspectRatio="none"
        aria-hidden
      >
        <defs>
          <linearGradient id={gradient} x2="0" y2="1">
            <stop stopColor="var(--plot)" stopOpacity=".4" />
            <stop offset="1" stopColor="var(--plot)" stopOpacity=".02" />
          </linearGradient>
        </defs>
        {parts.map((run) => {
          if (run.length === 1) return null;
          const start = x(run[0].index),
            finish = x(run[run.length - 1].index);
          const path = run
            .map(({ value, index }, i) => {
              if (!i) return "M" + start + " " + y(value);
              const from = x(run[i - 1].index),
                to = x(index),
                dx = (to - from) * 0.36;
              return (
                "C" +
                (from + dx) +
                " " +
                y(run[i - 1].value) +
                " " +
                (to - dx) +
                " " +
                y(value) +
                " " +
                to +
                " " +
                y(value)
              );
            })
            .join(" ");
          return (
            <g key={start}>
              <path
                fill={"url(#" + gradient + ")"}
                d={path + "L" + finish + " " + Y + "H" + start + "Z"}
              />
              <path
                fill="none"
                stroke="var(--plot)"
                vectorEffect="non-scaling-stroke"
                strokeWidth={spark ? 1.8 : 2.6}
                strokeLinecap="round"
                d={path}
              />
            </g>
          );
        })}
      </svg>
      {parts.map((run) =>
        run.length === 1 ? (
          <i
            key={run[0].index}
            className="isolated"
            style={{
              left: (x(run[0].index) / X) * 100 + "%",
              top: (y(run[0].value) / Y) * 100 + "%",
            }}
          />
        ) : null,
      )}
    </>
  );
}

export function Plot({
  series,
  days,
  lang,
  mini = false,
}: Series & { lang: Language; mini?: boolean }) {
  const [hover, select] = useState<number | null>(null);
  const t = delegatorLabels(lang);
  if (series.length < 2)
    return (
      <div className="collecting">
        <ChartNoAxesCombined aria-hidden />
        {series.length ? t.collecting : t.noHistory}
      </div>
    );
  const last = series.length - 1,
    index = hover === null ? last : Math.max(0, Math.min(last, hover));
  const end = utcDay(series[last].time),
    start = end - days;
  const { bottom, step } = scale(series);
  const { time, value } = series[index];
  const left = ((utcDay(time) - start) / days) * 100,
    top = (1 - (value - bottom) / (4 * step)) * 100;
  const xticks =
    days === 7
      ? [0, 1, 2, 3, 4, 5, 6, 7]
      : [0, 1, 2, 3, 4, 5, 6].map((i) => (i * days) / 6);
  const label = (day: number, full = false) =>
    new Date(day * 86400000)
      .toLocaleDateString(lang, {
        timeZone: "UTC",
        day: "numeric",
        month: "short",
        ...(full ? { year: "numeric" } : {}),
      })
      .replace(/\.$/, "");
  const format = xtzFormatter(lang);
  const amount = format(value) + " XTZ";
  const move = (e: React.PointerEvent<HTMLDivElement>) => {
    const box = e.currentTarget.getBoundingClientRect();
    const day = start + Math.round((days * (e.clientX - box.left)) / box.width);
    const i = series.findIndex((p) => utcDay(p.time) === day);
    select(i < 0 ? null : i);
  };
  const ticks = [4, 3, 2, 1, 0].map((i) => bottom + i * step);
  return (
    <div className={"plot " + (mini ? "smallplot" : "")}>
      <div className="axis" aria-hidden>
        {ticks.map((n) => (
          <span key={n}>{format(n)}</span>
        ))}
      </div>
      <div
        className="field"
        role="slider"
        aria-label={t.dynamics}
        aria-valuemin={0}
        aria-valuemax={last}
        aria-valuenow={index}
        aria-valuetext={label(utcDay(time), true) + " " + amount}
        tabIndex={0}
        onPointerMove={move}
        onPointerDown={move}
        onPointerLeave={() => select(null)}
        onBlur={() => select(null)}
        onFocus={() => select(last)}
        onKeyDown={(e) => {
          if (
            [
              "ArrowLeft",
              "ArrowRight",
              "Escape",
              "Home",
              "End",
              "ArrowUp",
              "ArrowDown",
            ].includes(e.key)
          ) {
            e.preventDefault();
            select(
              e.key === "Escape"
                ? null
                : e.key === "Home"
                  ? 0
                  : e.key === "End"
                    ? last
                    : Math.min(
                        last,
                        Math.max(
                          0,
                          index +
                            (["ArrowRight", "ArrowUp"].includes(e.key)
                              ? 1
                              : -1),
                        ),
                      ),
            );
          }
        }}
      >
        <div className="gridlines" aria-hidden>
          {ticks.map((n) => (
            <i key={n} />
          ))}
        </div>
        <Coordinates series={series} days={days} />
        <div className="xticks" aria-hidden>
          {xticks.map((d, i) => (
            <span
              key={d}
              className={
                (days === 7 ? ![0, 2, 5, 7].includes(i) : i % 2 !== 0)
                  ? "sparse"
                  : ""
              }
              style={{ left: (d / days) * 100 + "%" }}
            >
              {label(start + d)}
            </span>
          ))}
        </div>
        {hover !== null && (
          <>
            <b className="crosshair" style={{ left: left + "%" }} />
            <div
              className="tip"
              style={{
                left: "clamp(84px," + left + "%,100% - 84px)",
                top: top > 56 ? "2%" : "50%",
              }}
            >
              <span>{label(utcDay(time), true)}</span>
              <strong>{amount}</strong>
            </div>
          </>
        )}
        <b className="enddot" style={{ left: left + "%", top: top + "%" }} />
      </div>
    </div>
  );
}

export function Time({
  value,
  set,
  lang,
}: {
  value: Period;
  set: (d: Period) => void;
  lang: Language;
}) {
  const t = delegatorLabels(lang);
  return (
    <div className="time">
      {([7, 30, 60] as const).map((days) => (
        <button
          type="button"
          key={days}
          aria-pressed={value === days}
          onClick={() => set(days)}
        >
          {days} {t.day}
        </button>
      ))}
    </div>
  );
}

function Capacity({
  report,
  edit,
  lang,
}: Pick<Props, "report" | "edit" | "lang">) {
  const id = useId(),
    t = delegatorLabels(lang),
    policy = policyLabels(lang);
  const p = report?.policy;
  const { max, used, free, over } = capacity(
    report?.staked ?? "",
    p?.External ?? "",
    p?.Limit ?? null,
  );
  const ratio = max && used !== null ? Number(used) / Number(max) : null;
  const label =
    ratio !== null
      ? (ratio > 0 && ratio < 0.001 ? "<" : "") +
        (ratio > 0 ? Math.max(ratio, 0.001) : 0).toLocaleString(lang, {
          style: "percent",
          maximumFractionDigits: 1,
        })
      : p?.Limit === 0
        ? t.privateStake
        : "—";
  const limits = (
    [
      ["free", free],
      ["limit", max],
    ] as const
  ).map(([k, v]) => ({
    key: k,
    value: v === null ? null : formatXTZ(v, lang).replace(/ XTZ$/, ""),
  }));
  const stacked = limits.some(({ value }) => value && value.length > 8);
  return (
    <section className="panel capacity">
      <div className="spread">
        <h2>{t.capacity}</h2>
        <button
          className="plain gear"
          aria-label={t.policy}
          title={t.policy}
          onClick={edit}
        >
          <Settings2 />
        </button>
      </div>
      <div
        className="gauge"
        title={
          over
            ? policy("tooMuch")
            : ratio === null
              ? p?.Limit === 0
                ? policy("privateInfo")
                : policy("stale")
              : undefined
        }
      >
        <svg viewBox="0 0 240 130" aria-hidden>
          <defs>
            <linearGradient id={id}>
              <stop stopColor="#376cff" />
              <stop offset=".52" stopColor="#3fa5ff" />
              <stop offset="1" stopColor="#43e7c4" />
            </linearGradient>
          </defs>
          <path
            d="M12 118 A108 108 0 0 1 228 118"
            fill="none"
            stroke="var(--track)"
            strokeWidth="16"
            strokeLinecap="round"
          />
          {ratio !== null && ratio > 0 && (
            <path
              d="M12 118 A108 108 0 0 1 228 118"
              fill="none"
              stroke={over ? "var(--negative)" : "url(#" + id + ")"}
              strokeWidth="16"
              strokeLinecap="round"
              pathLength={100}
              strokeDasharray={100 * Math.min(1, ratio) + " 100"}
            />
          )}
          {Array.from({ length: 41 }, (_, i) => (
            <path
              key={i}
              d={i % 5 === 0 ? "M120 24v7" : "M120 24v4"}
              stroke="var(--muted)"
              strokeOpacity={i % 5 === 0 ? 0.8 : 0.42}
              strokeWidth="1.2"
              transform={"rotate(" + (i * 4.5 - 90) + " 120 118)"}
            />
          ))}
        </svg>
        <div>
          <strong
            className={(over ? "neg " : "") + (label.length > 6 ? "long" : "")}
          >
            {label}
          </strong>
          {p?.Limit !== 0 && <span>{t.used}</span>}
        </div>
      </div>
      <div className={stacked ? "capbottom stacked" : "capbottom"}>
        {limits.map(({ key, value }) => (
          <div key={key}>
            <span>{t[key]}</span>
            <strong>
              {value === null ? (
                "—"
              ) : (
                <>
                  {value} <small>XTZ</small>
                </>
              )}
            </strong>
          </div>
        ))}
      </div>
    </section>
  );
}

export function DelegatorCharts({
  lang,
  data,
  days,
  setDays,
  report,
  due,
  openPayout,
  edit,
  showTable,
}: Props) {
  const t = delegatorLabels(lang);
  const [metric, choose] = useState<ChartKey>("total");
  const all = data.map((p) => ({
    time: p.time,
    value: metric === "total" ? p.staked + p.delegated : p[metric],
  }));
  const cards = [
    ["count", Users],
    ["delegated", Coins],
    ["staked", Stack],
  ] as const;
  return (
    <>
      <div className="cards">
        {cards.map(([k, Icon]) => {
          const series = data.map((p) => ({ time: p.time, value: p[k] }));
          const count = k === "count";
          return (
            <button
              key={k}
              className={"panel dg-stat " + k}
              onClick={() =>
                k === "count" ? showTable() : choose(k === metric ? "total" : k)
              }
              aria-pressed={count ? undefined : k === metric}
            >
              <span className="keyline">
                <Icon />
                {count ? t.persons : t[k]}
              </span>
              <span className="amount">
                <Amount
                  lang={lang}
                  value={series[series.length - 1]?.value ?? null}
                  count={count}
                />
              </span>
              <span className="comp">
                <Trend series={series} days={days} lang={lang} count={count} />
                <span>
                  {days} {t.day}
                </span>
                {series.length > 1 && (
                  <span className="sparkline">
                    <Coordinates series={series} days={days} spark />
                  </span>
                )}
              </span>
            </button>
          );
        })}
        <button className="panel dg-stat accent" onClick={openPayout}>
          <Layers active={false} />
          <span className="keyline">
            <HandCoins />
            {t.due}
          </span>
          <span className="amount">
            <Amount lang={lang} value={due} />
          </span>
          <span className="more">
            {t.toPayout}
            <ArrowRight />
          </span>
        </button>
      </div>
      <div className="graphs">
        <section className={"panel chart " + metric}>
          <div className="spread">
            <label className="chartpick">
              {t[metric]}
              <ChevronDown />
              <select
                aria-label={t.chartHint}
                value={metric}
                onChange={(e) => choose(e.target.value as ChartKey)}
              >
                {(["total", "delegated", "staked"] as const).map((k) => (
                  <option key={k} value={k}>
                    {t[k]}
                  </option>
                ))}
              </select>
            </label>
            <Time value={days} set={setDays} lang={lang} />
          </div>
          <div className="amount">
            <Amount lang={lang} value={all[all.length - 1]?.value ?? null} />
            <Trend series={all} days={days} lang={lang} />
          </div>
          <Plot lang={lang} series={all} days={days} />
        </section>
        <Capacity report={report} edit={edit} lang={lang} />
      </div>
    </>
  );
}
