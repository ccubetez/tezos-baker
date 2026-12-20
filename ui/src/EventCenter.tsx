import { useEffect, useState, type ReactNode } from "react";
import {
  ArrowRight,
  Bell,
  BellRing,
  Blocks,
  CalendarCheck,
  CalendarClock,
  CalendarDays,
  ChartNoAxesCombined,
  Check,
  CheckCheck,
  ChevronRight,
  CircleCheck,
  CircleHelp,
  CirclePause,
  Clock3,
  Coins,
  HardDrive,
  Info,
  Layers3,
  LoaderCircle,
  RefreshCw,
  RotateCw,
  Send,
  Server,
  Settings2,
  ShieldCheck,
  Timer,
  TriangleAlert,
  Users,
  Vote,
  Wallet,
  type LucideIcon,
} from "lucide-react";
import { fresh } from "./wizardFlow";
import { syncedNetwork } from "./QuickLaunch";
import { desktopFormat } from "./ru";
import type { State } from "./wire";
import { governanceLabels } from "./governanceLocales";
import { eventLabels } from "./eventLocales";
import {
  eventKinds,
  type CalendarItem,
  type CalendarKind,
  type EventKind,
  type EventItem,
  type EventState,
  type DayReport,
} from "./eventTypes";
import {
  calendarItems,
  duration,
  hasReport,
  localInput,
  maxDelay,
  reminderTime,
  repeatDays,
  reportAmount,
  runningRatio,
} from "./eventMath";
import "./eventCenter.css";

type Common = {
  s: State;
  go: (page: number) => void;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
};
type Labels = ReturnType<typeof eventLabels>;
const tabs = {
  calendar: CalendarDays,
  inbox: Bell,
  report: ChartNoAxesCombined,
  settings: Settings2,
};
type Tab = keyof typeof tabs;
const agendaLabels = {
  baking: "baking",
  attestation: "attestation",
  reserve: "reserve",
  cycle: "cycleEnd",
  payout: "review",
  activation: "adoption",
  vote: "voteEnd",
} satisfies Record<CalendarKind, keyof Labels>;
const icons: Record<CalendarKind | EventKind, LucideIcon> = {
  baking: Blocks,
  baked: Blocks,
  attestation: ShieldCheck,
  reserve: Timer,
  cycle: RotateCw,
  activation: Layers3,
  vote: Vote,
  payout: Wallet,
  rewards: Coins,
  delegator: Users,
  missed: TriangleAlert,
  stopped: CirclePause,
  disk: HardDrive,
  octez: Server,
  summary: ChartNoAxesCombined,
};

function format(s: State) {
  const { locale, count, t: base, coin } = desktopFormat(s.Language);
  const t = eventLabels(s.Language);
  const units = [
    base("days"),
    base("hours"),
    base("minutes"),
    base("seconds"),
  ] as const;
  const stamp = (unix: number, opts: Intl.DateTimeFormatOptions) =>
    new Date(unix * 1000).toLocaleString(locale, opts);
  const day = (unix: number, now: number) => {
    const d = new Date(now * 1000);
    const compare = new Date(unix * 1000).toDateString();
    if (compare === d.toDateString()) return t.today;
    d.setDate(d.getDate() + 1);
    if (compare === d.toDateString()) return t.tomorrow;
    return stamp(unix, {
      month: "short",
      day: "numeric",
      year:
        new Date(unix * 1000).getFullYear() ===
        new Date(now * 1000).getFullYear()
          ? undefined
          : "numeric",
    });
  };
  return {
    t,
    count,
    locale,
    coin,
    giB: base("suffixGiB"),
    relative: (unix: number, now: number) =>
      unix <= 0 ? t.noTime : unix <= now ? t.now : duration(unix - now, units),
    span: (seconds: number) => duration(seconds, units),
    date: (unix: number, now: number) =>
      unix > 0
        ? day(unix, now) +
          " · " +
          stamp(unix, { hour: "2-digit", minute: "2-digit" })
        : t.noTime,
    logTime: (unix: number) =>
      stamp(unix, {
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      }),
  };
}
type Format = ReturnType<typeof format>;
function Badge({ kind }: { kind: CalendarKind | EventKind }) {
  const Symbol = icons[kind] ?? Bell;
  return (
    <span aria-hidden className="ec-icon" data-kind={kind}>
      <Symbol />
    </span>
  );
}

