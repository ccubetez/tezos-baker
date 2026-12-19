import type { State } from "./wire";

export type Reward = State["Dashboard"]["Rewards"][number];
export type Period = 7 | 30 | 60;
const components = [
  "Amount",
  "Own",
  "Edge",
  "Delegated",
  "Blocks",
  "Attestations",
  "DAL",
  "Revelations",
] as const;
const optional = ["Attested", "MissedAttestations", "Missed"] as const;
export type Amounts = Pick<Reward, (typeof components)[number]>;
type Slots = Pick<Reward, "Attested" | "MissedAttestations">;

const exact = (n: number) => Number.isSafeInteger(n) && n >= 0;

export function stakeReturn(row: Reward) {
  return row.OwnStake ? row.Own / row.OwnStake : null;
}

export function participation({ Attested, MissedAttestations }: Slots) {
  if (Attested == null || MissedAttestations == null) return null;
  const total = Attested + MissedAttestations;
  return total && exact(total) ? Attested / total : null;
}

// Совпадает с границами CSV. Два разреза одних начислений не суммируем.
// Если хотя бы одна строка неполна, скрываем только затронутый показатель.
export function earnings(rows: readonly Reward[], end: number, days: Period) {
  if (!Array.isArray(rows) || !exact(end) || end === 0 || end > 8640000000000)
    return null;
  const duration = days * 86400;
  const selected: Reward[] = [];
  const totals: Amounts & Pick<Reward, (typeof optional)[number]> = {
    Amount: 0,
    Own: 0,
    Edge: 0,
    Delegated: 0,
    Blocks: 0,
    Attestations: 0,
    DAL: 0,
    Revelations: 0,
    Attested: 0,
    MissedAttestations: 0,
    Missed: 0,
  };
  let previous = 0,
    last: Reward | undefined;
  let gap = false,
    previousGap = false,
    simple: number | null = 0;
  for (const row of rows) {
    if (
      !row ||
      !exact(row.Time) ||
      row.Time === 0 ||
      row.Time > end ||
      !exact(row.Cycle) ||
      (last && (row.Time <= last.Time || row.Cycle <= last.Cycle)) ||
      components.some((k) => !exact(row[k])) ||
      [...optional, "OwnStake" as const].some(
        (k) => row[k] != null && !exact(row[k]!),
      ) ||
      row.Own + row.Edge + row.Delegated !== row.Amount ||
      row.Blocks + row.Attestations + row.DAL + row.Revelations !== row.Amount
    )
      return null;
    const skipped = last && last.Cycle + 1 !== row.Cycle;
    last = row;
    if (row.Time <= end - duration) {
      if (row.Time > end - duration * 2) {
        if (skipped) previousGap = true;
        previous += row.Amount;
      }
      continue;
    }
    if (skipped) gap = true;
    selected.push(row);
    for (const key of components) totals[key] += row[key];
    for (const key of optional) {
      const current = totals[key],
        n = row[key];
      totals[key] =
        current == null || n == null || !exact(current + n)
          ? null
          : current + n;
    }
    const ratio = stakeReturn(row);
    simple = simple == null || ratio == null ? null : simple + ratio;
  }
  if (!exact(totals.Amount) || !exact(previous)) return null;
  const change =
    days !== 60 && selected.length && previous && !gap && !previousGap
      ? (totals.Amount - previous) / previous
      : null;
  return {
    rows: selected,
    totals,
    gap,
    change,
    average: selected.length
      ? Number(
          (BigInt(totals.Amount) + BigInt(Math.floor(selected.length / 2))) /
            BigInt(selected.length),
        )
      : null,
    ownReturn: selected.length && !gap ? simple : null,
    rate: participation(totals),
  };
}

// Переводим только при выводе. Деление большой суммы на 1e6
// в формате double может потерять последний мьютез.
export function xtzFormatter(locale: string) {
  const whole = new Intl.NumberFormat(locale);
  const decimal = (1.1).toLocaleString(locale)[1];
  return (amount: number | null) => {
    if (amount === null) return "—";
    const fraction = String(amount % 1_000_000)
      .padStart(6, "0")
      .replace(/0+$/, "");
    return (
      whole.format(Math.floor(amount / 1_000_000)) +
      (fraction ? decimal + fraction : "")
    );
  };
}
