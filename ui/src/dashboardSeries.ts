const day = 86400;
type Reward = { Time: number; Amount: number; Cycle: number };
export type Resource = {
  Time: number;
  CPU: number;
  Used: number;
  Total: number;
};

export type ChartPoint = {
  time: number;
  value: number | null;
  memory?: number | null;
  gap?: boolean;
};

// Точки покрывают равные интервалы по времени завершения циклов.
// До вывода в XTZ суммы складываются только в целых мьютезах.
export function rewardSeries(
  samples: readonly Reward[] | null | undefined,
  end: number,
  days: 1 | 7 | 30 = 7,
) {
  if (!Array.isArray(samples) || !Number.isSafeInteger(end) || end <= 0)
    return null;
  const slots = days === 1 ? 24 : days;
  const sums = Array<number>(slots).fill(0);
  const duration = days * day;
  const start = end - duration;
  const step = duration / slots;
  let previous = 0,
    current = 0;
  const cycles = new Set<number>();
  for (const { Time, Amount, Cycle } of samples) {
    if (
      !Number.isSafeInteger(Time) ||
      !Number.isSafeInteger(Amount) ||
      !Number.isSafeInteger(Cycle) ||
      Cycle < 0 ||
      Amount < 0 ||
      Time <= 0 ||
      cycles.has(Cycle)
    )
      return null;
    cycles.add(Cycle);
    if (Time <= start - duration || Time > end) continue;
    if (Time <= start) previous += Amount;
    else {
      sums[Math.ceil((Time - start) / step) - 1] += Amount;
      current += Amount;
    }
  }
  if (!Number.isSafeInteger(previous) || !Number.isSafeInteger(current))
    return null;
  return {
    total: current / 1e6,
    change:
      previous === 0
        ? null
        : Math.round(((current - previous) / previous) * 1000) / 10 || 0,
    points: sums.map((amount, i) => ({
      time: start + (i + 1) * step,
      value: amount / 1e6,
    })),
  };
}

function sampleInterval(age: number) {
  return age < 90 ? 5 : age < 3600 ? 30 : age < 21600 ? 180 : 900;
}

// Неполные данные не превращаем в нулевую нагрузку. После сна
// отображаем разрыв линии, а в заголовке показываем только свежий замер.
export function resourceSeries(
  samples: readonly Resource[] | null | undefined,
  now: number,
  hours: 1 | 6 | 24,
) {
  const points: ChartPoint[] = [];
  let latest: Resource | undefined;
  for (const sample of samples ?? []) {
    const { Time, CPU, Used, Total } = sample;
    if (
      !Number.isSafeInteger(Time) ||
      Time > now + 5 ||
      Time < now - hours * 3600 ||
      (latest && Time <= latest.Time)
    )
      continue;
    const validMemory =
      Number.isSafeInteger(Used) &&
      Number.isSafeInteger(Total) &&
      Used >= 0 &&
      Total > 0 &&
      Used <= Total;
    points.push({
      time: Time,
      value: Number.isFinite(CPU) && CPU >= 0 && CPU <= 100 ? CPU : null,
      memory: validMemory ? (100 * Used) / Total : null,
      gap:
        latest &&
        Time - latest.Time > 2 * sampleInterval(now - latest.Time) + 15,
    });
    latest = sample;
  }
  const fresh = latest && now - latest.Time <= 20 ? latest : undefined;
  return { points, fresh };
}

// Не соединяем пропущенные участки даже при отрисовке двух рядов.
export function segments(points: ChartPoint[], series: "value" | "memory") {
  const result: { index: number; value: number }[][] = [];
  let split = true;
  points.forEach((point, index) => {
    const value = point[series];
    if (value == null) {
      split = true;
      return;
    }
    if (split || point.gap) result.push([]);
    result[result.length - 1].push({ index, value });
    split = false;
  });
  return result;
}

export function rewardStep(max: number) {
  if (max === 0) return 0.25;
  const unit = Math.pow(10, Math.floor(Math.log10(max / 4)));
  const step =
    [1, 1.5, 2, 2.5, 3, 4, 5, 7.5, 10].find((n) => n * unit >= max / 4) ?? 10;
  return (
    Math.max(
      1,
      Math.round(step * unit * 1e6),
      Math.ceil(Math.round(max * 1e6) / 4),
    ) / 1e6
  );
}