function entryInfo(item: CalendarItem, f: Format) {
  const { t, count } = f;
  let detail = "";
  if (item.Kind === "reserve") detail = t.round + " " + count(item.Value);
  if (item.Kind === "cycle") detail = t.cycle + " " + count(item.Value);
  if (item.Kind === "vote" || item.Kind === "activation")
    detail = t.period + " " + count(item.Value);
  return [detail, item.Level > 0 && t.block + " " + count(item.Level)]
    .filter(Boolean)
    .join(" · ");
}
function useTime() {
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000));
  useEffect(() => {
    const id = setInterval(() => setNow(Math.floor(Date.now() / 1000)), 1000);
    return () => clearInterval(id);
  }, []);
  return now;
}
function agenda(s: State, center: EventState, now: number) {
  const synced =
    syncedNetwork(s) &&
    s.Config.Network === s.NetworkName &&
    fresh(s.Node.HeadTime, Date.now());
  const { items, live } = calendarItems(center, synced, s.Node.Level, now);
  const note: keyof Labels | null = live
    ? null
    : !synced || center.Status === "waiting"
      ? "syncing"
      : center.Status === "loading"
        ? "loading"
        : center.Status === "error"
          ? "error"
          : "stale";
  return { items, note, live };
}
function EmptyMessage({
  icon: Symbol,
  text,
  id,
}: {
  icon: LucideIcon;
  text: string;
  id?: string;
}) {
  return (
    <div data-testid={id} className="ec-empty">
      <Symbol aria-hidden />
      {text}
    </div>
  );
}
function Row({
  item,
  f,
  now,
  compact = false,
}: {
  item: CalendarItem;
  f: Format;
  now: number;
  compact?: boolean;
}) {
  const info = compact ? "" : entryInfo(item, f);
  return (
    <div className="ec-row" data-testid={"events-" + item.Kind}>
      <Badge kind={item.Kind} />
      <div>
        <strong>{f.t[agendaLabels[item.Kind]]}</strong>
        {info && <small>{info}</small>}
      </div>
      <div className="ec-due">
        <b>{f.relative(item.Time, now)}</b>
        {!compact && item.Time > 0 && <small>{f.date(item.Time, now)}</small>}
      </div>
    </div>
  );
}

export function CalendarPreview({
  s,
  go,
  advanced,
}: Common & { advanced: boolean }) {
  const now = useTime();
  const center = s.Center;
  if (!center) return null;
  const f = format(s),
    { t } = f;
  const { items, note } = agenda(s, center, now);
  return (
    <section
      className="ec ec-preview db-panel"
      data-testid="calendar-preview"
      data-mode={advanced ? "advanced" : "simple"}
    >
      <div className="ec-between">
        <h3>
          <CalendarClock aria-hidden />
          {t.upcoming}
        </h3>
        <button
          type="button"
          className="ec-link"
          data-testid="calendar-open"
          onClick={() => go(12)}
        >
          {t.viewAll}
          {center.Unread > 0 && (
            <span className="ec-qty">{f.count(center.Unread)}</span>
          )}
          <ChevronRight aria-hidden />
        </button>
      </div>
      {items.length > 0 ? (
        <div
          className="ec-preview-list"
          data-three={advanced && items.length >= 3}
        >
          {items.slice(0, advanced ? 3 : 2).map((item) => (
            <Row key={item.Kind} item={item} f={f} now={now} compact />
          ))}
        </div>
      ) : (
        <small className="ec-note">{note ? t[note] : t.noEvents}</small>
      )}
    </section>
  );
}

type Shared = Common & {
  center: EventState;
  f: Format;
  switchTab: (tab: Tab) => void;
};

function Next({
  item,
  f,
  now,
}: {
  item: CalendarItem;
  f: Format;
  now: number;
}) {
  const Symbol = icons[item.Kind] ?? CalendarClock;
  const info = entryInfo(item, f);
  return (
    <section data-testid={"events-" + item.Kind} className="ec-hero">
      <div>
        <span>
          <Symbol aria-hidden />
          {f.t.next}
        </span>
        <h2>{f.t[agendaLabels[item.Kind]]}</h2>
        {info && <div>{info}</div>}
      </div>
      <div className="ec-clock">
        <b>{f.relative(item.Time, now)}</b>
        {item.Time > 0 && (
          <span>
            <Clock3 aria-hidden />
            {f.date(item.Time, now)}
          </span>
        )}
      </div>
    </section>
  );
}

