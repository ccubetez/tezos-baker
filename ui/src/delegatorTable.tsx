import {
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  ArrowUpDown,
  CalendarDays,
  Check,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Clock3,
  Copy,
  Download,
  Info,
  ListFilter,
  Search,
  X,
} from "lucide-react";
import { Plot, Time, Amount, Trend } from "./delegatorCharts";
import {
  balance,
  counts,
  initialFilters,
  transfersFor,
  visibleMembers,
  type Filters,
  type Tab,
  type Sort,
} from "./delegatorList";
import { delegatorLabels } from "./delegatorLocales";
import type { Member, Period } from "./delegatorTypes";
import { xtzFormatter } from "./earningsMath";
import { payoutLabels } from "./payoutLocales";
import { parseMinimum } from "./payoutMath";
import type { PayoutState } from "./payoutTypes";
import { formatXTZ } from "./policyMath";
import { desktopFormat, type Language } from "./ru";

type Props = {
  rows: readonly Member[];
  days: Period;
  lang: Language;
  net: string;
  payouts?: PayoutState;
  canExport: boolean;
  onExport: () => void;
  onPayouts: () => void;
};
type Words = ReturnType<typeof delegatorLabels>;
const pageSize = 6;

function short(address: string) {
  return address.slice(0, 8) + "…" + address.slice(-5);
}
function Avatar({ address, big = false }: { address: string; big?: boolean }) {
  const seed = [...address].reduce(
    (v, c) => (v * 33 + c.charCodeAt(0)) >>> 0,
    247,
  );
  const [col, dark, pale] = [
    ["#749eff", "#3455be", "#d5edff"],
    ["#39ceb1", "#117e88", "#c5f8ee"],
    ["#b28bff", "#7147bc", "#efe3ff"],
    ["#ffb059", "#c96b32", "#ffe6bc"],
    ["#fc89b3", "#aa415d", "#ffdae3"],
    ["#52c3fc", "#1666af", "#cff6ff"],
  ][seed % 6];
  const id = useId();
  return (
    <svg
      className={"avatar" + (big ? " big" : "")}
      aria-hidden="true"
      viewBox="0 0 36 36"
    >
      <defs>
        <linearGradient id={id} x2=".95" y2="1">
          <stop stopColor={pale} />
          <stop offset=".45" stopColor={col} />
          <stop offset="1" stopColor={dark} />
        </linearGradient>
      </defs>
      <circle cx="18" cy="18" r="18" fill={"url(#" + id + ")"} />
      <g transform={"rotate(" + (seed % 7) * 30 + " 18 18)"}>
        {Array.from({ length: 6 }, (_, i) => (
          <g key={i} transform={"rotate(" + i * 60 + " 18 18)"}>
            <path
              d="M18 18L18 1L3.28 9.5Z"
              fill={i % 3 === 0 ? dark : i % 3 === 1 ? pale : col}
              opacity=".78"
            />
            <path
              d="M18 18L18 1L10.64 13.75Z"
              fill={(seed >> i) & 1 ? pale : dark}
              opacity=".69"
            />
            <path
              d="M18 1L18 9.5L25.36 13.75Z"
              fill={i % 2 ? pale : col}
              opacity=".83"
            />
          </g>
        ))}
      </g>
    </svg>
  );
}

function Status({ status, t }: { status: Member["status"]; t: Words }) {
  return (
    <span className={"status " + status}>
      <i />
      {t[status]}
    </span>
  );
}

function Dialog({
  close,
  title,
  t,
  children,
  drawer = false,
}: {
  close: () => void;
  title: string;
  t: Words;
  children: ReactNode;
  drawer?: boolean;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      ref={ref}
      className={drawer ? "drawer" : "modal"}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      onClick={(e) => {
        if (e.target === ref.current) close();
      }}
    >
      <div className="wrapdialog">
        <div className="spread dialogtitle">
          <h2>{title}</h2>
          <button aria-label={t.close} onClick={close} className="square">
            <X />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  );
}

