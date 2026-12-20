import type { Directory, Member, Period, Summary } from "./delegatorTypes";

const day = 86400;
const utc = (time: number) => Math.floor(time / day);
const valid = (value: number) => Number.isSafeInteger(value) && value >= 0;
type View = { data: Summary[]; rows: Member[]; due: number | null };

// Период отсчитывается от даты последнего снимка, в тех же сутках UTC, что и CSV.
export function participantView(
  snapshot: Directory,
  days: Period,
): View | null {
  const { Samples, Rows, Payouts } = snapshot;
  if (
    !Array.isArray(Samples) ||
    !Samples.length ||
    Samples.length > 61 ||
    !Array.isArray(Rows) ||
    Rows.length > 60000
  )
    return null;
  let previous = 0;
  for (const sample of Samples) {
    if (
      !sample ||
      !valid(sample.time) ||
      sample.time > 8640000000000 ||
      utc(sample.time) <= previous ||
      !valid(sample.count) ||
      !valid(sample.delegated) ||
      !valid(sample.staked) ||
      !valid(sample.delegated + sample.staked)
    )
      return null;
    previous = utc(sample.time);
  }
  const last = Samples[Samples.length - 1],
    since = utc(last.time) - days;
  const start = Samples.findIndex((s) => utc(s.time) >= since);
  const known = utc(Samples[start].time) === since;
  const dues = new Map<string, number>();
  let due: number | null = null;
  if (Payouts && Payouts.Problem !== "ledger") {
    due = 0;
    for (const entry of Payouts.Due ?? []) {
      if (
        !valid(entry.Amount) ||
        !valid(due + entry.Amount) ||
        dues.has(entry.Address)
      )
        return null;
      dues.set(entry.Address, entry.Amount);
      due += entry.Amount;
    }
  }
  const rows: Member[] = [];
  let delegated = 0,
    staked = 0,
    count = 0;
  const seen = new Set<string>();
  for (const row of Rows) {
    const { Address, Role, Delegated, Staked, Joined, Balances } = row;
    const total = Delegated + Staked;
    if (
      !Address ||
      seen.has(Address) ||
      !valid(Joined) ||
      Joined > last.time ||
      !valid(Delegated) ||
      !valid(Staked) ||
      !valid(total) ||
      !Array.isArray(Balances) ||
      Balances.length !== Samples.length ||
      Balances[Balances.length - 1] !== total ||
      !Balances.every(valid)
    )
      return null;
    seen.add(Address);
    delegated += Delegated;
    staked += Staked;
    if (total > 0) count++;
    rows.push({
      address: Address,
      role: Role,
      status: !total
        ? "left"
        : Joined > 0 && Joined > last.time - 30 * day
          ? "new"
          : "active",
      joined: Joined,
      delegated: Delegated,
      staked: Staked,
      due: due === null ? null : (dues.get(Address) ?? 0),
      change: known ? total - Balances[start] : null,
      // История отдельного адреса нужна только при открытии его карточки.
      get history() {
        return Samples.map(({ time }, i) => ({ time, value: Balances[i] }));
      },
    });
  }
  if (
    delegated !== last.delegated ||
    staked !== last.staked ||
    count !== last.count
  )
    return null;
  return { rows, due, data: Samples.slice(start) };
}
