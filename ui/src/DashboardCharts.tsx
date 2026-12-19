import { useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  ChevronRight,
  Coins,
  HardDrive,
  TrendingDown,
  TrendingUp,
} from "lucide-react";
import { desktopFormat, type Language } from "./ru";
import type { State } from "./wire";
import {
  resourceSeries,
  rewardStep,
  rewardSeries,
  segments,
  type ChartPoint,
} from "./dashboardSeries";
import "./dashboardCharts.css";

export const chartWords = {
  ru: {
    rewards: "Награды",
    resources: "Ресурсы компьютера",
    hour: " ч",
    day: " д",
    ram: "ОЗУ",
    on: "Показывать награды",
    off: "Отключить TzKT",
    consent:
      "Для просмотра наград приложение будет отправлять публичный адрес делегата и название сети в сторонний сервис TzKT. Запросы только для чтения.",
    source: "Завершённые циклы",
    detail:
      "Награды за блоки, аттестации, DAL и раскрытие случайных чисел до выплат делегаторам. Без долей других стейкеров, комиссий и штрафов.",
    trend: "По сравнению с предыдущим периодом",
    waiting:
      "Ждём подтверждения активного делегата от синхронизированного узла.",
    loading: "Загружаем награды…",
    error: "Не удалось получить данные TzKT.",
    stale: "Данные наград устарели.",
    collecting: "Собираем историю нагрузки…",
    unavailable: "Нет свежих данных о нагрузке.",
  },
  en: {
    rewards: "Rewards",
    resources: "Computer resources",
    hour: "h",
    day: "d",
    ram: "RAM",
    on: "Show rewards",
    off: "Disable TzKT",
    consent:
      "To show rewards, the app will send your public delegate address and network name to TzKT, a third-party service. Requests are read-only.",
    source: "Completed cycles",
    detail:
      "Block, attestation, DAL and randomness rewards before delegator payouts. Excludes other stakers’ shares, fees and penalties.",
    trend: "Compared with the previous period",
    waiting: "Waiting for the synced node to confirm an active delegate.",
    loading: "Loading rewards…",
    error: "Could not retrieve data from TzKT.",
    stale: "Reward data is out of date.",
    collecting: "Collecting resource history…",
    unavailable: "No recent resource readings.",
  },
  es: {
    rewards: "Recompensas",
    resources: "Recursos del equipo",
    hour: " h",
    day: " d",
    ram: "RAM",
    on: "Mostrar recompensas",
    off: "Desactivar TzKT",
    consent:
      "Para mostrar las recompensas, la aplicación enviará la dirección pública del delegado y el nombre de la red al servicio externo TzKT. Las consultas son de solo lectura.",
    source: "Ciclos completados",
    detail:
      "Recompensas por bloques, atestaciones, DAL y aleatoriedad antes del pago a los delegadores. Se excluyen las partes de otros participantes, comisiones y penalizaciones.",
    trend: "Comparación con el período anterior",
    waiting:
      "Esperando a que el nodo sincronizado confirme un delegado activo.",
    loading: "Cargando recompensas…",
    error: "No se han podido obtener datos de TzKT.",
    stale: "Los datos de recompensas están desactualizados.",
    collecting: "Recopilando el historial de uso…",
    unavailable: "No hay mediciones recientes.",
  },
  fr: {
    rewards: "Récompenses",
    resources: "Ressources système",
    hour: " h",
    day: " j",
    ram: "RAM",
    on: "Afficher les récompenses",
    off: "Désactiver TzKT",
    consent:
      "Pour afficher les récompenses, l’application enverra l’adresse publique du délégué et le nom du réseau au service tiers TzKT. Les requêtes sont en lecture seule.",
    source: "Cycles terminés",
    detail:
      "Récompenses de blocs, d’attestations, de DAL et d’aléa avant versement aux délégants. Hors parts des autres stakers, frais et pénalités.",
    trend: "Par rapport à la période précédente",
    waiting:
      "En attente de confirmation d’un délégué actif par le nœud synchronisé.",
    loading: "Chargement des récompenses…",
    error: "Impossible de récupérer les données de TzKT.",
    stale: "Les données des récompenses sont périmées.",
    collecting: "Collecte de l’historique d’utilisation…",
    unavailable: "Aucune mesure récente.",
  },
  ja: {
    rewards: "報酬",
    resources: "システムリソース",
    hour: "時間",
    day: "日",
    ram: "メモリ",
    on: "報酬を表示",
    off: "TzKT を無効にする",
    consent:
      "報酬を表示するため、委任先の公開アドレスとネットワーク名を外部サービス TzKT に送信します。読み取り専用のリクエストです。",
    source: "完了したサイクル",
    detail:
      "委任者への分配前のブロック、アテステーション、DAL、乱数生成の報酬です。他のステーカーの取り分、手数料、ペナルティは含みません。",
    trend: "前の期間との比較",
    waiting: "同期したノードがアクティブな委任先を確認するまでお待ちください。",
    loading: "報酬を読み込み中…",
    error: "TzKT からデータを取得できませんでした。",
    stale: "報酬データが古くなっています。",
    collecting: "使用状況の履歴を収集中…",
    unavailable: "最近の測定値がありません。",
  },
};

