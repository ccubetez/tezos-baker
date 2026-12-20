import type { CalendarItem, DayReport, EventState } from "./eventTypes";

export const repeatDays = [0, 1, 7, 14, 30] as const;
export const maxDelay = 366 * 86400;
const positive = (n: number) => Number.isSafeInteger(n) && n > 0;
const validTime = (n: number) => positive(n) && n <= 253402300799;

// При устаревшем снимке оставляем только локальное напоминание о выплатах.
export function calendarItems(
  center: EventState,
  synced: boolean,
  level: number,
  now: number,
) {
  const age = now - center.Updated;
  const live =
    synced &&
    center.Status === "ready" &&
    validTime(center.Updated) &&
    age >= -15 &&
    age <= 60;
  const items: CalendarItem[] = (center.Calendar ?? []).filter((item) => {
    if (item.Kind === "payout") return validTime(item.Time);
    if (!live || (item.Level > 0 && item.Level <= level)) return false;
    if (item.Kind === "activation" && center.Phase !== "adoption") return false;
    return validTime(item.Time) || (item.Time === 0 && positive(item.Level));
  });
  items.sort(
    (a, b) => (a.Time || Infinity) - (b.Time || Infinity) || a.Level - b.Level,
  );
  return { items, live };
}

// datetime-local относится к часовому поясу машины, а контроллер ждёт Unix.
export function localInput(stamp: number) {
  if (!validTime(stamp)) return "";
  const date = new Date(stamp * 1000);
  return new Date(+date - date.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
export function reminderTime(
  value: string,
  days: number,
  now: number,
  saved = 0,
) {
  if (
    !repeatDays.some((n) => n === days) ||
    !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)
  )
    return null;
  // Смена повтора сохраняет секунды и часовой пояс исходной отметки.
  const stamp =
    value === localInput(saved) ? saved : new Date(value).getTime() / 1000;
  // Отсекаем также несуществующие минуты в день перехода на летнее время.
  return stamp > now && stamp <= now + maxDelay && localInput(stamp) === value
    ? stamp
    : null;
}

// Награды за вчера могут поступить с историей циклов уже после перерыва.
export function hasReport(day?: DayReport) {
  return (
    !!day?.Date &&
    (day.Observed > 0 ||
      [
        day.Baked,
        day.Attested,
        day.Missed,
        day.Rewards,
        day.Delegators,
        day.Joined,
      ].some((value) => Number.isSafeInteger(value) && value >= 0))
  );
}

export function reportAmount(mutez: number) {
  if (!Number.isSafeInteger(mutez) || mutez < 0) return null;
  const digits = String(mutez).padStart(7, "0");
  const fraction = digits.slice(-6).replace(/0+$/, "");
  return digits.slice(0, -6) + (fraction ? "." + fraction : "");
}

export function runningRatio(running: number, observed: number) {
  return Number.isSafeInteger(running) &&
    running >= 0 &&
    positive(observed) &&
    running <= observed
    ? running / observed
    : null;
}

export function duration(
  seconds: number,
  units: readonly [string, string, string, string],
) {
  if (!Number.isSafeInteger(seconds) || seconds < 0) return "—";
  const parts: string[] = [];
  const showSeconds = seconds < 3600;
  for (const [i, step] of [86400, 3600, 60, 1].entries()) {
    const amount = Math.floor(seconds / step);
    if (amount || (step === 1 && !parts.length)) parts.push(amount + units[i]);
    if (parts.length === 2 || (step === 60 && !showSeconds)) break;
    seconds %= step;
  }
  return parts.join(" ");
}
