import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/dashboardSeries.ts"],
  write: false,
  bundle: true,
  format: "esm",
});
const { rewardStep, rewardSeries, resourceSeries, segments } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);
const end = 1800000000;
const day = 86400;
const reward = (difference, Amount, Cycle) => ({
  Time: end - difference,
  Amount,
  Cycle,
});
test("Награды учитываются по завершённым циклам, без повторного подсчёта на границе", () => {
  for (const period of [1, 7, 30]) {
    const duration = day * period;
    const s = rewardSeries(
      [
        reward(2 * duration, 2000000, 1),
        reward(2 * duration - 1, 1000000, 2),
        reward(duration, 1000000, 3),
        reward(duration - 1, 1499999, 4),
        reward(0, 1, 5),
        reward(-1, 2000000, 6),
      ],
      end,
      period,
    );
    assert.equal(s.total, 1.5);
    assert.equal(s.change, -25);
    assert.equal(s.points.length, period === 1 ? 24 : period);
    assert.equal(s.points[0].value, 1.499999);
    assert.equal(s.points.at(-1).time, end);
    assert.equal(s.points.at(-1).value, 0.000001);
  }
});
test("Отсутствие выборки и нулевой предыдущий период различаются", () => {
  assert.equal(rewardSeries(undefined, end), null);
  assert.equal(rewardSeries(null, end), null);
  assert.equal(rewardSeries([], 0), null);
  assert.equal(rewardSeries([reward(1, 1, 1), reward(1, 1, 1)], end), null);
  assert.equal(rewardSeries([reward(1, -1, 1)], end), null);
  assert.equal(rewardSeries([reward(1, 1, 1)], end).change, null);
  assert.equal(rewardSeries([], end).total, 0);
});
test("Не рисуем ложных нулей и не соединяем пропуски в истории нагрузки", () => {
  const sample = (age, CPU, Used) => ({
    Time: end - age,
    CPU,
    Used,
    Total: 1000,
  });
  const data = [
    sample(3700, 1, 0),
    sample(140, 12, 100),
    sample(110, 0, 500),
    sample(15, -1, 550),
    sample(10, 30, -1),
    sample(5, 16, 700),
  ];
  const { points, fresh } = resourceSeries(data, end, 1);
  assert.equal(points.length, 5);
  assert.equal(fresh.CPU, 16);
  assert.equal(points[1].value, 0);
  assert.equal(points[1].memory, 50);
  assert.equal(points[2].gap, true);
  assert.equal(points[2].value, null);
  assert.equal(points[3].memory, null);
  assert.deepEqual(
    segments(points, "value").map((a) => a.length),
    [2, 2],
  );
  assert.deepEqual(
    segments(points, "memory").map((a) => a.length),
    [2, 1, 1],
  );
  assert.equal(resourceSeries(data, end + 60, 6).fresh, undefined);
  assert.equal(resourceSeries(data, end, 6).points.length, 6);
});
test("Суммируем награды нескольких циклов до округления и не показываем отрицательный ноль", () => {
  const result = rewardSeries(
    [reward(7 * day, 1_000_000, 1), reward(day, 1, 2), reward(day, 999_998, 3)],
    end,
  );
  assert.equal(result.total, 0.999999);
  assert.equal(result.points[5].value, result.total);
  assert.equal(result.points[6].value, 0);
  assert.equal(result.change, 0);
});

test("Деления оси округлены до целых мьютезов", () => {
  assert.equal(rewardStep(0.44), 0.15);
  assert.equal(rewardStep(0.000001), 0.000001);
  assert.equal(rewardStep(0.000005), 0.000002);
  assert.equal(rewardStep(1.7), 0.5);
});