function ChartHeading<T extends number>({
  title,
  onDetails,
  options,
  value,
  select,
}: {
  title: string;
  onDetails?: () => void;
  options: [T, string][];
  value: T;
  select: (n: T) => void;
}) {
  return (
    <div className="db-chart-heading">
      <h3>
        {onDetails ? (
          <button className="db-link db-chart-link" onClick={onDetails}>
            {title}
            <ChevronRight />
          </button>
        ) : (
          title
        )}
      </h3>
      <div role="group" aria-label={title} className="db-chart-period">
        {options.map(([n, label]) => (
          <button
            type="button"
            key={n}
            aria-pressed={n === value}
            onClick={() => select(n)}
          >
            {label}
          </button>
        ))}
      </div>
    </div>
  );
}

const xtz = (n: number, locale: string) =>
  n.toLocaleString(locale, { maximumFractionDigits: 6 });
const percent = (n: number | null | undefined, locale: string) =>
  n == null
    ? "—"
    : n.toLocaleString(locale, { maximumFractionDigits: 1 }) + "%";

type PlotProps = { points: ChartPoint[]; lang: Language; days?: 1 | 7 | 30 };
function Plot({ points, lang, days }: PlotProps) {
  const box = useRef<HTMLDivElement>(null);
  const id = useId();
  const [{ width, height }, resize] = useState({ width: 480, height: 148 });
  const [cursor, setCursor] = useState<number | null>(null);
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect;
      if (width > 0 && height > 0) resize({ width, height });
    });
    observer.observe(box.current!);
    return () => observer.disconnect();
  }, []);
  const w = chartWords[lang];
  const { locale } = useMemo(() => desktopFormat(lang), [lang]);
  const last = points.length - 1,
    firstTime = points[0].time,
    span = points[last].time - firstTime;
  const dates = days !== undefined && days !== 1;
  const short = span < 360;
  const tickFormat = useMemo(
    () =>
      new Intl.DateTimeFormat(
        locale,
        dates
          ? { day: "numeric", month: "short" }
          : {
              hour: "2-digit",
              minute: "2-digit",
              second: short ? "2-digit" : undefined,
              hourCycle: "h23",
            },
      ),
    [dates, locale, short],
  );
  const fullFormat = useMemo(
    () =>
      new Intl.DateTimeFormat(locale, {
        day: "numeric",
        month: "short",
        hour: "2-digit",
        minute: "2-digit",
        second: !days ? "2-digit" : undefined,
        hourCycle: "h23",
      }),
    [days, locale],
  );
  const step = days
    ? rewardStep(Math.max(...points.map((p) => p.value ?? 0)))
    : 25;
  const ticks = Array.from({ length: 5 }, (_, i) =>
    days ? xtz(i * step, locale) : i * 25 + "%",
  );
  const left = Math.max(...ticks.map((t) => t.length)) * 7.5 + 12,
    right = width - 10,
    bottom = height - 26;
  const xTime = (t: number) => left + ((right - left) * (t - firstTime)) / span;
  const x = (i: number) => xTime(points[i].time);
  const y = (v: number) => bottom - ((bottom - 9) * v) / (4 * step);
  const capacity = Math.max(
    2,
    Math.min(
      points.length,
      7,
      Math.floor((right - left) / (dates || short ? 73 : 55)) + 1,
    ),
  );
  // Семь дней делим на равные интервалы, без сближения соседних подписей.
  const count = days === 7 && capacity < 7 ? Math.min(capacity, 4) : capacity;
  const nearest = (time: number) =>
    points.reduce(
      (best, p, i) =>
        Math.abs(p.time - time) < Math.abs(points[best].time - time) ? i : best,
      last,
    );
  const index = cursor == null ? last : nearest(cursor);
  const point = points[index];
  const stamp = fullFormat.format(point.time * 1000);
  const range = days
    ? fullFormat.format((point.time - (days === 1 ? 3600 : 86400)) * 1000) +
      " – " +
      stamp
    : stamp;
  const note = days
    ? xtz(point.value!, locale) + " XTZ"
    : "CPU " +
      percent(point.value, locale) +
      " · " +
      w.ram +
      " " +
      percent(point.memory, locale);
  function line(field: "value" | "memory", color: string) {
    const gradient = id + field;
    return (
      <g>
        <defs>
          <linearGradient id={gradient} x1="0" x2="0" y1="0" y2="1">
            <stop
              offset="0%"
              stopColor={color}
              stopOpacity={days ? 0.4 : 0.22}
            />
            <stop offset="100%" stopColor={color} stopOpacity={0.01} />
          </linearGradient>
        </defs>
        {segments(points, field).map((group) => {
          const start = x(group[0].index);
          const d = group
            .map(({ index: i, value }, n) => {
              const end = x(i) + " " + y(value);
              if (!n) return "M " + end;
              if (!days) return "L " + end;
              const previous = group[n - 1];
              const mid = (x(previous.index) + x(i)) / 2;
              return ["C", mid, y(previous.value), mid, y(value), end].join(
                " ",
              );
            })
            .join(" ");
          return (
            <g key={group[0].index}>
              <path
                d={d + " V " + bottom + " H " + start + " Z"}
                fill={"url(#" + gradient + ")"}
              />
              <path
                d={d}
                stroke={color}
                strokeWidth={days ? 3.2 : 2}
                strokeLinejoin="round"
                strokeLinecap="round"
                fill="none"
              />
              {group.map(({ index: i, value }) => {
                const active = i === index,
                  end = i === last;
                if (!days && !active && !end && group.length > 1) return null;
                return (
                  <g key={i}>
                    {active && days && (
                      <circle
                        cx={x(i)}
                        cy={y(value)}
                        r={11}
                        fill={color}
                        opacity={0.23}
                      />
                    )}
                    <circle
                      cx={x(i)}
                      cy={y(value)}
                      r={active ? (days ? 5 : 3.6) : days === 7 ? 3.7 : 2.6}
                      fill={active || !days ? color : "var(--paper)"}
                      stroke={
                        active && days
                          ? "white"
                          : !days
                            ? "var(--paper)"
                            : color
                      }
                      strokeWidth={days ? 2.3 : 1.5}
                    />
                  </g>
                );
              })}
            </g>
          );
        })}
      </g>
    );
  }
  return (
    <div
      className="db-chart-plot"
      ref={box}
      role="slider"
      aria-label={days ? w.rewards : w.resources}
      aria-valuemin={1}
      aria-valuemax={points.length}
      aria-valuenow={index + 1}
      aria-valuetext={range + " · " + note}
      tabIndex={0}
      onPointerMove={(e) => {
        const pos = e.clientX - e.currentTarget.getBoundingClientRect().left;
        setCursor(firstTime + (span * (pos - left)) / (right - left));
      }}
      onPointerLeave={() => setCursor(null)}
      onBlur={() => setCursor(null)}
      onFocus={() => setCursor(points[last].time)}
      onKeyDown={(e) => {
        if (e.key === "Escape") {
          setCursor(null);
          return;
        }
        const next: Record<string, number> = {
          ArrowLeft: index - 1,
          ArrowDown: index - 1,
          ArrowRight: index + 1,
          ArrowUp: index + 1,
          Home: 0,
          End: last,
        };
        if (next[e.key] === undefined) return;
        e.preventDefault();
        setCursor(points[Math.min(last, Math.max(0, next[e.key]))].time);
      }}
    >
      <svg aria-hidden="true" viewBox={`0 0 ${width} ${height}`}>
        {ticks.map((label, i) => (
          <g key={i}>
            <line
              x1={left}
              x2={right}
              y1={y(i * step)}
              y2={y(i * step)}
              stroke="var(--line)"
              strokeWidth={1}
              strokeDasharray={i ? "4 4" : undefined}
            />
            <text textAnchor="end" x={left - 11} y={y(i * step) + 4}>
              {label}
            </text>
          </g>
        ))}
        {Array.from({ length: count }, (_, i) => {
          const fraction = i / (count - 1);
          const time = days
            ? points[Math.round(fraction * last)].time
            : firstTime + fraction * span;
          return (
            <text
              key={i}
              x={Math.min(width - 29, Math.max(29, xTime(time)))}
              y={height - 2}
              textAnchor="middle"
            >
              {tickFormat.format(time * 1000)}
            </text>
          );
        })}
        {cursor != null && (
          <line
            x1={x(index)}
            x2={x(index)}
            y1={0}
            y2={bottom}
            stroke="var(--muted)"
            strokeWidth={1}
            strokeDasharray="3 4"
          />
        )}
        {line("value", "#508bff")}
        {!days && line("memory", "var(--db-ram)")}
      </svg>
      {cursor != null && (
        <div
          aria-hidden="true"
          className="db-chart-tip"
          style={
            x(index) > width / 2
              ? { right: Math.min(width / 2, width - x(index) + 10) }
              : { left: x(index) + 10 }
          }
        >
          {range}
          <b>{note}</b>
        </div>
      )}
    </div>
  );
}

