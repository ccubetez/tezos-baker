import { useState } from "react";
import { ChevronLeft, ChevronRight, Download, Search } from "lucide-react";
import { BatchLines } from "./PayoutBatch";
import { payoutFormat, type PayoutProps } from "./payoutFormat";
import type { Batch, TableView } from "./payoutTypes";

function ListItem({ batch, s }: { batch: Batch; s: PayoutProps["s"] }) {
  const { l, locale, count, xtz } = payoutFormat(s.Language);
  const status =
    batch.Status === "review"
      ? l("paying")
      : batch.Status === "draft"
        ? l("batch")
        : l(batch.Status);
  return (
    <details className="po-entry">
      <summary>
        <div>
          <b>{xtz(batch.Total)}</b>
          <small>{new Date(batch.Created * 1000).toLocaleString(locale)}</small>
        </div>
        <div>
          {l("through")} {count(batch.Cycle)}
          <small>
            {l("recipients")} · {count(batch.Lines.length)}
          </small>
        </div>
        <span
          className={"tag " + (batch.Status === "paid" ? "ready" : "waiting")}
        >
          {status}
        </span>
        <ChevronRight />
      </summary>
      {batch.Hash && <code>{batch.Hash}</code>}
      <BatchLines batch={batch} lang={s.Language} />
    </details>
  );
}
const pagesize = 12;
export function PayoutTables({ s, p, send, busy }: PayoutProps) {
  const { l, xtz, count, rate } = payoutFormat(s.Language);
  const [view, setView] = useState<TableView>("split");
  const [cycle, setCycle] = useState<number | null>(null);
  const [page, setPage] = useState(0);
  const [query, filter] = useState("");
  const [saved, note] = useState("");
  const cycles = p.Cycles || [],
    history = p.Batches || [],
    debts = p.Due || [];
  const split =
    cycles.find((x) => x.Cycle === cycle) || cycles[cycles.length - 1];
  const reset = () => {
    setPage(0);
    filter("");
    note("");
  };
  const matches = (a: { Address: string }) =>
    a.Address.toLowerCase().includes(query.trim().toLowerCase());
  const records = split?.Rows || [];
  const rows = view === "split" ? records.filter(matches) : [];
  const due = view === "due" ? debts.filter(matches) : [];
  const full =
    view === "split"
      ? records.length
      : view === "due"
        ? debts.length
        : history.length;
  const items =
    rows.length + due.length + (view === "history" ? history.length : 0);
  const pages = Math.ceil(items / pagesize);
  const current = Math.max(0, Math.min(pages - 1, page));
  const start = current * pagesize;
  const end = start + pagesize;
  const exportID = [
    s.Config.Network,
    s.Config.Address,
    view,
    view === "split" ? split?.Cycle : 0,
  ].join(":");
  const col = [l("recipient"), l("delegated"), l("gross"), l("fee"), l("net")];
  const cols = view === "split" ? col : [l("recipient"), l("amount"), l("due")];
  const pending = new Set(p.Pending?.Lines.map((x) => x.Address));
  const next = new Set(p.Next?.Lines.map((x) => x.Address));
  const manual =
    view === "split"
      ? records.some((x) => x.Manual)
      : view === "due" && debts.some((x) => x.Manual);
  return (
    <section className="panel po-table">
      <div className="line">
        <div className="po-tabs">
          {(["split", "due", "history"] as const).map((name) => (
            <button
              key={name}
              data-testid={"payout-" + name}
              aria-pressed={name === view}
              onClick={() => {
                setView(name);
                reset();
              }}
            >
              {l(name)}
            </button>
          ))}
        </div>
        <div className="po-controls">
          {view === "split" && split && (
            <select
              aria-label={l("cycle")}
              data-testid="payout-cycle"
              value={split.Cycle}
              onChange={(e) => {
                setCycle(Number(e.target.value));
                reset();
              }}
            >
              {cycles
                .slice()
                .reverse()
                .map(({ Cycle }) => (
                  <option value={Cycle} key={Cycle}>
                    {l("cycle")} {Cycle}
                  </option>
                ))}
            </select>
          )}
          <button
            data-testid="payout-csv"
            disabled={busy || !full}
            title={l("csv")}
            aria-label={l("csv")}
            onClick={async () => {
              note("");
              if (await send("payoutCSV", exportID)) note(exportID);
            }}
          >
            <Download /> CSV
          </button>
        </div>
      </div>
      {saved === exportID && <small role="status">{l("saved")}</small>}
      {view === "split" && split && (
        <dl className="po-values">
          <div>
            <dt>{l("pool")}</dt>
            <dd>{xtz(split.Pool)}</dd>
          </div>
          <div>
            <dt>{l("own")}</dt>
            <dd>{xtz(split.Own)}</dd>
          </div>
          <div>
            <dt>
              {l("fee")} · {rate(split.FeeBPS)}
            </dt>
            <dd>{xtz(split.Fee)}</dd>
          </div>
          <div>
            <dt>{l("net")}</dt>
            <dd>{xtz(split.Net)}</dd>
          </div>
        </dl>
      )}
      {view === "due" && <p>{l("minHint")}</p>}
      {view !== "history" && full > pagesize && (
        <label className="po-search">
          <Search />
          <input
            type="text"
            aria-label={l("search")}
            placeholder={l("search")}
            autoComplete="off"
            spellCheck={false}
            value={query}
            onChange={(e) => {
              filter(e.target.value);
              setPage(0);
            }}
          />
        </label>
      )}
      {!items ? (
        <p>
          {full
            ? l("noResult")
            : view === "split"
              ? l("emptyCycle")
              : view === "due"
                ? l("noDue")
                : l("noHistory")}
        </p>
      ) : view === "history" ? (
        history
          .slice(Math.max(0, history.length - end), history.length - start)
          .reverse()
          .map((batch) => <ListItem key={batch.ID} batch={batch} s={s} />)
      ) : (
        <table>
          <thead>
            <tr>
              {cols.map((c) => (
                <th key={c} scope="col">
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.slice(start, end).map((row) => (
              <tr key={row.Address}>
                <th scope="row">
                  <code>{row.Address}</code>
                  {row.Manual && <small>{l("manual")}</small>}
                </th>
                {[row.Delegated, row.Gross, row.Fee, row.Net].map((n, i) => (
                  <td key={i} data-label={col[i + 1]}>
                    {xtz(n)}
                  </td>
                ))}
              </tr>
            ))}
            {due.slice(start, end).map((d) => (
              <tr key={d.Address}>
                <th scope="row">
                  <code>{d.Address}</code>
                </th>
                <td data-label={cols[1]}>{xtz(d.Amount)}</td>
                <td data-label={cols[2]}>
                  {d.Manual
                    ? l("manual")
                    : pending.has(d.Address)
                      ? l("paying")
                      : next.has(d.Address)
                        ? l("batch")
                        : l("later")}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {pages > 1 && (
        <div className="line po-nav">
          <small>
            {count(items)} · {current + 1} / {pages}
          </small>
          <div className="po-controls">
            <button
              disabled={current === 0}
              aria-label={l("prev")}
              onClick={() => setPage(current - 1)}
            >
              <ChevronLeft />
            </button>
            <button
              disabled={current === pages - 1}
              aria-label={l("next")}
              onClick={() => setPage(current + 1)}
            >
              <ChevronRight />
            </button>
          </div>
        </div>
      )}
      {manual && <small>{l("manualInfo")}</small>}
    </section>
  );
}
