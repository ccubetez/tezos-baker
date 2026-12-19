import type { Report } from "./wire";
import { fresh } from "./wizardFlow";

// Лимит измеряется в миллионных долях, комиссия в миллиардных
// долях наград. В процентах у комиссии остаётся семь знаков.
const million = 1_000_000n;
export const maxEdge = 1_000_000_000;
const maxInt32 = 2_147_483_647;
function units(text: string, places: number) {
  const match = /^([0-9]{1,19})(?:[.,]([0-9]+))?$/.exec(text.trim());
  if (!match || (match[2]?.length || 0) > places) return null;
  return BigInt(match[1] + (match[2] || "").padEnd(places, "0"));
}
function bounded(text: string, places: number, max: number) {
  const value = units(text, places);
  return value !== null &&
    Number.isSafeInteger(max) &&
    max >= 0 &&
    value <= BigInt(max)
    ? Number(value)
    : null;
}
export function parseEdge(percent: string) {
  return bounded(percent, 7, maxEdge);
}
export function parseLimit(multiplier: string, max: number) {
  return bounded(multiplier, 6, max);
}
export function fieldText(n: number, places: number, locale: string) {
  return (n / 10 ** places).toLocaleString(locale, {
    useGrouping: false,
    maximumFractionDigits: places,
  });
}
export function formatXTZ(raw: bigint | null, locale: string) {
  if (raw === null) return "—";
  const fraction = (raw % million)
    .toString()
    .padStart(6, "0")
    .replace(/0+$/, "");
  return (
    (raw / million).toLocaleString(locale) +
    (fraction ? (1.1).toLocaleString(locale)[1] + fraction : "") +
    " XTZ"
  );
}
export function capacity(own: string, external: string, limit: number | null) {
  const stake = units(own, 6);
  const used = /^\d{1,19}$/.test(external) ? BigInt(external) : null;
  const max =
    limit === null ||
    !Number.isSafeInteger(limit) ||
    limit < 0 ||
    limit > maxInt32 ||
    stake === null
      ? null
      : (stake * BigInt(limit)) / million;
  const free =
    max === null || used === null ? null : max > used ? max - used : 0n;
  return { max, used, free, over: max !== null && used !== null && used > max };
}
type Clock = Pick<
  Report,
  | "cycle"
  | "cyclePosition"
  | "blocksPerCycle"
  | "blockDelay"
  | "headTime"
  | "level"
>;
// Опорная точка — начало текущего цикла. Отсчёт ничего не активирует.
export function policyETA(r: Clock, cycle: number, now: number) {
  if (
    !fresh(r.headTime, now) ||
    ![
      cycle,
      r.cycle,
      r.level,
      r.cyclePosition,
      r.blocksPerCycle,
      r.blockDelay,
    ].every(Number.isSafeInteger) ||
    r.cycle < 0 ||
    cycle <= r.cycle ||
    r.cyclePosition < 0 ||
    r.cyclePosition >= r.blocksPerCycle ||
    r.level <= r.cyclePosition ||
    r.blockDelay <= 0
  )
    return null;
  const blocks = (cycle - r.cycle) * r.blocksPerCycle - r.cyclePosition;
  if (!Number.isSafeInteger(blocks) || blocks + r.level > maxInt32) return null;
  const seconds =
    Math.ceil((Date.parse(r.headTime) - now) / 1000) + blocks * r.blockDelay;
  return Number.isSafeInteger(seconds) && seconds > 0 ? seconds : null;
}
export function target(
  limit: string,
  edge: string,
  open: boolean,
  previous: { Limit: number; Edge: number; MaxLimit: number },
) {
  const Limit = open ? parseLimit(limit, previous.MaxLimit) : 0;
  const Edge = open ? parseEdge(edge) : previous.Edge;
  const changed = Limit !== previous.Limit || Edge !== previous.Edge;
  return {
    Limit,
    Edge,
    valid: changed && Limit !== null && Edge !== null && (!open || Limit > 0),
  };
}

// Ставка для локального профиля. Пустое значение отличается от явных 0%.
export function localRate(text: string) {
  const value = bounded(text, 2, 10000);
  return value === null ? null : fieldText(value, 2, "en-US");
}

type RewardPart = {
  Time: number;
  Amount: number;
  Own: number;
  Edge: number;
  Delegated: number;
};
export function weeklyParts(samples: readonly RewardPart[], end: number) {
  let own = 0n,
    edge = 0n,
    gross = 0n;
  if (!Number.isSafeInteger(end) || end <= 0 || !Array.isArray(samples))
    return null;
  for (const s of samples) {
    if (s.Time <= end - 7 * 86400 || s.Time > end) continue;
    if (
      ![s.Time, s.Amount, s.Own, s.Edge, s.Delegated].every(
        (n) => Number.isSafeInteger(n) && n >= 0,
      ) ||
      s.Own + s.Edge + s.Delegated !== s.Amount
    )
      return null;
    own += BigInt(s.Own);
    edge += BigInt(s.Edge);
    gross += BigInt(s.Delegated);
  }
  return { own, edge, gross };
}