function Protocol({
  s,
  center,
  go,
  f,
  note,
}: Shared & { note: keyof Labels | null }) {
  const { t } = f;
  const proposed = !note && center.Phase === "adoption";
  const status = proposed
    ? center.Proposal && center.Readiness !== "none"
      ? center.Readiness
      : "unknown"
    : !note && !center.Phase
      ? "unknown"
      : "none";
  const Icon =
    status === "none"
      ? Server
      : status === "upgrade"
        ? TriangleAlert
        : status === "ready"
          ? CircleCheck
          : CircleHelp;
  const phase = governanceLabels(s.Language);
  const phaseText = [
    "proposal",
    "exploration",
    "cooldown",
    "promotion",
    "adoption",
  ].includes(center.Phase)
    ? phase[center.Phase as keyof typeof phase]
    : "";
  return (
    <section className="ec-card" data-testid="events-protocol">
      <h2>
        <Layers3 aria-hidden />
        {t.protocol}
      </h2>
      <div className={"ec-check " + (status || "")}>
        <Icon aria-hidden />
        <div>
          {note
            ? t[note]
            : status === "none"
              ? t.none
              : status === "ready"
                ? t.approved
                : status === "upgrade"
                  ? t.upgrade
                  : t.unknown}
        </div>
      </div>
      {s.Version && (
        <div className="ec-between ec-data">
          <span>{t.current}</span>
          <b>Octez {s.Version}</b>
        </div>
      )}
      {!note && phaseText && (
        <div className="ec-between ec-data">
          <span>{t.period}</span>
          <b>{phaseText}</b>
        </div>
      )}
      {proposed && center.Proposal && (
        <code className="ec-hash">{center.Proposal}</code>
      )}
      <div className="ec-actions">
        <button
          className={status === "upgrade" ? "primary" : ""}
          data-testid="events-update"
          onClick={() => go(7)}
        >
          {t.update}
          <ArrowRight aria-hidden />
        </button>
        <button
          className="ec-link"
          data-testid="events-governance"
          onClick={() => go(11)}
        >
          {t.governance}
          <ChevronRight aria-hidden />
        </button>
      </div>
    </section>
  );
}