function FilterDialog({
  lang,
  filters,
  left,
  update,
  close,
}: {
  lang: Language;
  filters: Filters;
  left: boolean;
  update: (f: Filters) => void;
  close: () => void;
}) {
  const t = delegatorLabels(lang);
  const [draft, set] = useState(filters);
  const invalid = !!draft.min && parseMinimum(draft.min) === null;
  return (
    <Dialog title={t.filters} t={t} close={close}>
      <form
        className="contents"
        onSubmit={(e) => {
          e.preventDefault();
          if (!invalid) update(draft);
        }}
      >
        {left ? (
          <label className="fieldbox">
            {t.role}
            <select
              value={draft.role}
              onChange={(e) =>
                set({ ...draft, role: e.target.value as Filters["role"] })
              }
            >
              {(["all", "delegate", "staker", "both"] as const).map((s) => (
                <option key={s} value={s}>
                  {t[s]}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <>
            <label className="fieldbox">
              {t.status}
              <select
                value={draft.status}
                onChange={(e) =>
                  set({ ...draft, status: e.target.value as Filters["status"] })
                }
              >
                {(["all", "active", "new"] as const).map((s) => (
                  <option key={s} value={s}>
                    {t[s]}
                  </option>
                ))}
              </select>
            </label>
            <label className="fieldbox">
              {t.min}
              <input
                data-testid="delegators-filter-min"
                type="text"
                inputMode="decimal"
                autoComplete="off"
                maxLength={24}
                aria-invalid={invalid}
                placeholder="0"
                value={draft.min}
                onChange={(e) => set({ ...draft, min: e.target.value })}
              />
              {invalid && (
                <small role="alert">{payoutLabels(lang)("minError")}</small>
              )}
            </label>
          </>
        )}
        <label className="check">
          <input
            data-testid="delegators-filter-due"
            type="checkbox"
            checked={draft.due}
            onChange={(e) => set({ ...draft, due: e.target.checked })}
          />
          {t.onlyDue}
        </label>
        <p className="explainer">
          <Info />
          {t.notice}
        </p>
        <div className="spread">
          <button
            type="button"
            className="plain"
            onClick={() => update(initialFilters)}
          >
            {t.reset}
          </button>
          <button
            className="primary"
            data-testid="delegators-filter-apply"
            type="submit"
            disabled={invalid}
          >
            {t.apply}
            <Check />
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function Pages({
  lang,
  total,
  page,
  set,
}: {
  lang: Language;
  total: number;
  page: number;
  set: (p: number) => void;
}) {
  const t = delegatorLabels(lang),
    { count } = desktopFormat(lang),
    from = page * pageSize,
    end = Math.min(total, from + pageSize);
  return (
    <div className="pages">
      <span aria-live="polite">
        {total ? count(from + 1) : 0}–{count(end)} {t.of} {count(total)}
      </span>
      <button
        aria-label={t.prev}
        disabled={page === 0}
        onClick={() => set(page - 1)}
      >
        <ChevronLeft />
      </button>
      <button
        aria-label={t.next}
        disabled={end === total}
        onClick={() => set(page + 1)}
      >
        <ChevronRight />
      </button>
    </div>
  );
}

function History({
  member: p,
  lang,
  payouts,
}: {
  member: Member;
  lang: Language;
  payouts?: PayoutState;
}) {
  const t = delegatorLabels(lang),
    l = payoutLabels(lang),
    { locale, count } = desktopFormat(lang);
  const [page, setPage] = useState(0);
  const results = useMemo(
    () => transfersFor(payouts?.Batches || [], p.address),
    [payouts?.Batches, p.address],
  );
  const unavailable = !results || payouts?.Problem === "ledger";
  const showTotals = !unavailable && (p.due !== null || !!results.items.length);
  const items = unavailable ? [] : results.items;
  const current = Math.min(
    Math.max(0, Math.ceil(items.length / pageSize) - 1),
    page,
  );
  return (
    <div className="panel history" data-testid="delegators-payout-history">
      <h2>{t.payHistory}</h2>
      <small>{payouts ? t.localPayments : t.disabledLedger}</small>
      {showTotals && (
        <div className="twocol">
          <span>
            {t.paidTotal}
            <b>{formatXTZ(results.paid, locale)}</b>
          </span>
          <span>
            {t.due}
            <b>{formatXTZ(p.due === null ? null : BigInt(p.due), locale)}</b>
          </span>
        </div>
      )}
      {p.role !== "delegate" && (
        <p className="explainer">
          <Info />
          {t.protocol}
        </p>
      )}
      {p.due !== null && p.due > 0 && p.address.startsWith("KT1") && (
        <p className="explainer">
          <Info />
          {l("manualInfo")}
        </p>
      )}
      {unavailable ? (
        <p className="explainer">{l("ledger")}</p>
      ) : (
        payouts &&
        !items.length &&
        p.role !== "staker" && <p className="explainer">{t.noTransfers}</p>
      )}
      {items.slice(current * pageSize, (current + 1) * pageSize).map((item) => {
        const paid = item.status === "paid";
        const status =
          item.status === "review"
            ? "paying"
            : item.status === "draft"
              ? "batch"
              : item.status;
        return (
          <div key={item.id} className="logitem">
            <span>
              {l("through")} {count(item.through)}
            </span>
            <small className={paid ? "pos" : "amber"}>
              {paid ? <CheckCircle2 /> : <Clock3 />}
              {l(status)}
            </small>
            <b>{formatXTZ(BigInt(item.amount), locale)}</b>
          </div>
        );
      })}
      {items.length > pageSize && (
        <Pages lang={lang} total={items.length} page={current} set={setPage} />
      )}
    </div>
  );
}

function Profile({
  member,
  lang,
  days,
  net,
  payouts,
  onPayouts,
  close,
}: Omit<Props, "rows" | "onExport" | "canExport"> & {
  member: Member;
  close: () => void;
}) {
  const t = delegatorLabels(lang),
    f = desktopFormat(lang);
  const [period, choose] = useState(days),
    [feedback, set] = useState("");
  const copyRef = useRef<HTMLSpanElement>(null);
  const { address, history } = member;
  const end = history[history.length - 1]?.time;
  const samples = history.filter(
    (sample) =>
      Math.floor(sample.time / 86400) >= Math.floor(end / 86400) - period,
  );
  async function copy() {
    try {
      await navigator.clipboard.writeText(address);
      set(t.copied);
    } catch {
      if (copyRef.current)
        window.getSelection()?.selectAllChildren(copyRef.current);
      set(f.t("copyTheTextManually"));
    }
  }
  return (
    <Dialog drawer title={t.profile} close={close} t={t}>
      <div className="contents" data-testid="delegators-profile">
        <div className="identity">
          <div className="personTitle">
            <Avatar address={address} big />
            <div>
              <h3>{short(address)}</h3>
              <span>
                {net} · {t[member.role]}
              </span>
            </div>
            <Status status={member.status} t={t} />
          </div>
          <button
            className="copy"
            aria-label={t.copy}
            title={t.copy}
            onClick={copy}
          >
            <span ref={copyRef}>{address}</span>
            <Copy />
          </button>
          {feedback && <small role="status">{feedback}</small>}
          <div className="info-row">
            <CalendarDays />
            {t.joined}
            <strong>
              {member.joined > 0
                ? new Date(member.joined * 1000).toLocaleDateString(f.locale, {
                    day: "numeric",
                    month: "short",
                    year: "numeric",
                  })
                : "—"}
            </strong>
          </div>
        </div>
        <div className="panel chart mini">
          <div className="spread">
            <h2>{t.balance}</h2>
            <Time value={period} set={choose} lang={lang} />
          </div>
          <div className="amount">
            <Amount value={balance(member)} lang={lang} />
            <Trend days={period} series={samples} lang={lang} />
          </div>
          <Plot series={samples} days={period} lang={lang} mini />
          <div className="twocol">
            <span>
              {t.delegated}
              <b>{formatXTZ(BigInt(member.delegated), f.locale)}</b>
            </span>
            <span>
              {t.staked}
              <b>{formatXTZ(BigInt(member.staked), f.locale)}</b>
            </span>
          </div>
        </div>
        <History member={member} payouts={payouts} lang={lang} />
        <button
          className="primary full"
          data-testid="delegators-to-payouts"
          onClick={() => {
            close();
            onPayouts();
          }}
        >
          {t.toPayout}
          <ArrowRight />
        </button>
      </div>
    </Dialog>
  );
}

export function DelegatorTable({
  rows,
  days,
  lang,
  net,
  payouts,
  canExport,
  onExport,
  onPayouts,
}: Props) {
  const t = delegatorLabels(lang),
    { locale, count } = desktopFormat(lang),
    fmt = xtzFormatter(locale);
  const [tab, setTab] = useState<Tab>("all"),
    [query, setQuery] = useState(""),
    [page, setPage] = useState(0);
  const [sort, setSort] = useState<Sort>("bal"),
    [direction, setDirection] = useState<1 | -1>(-1);
  const [filters, setFilters] = useState(initialFilters),
    [edit, setEdit] = useState(false),
    [selected, select] = useState(""),
    [info, setInfo] = useState(false);
  const tabs = useMemo(() => counts(rows), [rows]);
  const records = useMemo(
    () => visibleMembers(rows, tab, query, filters, sort, direction),
    [rows, tab, query, filters, sort, direction],
  );
  const person = selected
    ? rows.find((row) => row.address === selected)
    : undefined;
  const hit =
    filters.role !== "all" ||
    filters.min !== "" ||
    filters.status !== "all" ||
    filters.due;
  const current = Math.min(
      Math.max(0, Math.ceil(records.length / pageSize) - 1),
      page,
    ),
    from = current * pageSize;
  function apply(value: Filters) {
    setPage(0);
    setFilters(value);
    setEdit(false);
  }
  function reset() {
    apply(initialFilters);
    setQuery("");
    setTab("all");
  }
  function switchTab(k: Tab) {
    if (k === "lefts" || tab === "lefts") apply(initialFilters);
    setPage(0);
    setTab(k);
  }
  function switchSort(k: Sort) {
    setSort(k);
    setPage(0);
    setDirection(
      sort === k
        ? direction === 1
          ? -1
          : 1
        : k === "address" || k === "role" || k === "status"
          ? 1
          : -1,
    );
  }
  function search(text: string) {
    setQuery(text);
    setPage(0);
  }
  const columns: [Sort, string][] = [
    ["address", t.address],
    ["role", t.role],
    ["bal", t.balance],
    ["change", t.change + " · " + days + " " + t.day],
    ["due", t.due],
    ["status", t.status],
  ];
  const labels: Record<Tab, string> = {
    all: t.all,
    delegate: t.title,
    staker: t.stakers,
    lefts: t.lefts,
  };
  return (
    <>
      <section
        className="panel tablebox"
        data-testid="delegators-table"
        id="participants"
        aria-label={t.persons}
      >
        <div className="toolbar">
          <div className="tabs">
            {(Object.keys(labels) as Tab[]).map((k) => (
              <button
                key={k}
                data-testid={"delegators-tab-" + k}
                aria-pressed={tab === k}
                onClick={() => switchTab(k)}
              >
                {labels[k]} <span>{count(tabs[k])}</span>
              </button>
            ))}
          </div>
          <div className="actions">
            <div className="lookup">
              <Search />
              <input
                data-testid="delegators-search"
                autoComplete="off"
                spellCheck={false}
                placeholder={t.search}
                aria-label={t.search}
                value={query}
                onChange={(e) => search(e.target.value)}
              />
              {query && (
                <button
                  className="plain"
                  aria-label={t.reset}
                  onClick={() => search("")}
                >
                  <X />
                </button>
              )}
            </div>
            <button
              data-testid="delegators-filters"
              className={"square " + (hit ? "filtered" : "")}
              title={t.filters}
              aria-label={t.filters}
              aria-haspopup="dialog"
              onClick={() => setEdit(true)}
            >
              <ListFilter />
              {hit && <i />}
            </button>
            <button
              data-testid="delegators-csv"
              title={t.exportAll}
              aria-label={t.exportAll}
              disabled={!canExport || !rows.length}
              onClick={onExport}
              className="csv"
            >
              <Download />
              CSV
            </button>
          </div>
        </div>
        {hit && (
          <button className="plain clear" onClick={() => apply(initialFilters)}>
            {t.clear}
            <X />
          </button>
        )}
        <div className="table">
          <div className="tr thead">
            {columns.map(([key, label]) => (
              <button
                key={key}
                className={key}
                aria-pressed={sort === key}
                onClick={() => switchSort(key)}
                title={t.sort + " · " + label}
              >
                {label}
                {sort === key ? (
                  direction === 1 ? (
                    <ArrowUp />
                  ) : (
                    <ArrowDown />
                  )
                ) : key === "status" || key === "role" ? null : (
                  <ArrowUpDown className="faint" />
                )}
              </button>
            ))}
            <span />
          </div>
          {records.slice(from, from + pageSize).map((r) => (
            <button
              className="tr td"
              data-testid="delegators-row"
              data-address={r.address}
              key={r.address}
              onClick={() => select(r.address)}
              aria-haspopup="dialog"
              aria-label={
                t.profile +
                " · " +
                r.address +
                " · " +
                t[r.role] +
                " · " +
                fmt(balance(r)) +
                " XTZ · " +
                t[r.status]
              }
            >
              <span className="address" title={r.address}>
                <Avatar address={r.address} />
                <span>{short(r.address)}</span>
              </span>
              <span className="role">{t[r.role]}</span>
              <span className="bal">
                {fmt(balance(r))} <small>XTZ</small>
              </span>
              <span
                className={
                  "change " +
                  (r.change === null || r.change === 0
                    ? "equal"
                    : r.change > 0
                      ? "pos"
                      : "neg")
                }
                title={r.change === null ? t.historyNote : undefined}
              >
                {r.change === null
                  ? "—"
                  : (r.change > 0 ? "+" : r.change < 0 ? "−" : "") +
                    fmt(Math.abs(r.change)) +
                    " XTZ"}
              </span>
              <span
                className="due"
                title={r.due === null ? t.disabledLedger : t.ledgerNote}
              >
                {r.due === null ? (
                  "—"
                ) : (
                  <>
                    {fmt(r.due)} <small>XTZ</small>
                  </>
                )}
              </span>
              <span className="statusbar">
                <Status status={r.status} t={t} />
              </span>
              <ChevronRight />
            </button>
          ))}
          {!records.length && (
            <div className="empty">
              <Search />
              {rows.length ? t.none : t.noMembers}
              {(query || hit || tab !== "all") && (
                <button className="link" onClick={reset}>
                  {t.clear}
                </button>
              )}
            </div>
          )}
        </div>
        <div className="tfoot">
          <button
            className="plain helper"
            aria-expanded={info}
            onClick={() => setInfo(!info)}
          >
            <Info />
            {t.info}
          </button>
          <Pages
            lang={lang}
            total={records.length}
            page={current}
            set={setPage}
          />
        </div>
        {info && (
          <p className="explainer">
            {t.notice} {t.accounting} {t.historyNote}{" "}
            {payouts ? t.ledgerNote : t.disabledLedger}
          </p>
        )}
      </section>
      {edit && (
        <FilterDialog
          lang={lang}
          filters={filters}
          left={tab === "lefts"}
          update={apply}
          close={() => setEdit(false)}
        />
      )}
      {person && (
        <Profile
          key={net + person.address}
          member={person}
          lang={lang}
          days={days}
          net={net}
          payouts={payouts}
          onPayouts={onPayouts}
          close={() => select("")}
        />
      )}
    </>
  );
}