type RewardProps = {
  onDetails: () => void;
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
};
export function RewardChart({ s, busy, send, onDetails }: RewardProps) {
  const [days, select] = useState<1 | 7 | 30>(7);
  const w = chartWords[s.Language],
    { t, locale } = desktopFormat(s.Language);
  const status = s.Dashboard?.RewardStatus ?? "off";
  const data =
    status === "ready"
      ? rewardSeries(s.Dashboard.Rewards, s.Dashboard.RewardTime, days)
      : null;
  const change = data?.change;
  const enabled = status !== "off";
  const canEnable = !enabled && !!s.Config.Address;
  const message = {
    off: canEnable ? w.consent : t("addAnAddress"),
    loading: w.loading,
    waiting: w.waiting,
    stale: w.stale,
    error: w.error,
    ready: w.error, // отказ при некорректной выборке
  }[status];
  return (
    <section className="db-panel db-chart db-chart-reward">
      <ChartHeading<1 | 7 | 30>
        title={w.rewards}
        onDetails={onDetails}
        value={days}
        select={select}
        options={[
          [1, "24" + w.hour],
          [7, "7" + w.day],
          [30, "30" + w.day],
        ]}
      />
      {data ? (
        <>
          <div className="db-chart-amount">
            <strong>
              {xtz(data.total, locale)} <small>XTZ</small>
            </strong>
            {change != null && (
              <span
                className={"db-chart-trend" + (change < 0 ? " down" : "")}
                title={w.trend}
                role="img"
                aria-label={w.trend + " " + percent(change, locale)}
              >
                {change > 0 ? (
                  <TrendingUp aria-hidden="true" />
                ) : change < 0 ? (
                  <TrendingDown aria-hidden="true" />
                ) : null}
                {percent(change, locale)}
              </span>
            )}
          </div>
          <Plot key={days} lang={s.Language} days={days} points={data.points} />
        </>
      ) : (
        <div className="db-chart-empty" role="status">
          <Coins aria-hidden="true" />
          <p>{message}</p>
          {canEnable && (
            <button
              type="button"
              disabled={busy}
              onClick={() =>
                void send(
                  "rewards",
                  "on:" + s.NetworkName + ":" + s.Config.Address,
                )
              }
            >
              {w.on}
            </button>
          )}
        </div>
      )}
      {enabled && (
        <div className="db-chart-source">
          <span title={w.detail}>{w.source}</span>
          <button
            type="button"
            disabled={busy}
            onClick={() => void send("rewards", "off")}
          >
            {w.off}
          </button>
        </div>
      )}
    </section>
  );
}