function Calendar(p: Shared) {
  const { s, center, f, busy, send, switchTab } = p;
  const now = useTime();
  const { t } = f;
  const { items, live, note } = agenda(s, center, now);
  const [first, ...rest] = items;
  return (
    <div className="ec-stack">
      {first && <Next item={first} f={f} now={now} />}
      <div className="ec-layout">
        <section className="ec-card">
          <div className="ec-between">
            <h2>
              <CalendarClock aria-hidden />
              {t.upcoming}
            </h2>
            <button
              className="ec-link"
              disabled={busy || center.Status === "loading"}
              data-testid="events-refresh"
              onClick={() => send("eventRefresh", center.Scope)}
            >
              <RefreshCw aria-hidden />
              {t.refresh}
            </button>
          </div>
          {note && (
            <EmptyMessage
              icon={note === "loading" ? LoaderCircle : Info}
              text={t[note]}
              id="events-sync"
            />
          )}
          {rest.map((item) => (
            <Row key={item.Kind} item={item} f={f} now={now} />
          ))}
          {!first && live && (
            <EmptyMessage
              icon={CalendarCheck}
              text={t.noEvents}
              id="events-empty"
            />
          )}
          {live && (
            <div className="ec-foot">
              <small>{s.Config.Address ? t.horizon : t.noAddress}</small>
              <small>{t.estimates}</small>
              <small>
                {t.source} · {f.logTime(center.Updated)}
              </small>
            </div>
          )}
        </section>
        <div className="ec-stack">
          <Protocol {...p} note={note} />
          <section className="ec-card">
            <div className="ec-between">
              <h2>
                <Wallet aria-hidden />
                {t.schedule}
              </h2>
              <button
                className="ec-link"
                data-testid="events-configure"
                onClick={() => switchTab("settings")}
              >
                {t.settings}
                <ChevronRight aria-hidden />
              </button>
            </div>
            <p>
              {center.PayoutAt ? f.date(center.PayoutAt, now) : t.scheduleHint}
            </p>
            {center.PayoutAt > 0 && (
              <button
                className="ec-link"
                data-testid="events-payouts"
                onClick={() => p.go(5)}
              >
                {t.payouts}
                <ChevronRight aria-hidden />
              </button>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}

const destinations = {
  baked: 0,
  rewards: 9,
  delegator: 10,
  vote: 11,
  missed: 0,
  stopped: 8,
  disk: 8,
  octez: 7,
  activation: 11,
  payout: 5,
} satisfies Record<Exclude<EventKind, "summary">, number>;

function detail(item: EventItem, f: Format) {
  const n = item.Value,
    v = f.count(n),
    t = f.t;
  switch (item.Kind) {
    case "baked":
      return t.block + " " + v;
    case "rewards":
      return t.cycle + " " + v;
    case "delegator":
      return "+" + v;
    case "missed":
      return v;
    case "vote":
      return t.period + " " + v;
    case "disk":
      return t.free + " " + v + f.giB;
    default:
      return "";
  }
}
function Inbox({ center, f, send, go, busy, switchTab }: Shared) {
  const { t } = f;
  const [unread, filter] = useState(false);
  const items = (center.Items ?? []).filter((item) => !unread || !item.Read);
  const read = (id: string | number) =>
    send("eventRead", center.Scope + ":" + id);
  const disabled = busy || center.Problem === "storage";
  return (
    <section className="ec-card">
      <div className="ec-between">
        <div className="ec-segment" role="group" aria-label={t.alerts}>
          {(["all", "unread"] as const).map((key) => (
            <button
              key={key}
              aria-pressed={unread === (key === "unread")}
              data-testid={"events-filter-" + key}
              onClick={() => filter(key === "unread")}
            >
              {t[key]}
            </button>
          ))}
        </div>
        <button
          className="ec-link"
          data-testid="events-read-all"
          disabled={disabled || !center.Unread}
          onClick={() => read("all")}
        >
          <CheckCheck aria-hidden />
          {t.readAll}
        </button>
      </div>
      {items.length === 0 && (
        <EmptyMessage
          icon={unread ? CheckCheck : Bell}
          text={unread ? t.emptyUnread : t.emptyInbox}
          id="events-inbox-empty"
        />
      )}
      {items.map((item) => (
        <div
          key={item.ID}
          data-testid="events-item"
          data-kind={item.Kind}
          data-read={item.Read}
          className="ec-alert"
        >
          <Badge kind={item.Kind} />
          <div>
            <strong>
              {!item.Read && <i aria-label={t.unread} />}
              {t[item.Kind]}
            </strong>
            <small>
              {[detail(item, f), f.logTime(item.Time)]
                .filter(Boolean)
                .join(" · ")}
            </small>
          </div>
          <div className="ec-actions">
            {!item.Read && (
              <button
                className="ec-link"
                disabled={disabled}
                data-testid="events-read"
                onClick={() => read(item.ID)}
              >
                <Check aria-hidden />
                {t.read}
              </button>
            )}
            {(item.Kind !== "summary" ||
              (hasReport(center.Yesterday) &&
                localInput(item.Time).slice(0, 10) === center.Today?.Date)) && (
              <button
                data-testid="events-details"
                title={t.details}
                aria-label={t.details + " · " + t[item.Kind]}
                onClick={() =>
                  item.Kind === "summary"
                    ? switchTab("report")
                    : go(destinations[item.Kind])
                }
              >
                <ChevronRight aria-hidden />
              </button>
            )}
          </div>
        </div>
      ))}
    </section>
  );
}

function Statistic({
  icon: Symbol,
  label,
  value,
}: {
  icon: LucideIcon;
  label: string;
  value: ReactNode;
}) {
  return (
    <div className="ec-stat">
      <small>
        <Symbol aria-hidden />
        {label}
      </small>
      <b>{value}</b>
    </div>
  );
}

function Report({
  center,
  f,
  initialYesterday,
}: {
  center: EventState;
  f: Format;
  initialYesterday: boolean;
}) {
  const { t } = f;
  const [yesterday, pick] = useState(initialYesterday);
  const day: DayReport = yesterday ? center.Yesterday : center.Today;
  const number = (n: number) =>
    Number.isSafeInteger(n) && n >= 0 ? f.count(n) : "—";
  const ratio = day && runningRatio(day.Running, day.Observed);
  const pct =
    ratio != null
      ? ratio.toLocaleString(f.locale, {
          style: "percent",
          maximumFractionDigits: 1,
        })
      : "—";
  const reward = reportAmount(day?.Rewards);
  const amount = reward == null ? "—" : f.coin(reward) + " XTZ";
  return (
    <section className="ec-card" data-testid="events-report">
      <div className="ec-between">
        <h2>
          <ChartNoAxesCombined aria-hidden />
          {day?.Date
            ? new Date(day.Date + "T12:00:00").toLocaleDateString(f.locale, {
                year: "numeric",
                month: "long",
                day: "numeric",
              })
            : t.report}
        </h2>
        <div className="ec-segment" role="group" aria-label={t.report}>
          {(["today", "yesterday"] as const).map((key) => (
            <button
              key={key}
              aria-pressed={yesterday === (key === "yesterday")}
              data-testid={"events-report-" + key}
              onClick={() => pick(key === "yesterday")}
            >
              {t[key]}
            </button>
          ))}
        </div>
      </div>
      {!hasReport(day) ? (
        <EmptyMessage
          icon={ChartNoAxesCombined}
          text={t.noReport}
          id="events-report-empty"
        />
      ) : (
        <>
          <div className="ec-report-bar">
            <div className="ec-between">
              <div>
                <small>{t.running}</small>
                <b>{ratio == null ? "—" : f.span(day.Running)}</b>
              </div>
              <div>
                <small>{t.observedTime}</small>
                <b>{f.span(day.Observed)}</b>
              </div>
              <strong>{pct}</strong>
            </div>
            {ratio != null && (
              <div className="ec-meter">
                <i style={{ width: ratio * 100 + "%" }} />
              </div>
            )}
            <small>{t.observed}</small>
          </div>
          <div className="ec-totals">
            <Statistic
              icon={Blocks}
              label={t.blocks}
              value={number(day.Baked)}
            />
            <Statistic
              icon={ShieldCheck}
              label={t.attested}
              value={number(day.Attested)}
            />
            <Statistic
              icon={TriangleAlert}
              label={t.missedCount}
              value={number(day.Missed)}
            />
            <Statistic icon={Coins} label={t.rewardsAmount} value={amount} />
            <Statistic
              icon={Users}
              label={t.delegates}
              value={number(day.Delegators)}
            />
            <Statistic
              icon={Users}
              label={t.joined}
              value={number(day.Joined)}
            />
          </div>
          <small>
            {t.reportHint} {t.unknownMetric}
          </small>
        </>
      )}
    </section>
  );
}

function Toggle({
  on,
  toggle,
  label,
  id,
  disabled,
}: {
  on: boolean;
  toggle: () => void;
  label: string;
  id: string;
  disabled: boolean;
}) {
  return (
    <button
      role="switch"
      aria-label={label}
      aria-checked={on}
      className="ec-toggle"
      data-testid={id}
      disabled={disabled}
      onClick={toggle}
    >
      <span />
    </button>
  );
}

const periods = ["once", "daily", "weekly", "fortnight", "monthly"] as const;
function Reminder({ center, f, busy, send }: Shared) {
  const { t } = f;
  const now = useTime();
  const [value, setValue] = useState(() => localInput(center.PayoutAt));
  const [repeat, setRepeat] = useState(center.PayoutDays);
  const stamp = reminderTime(value, repeat, now, center.PayoutAt);
  const disabled = busy || center.Problem === "storage";
  const save = (at: number, days: number) =>
    send("eventPayout", [center.Scope, at, days].join(":"));
  return (
    <section className="ec-card">
      <h2>
        <Wallet aria-hidden />
        {t.schedule}
      </h2>
      <p>{t.scheduleHint}</p>
      <label className="ec-input">
        {t.when}
        <input
          type="datetime-local"
          value={value}
          min={localInput(now + 60)}
          max={localInput(now + maxDelay)}
          data-testid="events-schedule-time"
          disabled={disabled}
          onChange={(e) => setValue(e.target.value)}
        />
      </label>
      {value && !stamp && (
        <small className="ec-invalid" role="status">
          {t.valid}
        </small>
      )}
      <label className="ec-input">
        {t.frequency}
        <select
          value={repeat}
          disabled={disabled}
          data-testid="events-schedule-days"
          onChange={(e) => setRepeat(Number(e.target.value))}
        >
          {repeatDays.map((days, i) => (
            <option key={days} value={days}>
              {t[periods[i]]}
            </option>
          ))}
        </select>
      </label>
      <div className="ec-actions">
        <button
          className="primary"
          data-testid="events-schedule-save"
          disabled={
            disabled ||
            !stamp ||
            (stamp === center.PayoutAt && repeat === center.PayoutDays)
          }
          onClick={() => {
            const when = reminderTime(
              value,
              repeat,
              Math.floor(Date.now() / 1000),
              center.PayoutAt,
            );
            if (when) save(when, repeat);
          }}
        >
          {t.save}
        </button>
        {center.PayoutAt > 0 && (
          <button
            data-testid="events-schedule-remove"
            disabled={disabled}
            onClick={() => save(0, 0)}
          >
            {t.remove}
          </button>
        )}
      </div>
    </section>
  );
}

function Preferences(p: Shared) {
  const { f, center, busy, send } = p;
  const { t } = f;
  const disabled = busy || center.Testing || center.Problem === "storage";
  const change = (key?: EventKind) =>
    key
      ? send(
          "eventToggle",
          [
            center.Scope,
            key,
            center.Enabled?.includes(key) ? "off" : "on",
          ].join(":"),
        )
      : send("eventNative", center.Scope + (center.Native ? ":off" : ":on"));
  return (
    <div className="ec-layout ec-prefs">
      <section className="ec-card ec-system">
        <div className="ec-between">
          <h2>
            <BellRing aria-hidden />
            {t.system}
          </h2>
          <Toggle
            on={center.Native}
            label={t.system}
            disabled={disabled}
            id="events-system"
            toggle={() => change()}
          />
        </div>
        <p>{t.optional}</p>
        <div className="ec-actions">
          <button
            data-testid="events-test"
            disabled={disabled || !center.Native}
            onClick={() => send("eventTest", center.Scope)}
          >
            {center.Testing ? (
              <LoaderCircle aria-hidden />
            ) : (
              <Send aria-hidden />
            )}
            {t.test}
          </button>
          {center.Tested &&
            center.Native &&
            !center.Testing &&
            !center.Problem && <small role="status">{t.sent}</small>}
        </div>
      </section>
      <section className="ec-card ec-categories">
        <h2>
          <Bell aria-hidden />
          {t.events}
        </h2>
        <p>{t.inApp}</p>
        {eventKinds.map((kind) => (
          <div className="ec-choice" key={kind}>
            <Badge kind={kind} />
            <span>{t[kind]}</span>
            <Toggle
              on={center.Enabled?.includes(kind) ?? false}
              disabled={disabled}
              label={t[kind]}
              id={"events-category-" + kind}
              toggle={() => change(kind)}
            />
          </div>
        ))}
      </section>
      <Reminder
        key={center.Scope + ":" + center.PayoutAt + ":" + center.PayoutDays}
        {...p}
      />
    </div>
  );
}

export function EventCenter({
  initialTab = "calendar",
  ...p
}: Common & { initialTab?: "inbox" | "calendar" }) {
  const [tab, setTab] = useState<Tab>(initialTab);
  const [yesterday, fromNotification] = useState(false);
  const f = format(p.s),
    { t } = f,
    center = p.s.Center;
  const props = center
    ? {
        ...p,
        center,
        f,
        switchTab: (next: Tab) => {
          fromNotification(next === "report");
          setTab(next);
        },
      }
    : null;
  return (
    <div className="ec ec-stack" data-testid="events-page">
      <div role="group" aria-label={t.title} className="ec-tabs">
        {(Object.keys(tabs) as Tab[]).map((name) => {
          const Icon = tabs[name];
          return (
            <button
              key={name}
              data-testid={"events-tab-" + name}
              aria-pressed={tab === name}
              onClick={() => {
                fromNotification(false);
                setTab(name);
              }}
            >
              <Icon aria-hidden />
              {t[name]}
              {name === "inbox" && !!center?.Unread && (
                <span className="ec-qty">{f.count(center.Unread)}</span>
              )}
            </button>
          );
        })}
      </div>
      {!!center?.Problem && (
        <div role="alert" className="ec-error">
          <TriangleAlert aria-hidden />
          {center.Problem === "storage" ? t.storage : t.failed}
        </div>
      )}
      {!props || !center ? (
        <EmptyMessage icon={LoaderCircle} text={t.loading} />
      ) : tab === "calendar" ? (
        <Calendar {...props} />
      ) : tab === "inbox" ? (
        <Inbox {...props} />
      ) : tab === "report" ? (
        <Report center={center} f={f} initialYesterday={yesterday} />
      ) : (
        <Preferences {...props} />
      )}
    </div>
  );
}
