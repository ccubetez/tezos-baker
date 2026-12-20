import type { Member } from "./delegatorTypes";
import type { Batch } from "./payoutTypes";
import { parseMinimum } from "./payoutMath";

export type Tab = "all" | "delegate" | "staker" | "lefts";
export type Sort = "address" | "role" | "bal" | "change" | "due" | "status";
export type Filters = {
  status: "all" | "active" | "new";
  role: "all" | Member["role"];
  min: string;
  due: boolean;
};
export const initialFilters: Filters = {
  status: "all",
  role: "all",
  min: "",
  due: false,
};

export function counts(rows: readonly Member[]) {
  const tabs = { all: 0, delegate: 0, staker: 0, lefts: 0 };
  for (const row of rows) {
    if (row.status === "left") {
      tabs.lefts++;
      continue;
    }
    tabs.all++;
    if (row.role !== "staker") tabs.delegate++;
    if (row.role !== "delegate") tabs.staker++;
  }
  return tabs;
}

function byTab(row: Member, tab: Tab) {
  if (tab === "lefts") return row.status === "left";
  return (
    row.status !== "left" &&
    (tab === "all" || row.role === tab || row.role === "both")
  );
}

export function balance(row: Member) {
  return row.delegated + row.staked;
}

function matches(query: string) {
  const q = query.trim();
  if (!q) return () => true;
  // Полный адрес учитывает регистр. Поддерживаем и сокращённый вид из таблицы.
  if (q.length === 36 && !q.includes("…") && !q.includes("..."))
    return (a: string) => a === q;
  const parts = q
    .toLowerCase()
    .split(/…|\.\.\./, 3)
    .map((part) => part.trim());
  if (parts.length > 2) return () => false;
  if (parts.length === 2)
    return (a: string) => {
      const value = a.toLowerCase();
      return value.startsWith(parts[0]) && value.endsWith(parts[1]);
    };
  return (a: string) => a.toLowerCase().includes(parts[0]);
}

function compare(a: string | number, b: string | number) {
  return a > b ? 1 : a < b ? -1 : 0;
}

export function visibleMembers(
  rows: readonly Member[],
  tab: Tab,
  query: string,
  filters: Filters,
  sort: Sort,
  direction: 1 | -1,
) {
  const min = filters.min ? parseMinimum(filters.min) : "0";
  if (min === null) return [];
  const minimum = Number(min),
    match = matches(query);
  const items = rows.filter(
    (row) =>
      byTab(row, tab) &&
      (filters.role === "all" || row.role === filters.role) &&
      (filters.status === "all" || row.status === filters.status) &&
      (!filters.due || (row.due !== null && row.due > 0)) &&
      balance(row) >= minimum &&
      match(row.address),
  );
  const field = (r: Member) => (sort === "bal" ? balance(r) : r[sort]);
  return items.sort((a, b) => {
    const x = field(a),
      y = field(b);
    // В обоих направлениях отсутствующие значения идут после измеренных.
    const delta =
      x === null || y === null
        ? Number(x === null) - Number(y === null)
        : direction * compare(x, y);
    return delta || compare(a.address, b.address);
  });
}

// В журнале один пакет может включать долги за несколько циклов.
// Учитываем только подтверждённую сумму конкретного получателя.
export function transfersFor(batches: readonly Batch[], address: string) {
  const items = [];
  let paid = 0n;
  for (let i = batches.length - 1; i >= 0; i--) {
    const batch = batches[i];
    const line = batch.Lines.find((item) => item.Address === address);
    if (!line) continue;
    if (
      !/^[1-9]\d{0,15}$/.test(line.Amount) ||
      !Number.isSafeInteger(Number(line.Amount))
    )
      return null;
    if (batch.Status === "paid") paid += BigInt(line.Amount);
    items.push({
      id: batch.ID,
      through: batch.Cycle,
      amount: line.Amount,
      status: batch.Status,
    });
  }
  return { items, paid };
}