export function ResourceChart({ s }: { s: State }) {
  const [hours, select] = useState<1 | 6 | 24>(1);
  const { t, storage, gib, locale } = desktopFormat(s.Language),
    w = chartWords[s.Language];
  const { points, fresh } = resourceSeries(
    s.Dashboard?.Resources,
    s.Dashboard?.Updated || Math.floor(Date.now() / 1000),
    hours,
  );
  const last = points[points.length - 1];
  const cpu = fresh ? last.value : null;
  const ram =
    fresh && last.memory != null
      ? (fresh.Used / (1 << 30)).toLocaleString(locale, {
          maximumFractionDigits: 1,
        }) +
        " / " +
        gib(fresh.Total)
      : "—";
  return (
    <section className="db-panel db-chart db-chart-resource">
      <ChartHeading<1 | 6 | 24>
        title={w.resources}
        value={hours}
        select={select}
        options={[
          [1, "1" + w.hour],
          [6, "6" + w.hour],
          [24, "24" + w.hour],
        ]}
      />
      <div className="db-chart-legend">
        <span>
          CPU <b>{percent(cpu, locale)}</b>
        </span>
        <span>
          {w.ram} <b>{ram}</b>
        </span>
      </div>
      {points.filter((p) => p.value != null || p.memory != null).length > 1 ? (
        <Plot key={hours} lang={s.Language} points={points} />
      ) : (
        <div className="db-chart-empty" role="status">
          {points.length > 0 &&
          (!fresh || (last.value === null && last.memory == null))
            ? w.unavailable
            : w.collecting}
        </div>
      )}
      <div className="db-chart-disk">
        <HardDrive aria-hidden="true" />
        <span title={t("nodeUsageHint")}>
          {t("nodeData")} <b>{storage(s.Metrics.NodeBytes)}</b>
        </span>
        <span title={t("nodeFreeSpaceHint")}>
          {t("freeSpace")} <b>{storage(s.Machine.Disk)}</b>
        </span>
      </div>
    </section>
  );
}
