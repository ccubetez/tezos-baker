import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/earningsMath.ts"],
  write: false,
  bundle: true,
  format: "esm",
});
const { earnings, participation, stakeReturn, xtzFormatter } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);

const end = 1800000000;
const day = 86400;
const max = Number.MAX_SAFE_INTEGER;
const row = (cycle, age, amount, fields = {}) => ({
  Cycle: cycle,
  Time: end - age,
  Amount: amount,
  Own: amount,
  Edge: 0,
  Delegated: 0,
  Blocks: amount,
  Attestations: 0,
  DAL: 0,
  Revelations: 0,
  OwnStake: 10000,
  Attested: 0,
  MissedAttestations: 0,
  Missed: 0,
  ...fields,
});

test("Граница периодов входит только в предыдущий период", () => {
  for (const days of [7, 30, 60]) {
    const span = days * day;
    const samples = [
      row(0, span * 2, 200),
      row(1, span * 2 - 1, 150),
      row(2, span, 50),
      row(3, span - 1, 149),
      row(4, 0, 1),
    ];
    const s = earnings(samples, end, days);
    assert.deepEqual(s.rows, samples.slice(-2));
    assert.equal(s.totals.Amount, 150);
    assert.equal(s.average, 75);
    assert.equal(s.change, days === 60 ? null : -0.25);
    assert.equal(s.gap, false);
  }
});

test("Исторический стейк берётся за каждый цикл, а участие считается по сумме слотов", () => {
  const first = row(10, day, 100, {
    OwnStake: 1000,
    Own: 10,
    Edge: 20,
    Delegated: 70,
    Blocks: 55,
    Attestations: 35,
    DAL: 8,
    Revelations: 2,
    Attested: 3,
    MissedAttestations: 1,
    Missed: 400,
  });
  const last = row(11, 0, 51, {
    OwnStake: 2000,
    Own: 40,
    Edge: 2,
    Delegated: 9,
    Blocks: 30,
    Attestations: 15,
    DAL: 6,
    Attested: 1,
    MissedAttestations: 0,
    Missed: 100,
  });
  const s = earnings([first, last], end, 30);
  assert.equal(stakeReturn(first), 0.01);
  assert.equal(stakeReturn(last), 0.02);
  assert.equal(s.ownReturn, 0.03);
  assert.equal(s.average, 76);
  assert.equal(s.rate, 4 / 5);
  // Доли и источники разбивают одну сумму. Упущенные награды учитываются отдельно.
  assert.deepEqual(s.totals, {
    Amount: 151,
    Own: 50,
    Edge: 22,
    Delegated: 79,
    Blocks: 85,
    Attestations: 50,
    DAL: 14,
    Revelations: 2,
    Attested: 4,
    MissedAttestations: 1,
    Missed: 500,
  });
});

test("Пустая история, нулевые начисления и отсутствие заданий различаются", () => {
  const prior = row(1, day * 7, 100);
  const empty = earnings([prior], end, 7);
  assert.deepEqual(empty.rows, []);
  for (const key of ["average", "ownReturn", "rate", "change"])
    assert.equal(empty[key], null);
  const zero = earnings([prior, row(2, 0, 0)], end, 7);
  assert.equal(zero.average, 0);
  assert.equal(zero.ownReturn, 0);
  assert.equal(zero.rate, null);
  assert.equal(zero.change, -1);
  assert.equal(zero.totals.Missed, 0);
  assert.equal(participation({ Attested: 0, MissedAttestations: 1 }), 0);
  assert.equal(
    earnings([row(1, day * 7, 0), row(2, 0, 10)], end, 7).change,
    null,
  );
});

test("Неизвестные значения скрывают только затронутые показатели", () => {
  const first = row(1, day, 50, { Attested: 2, Missed: 7 });
  for (const missing of [null, undefined]) {
    for (const key of [
      "Attested",
      "MissedAttestations",
      "OwnStake",
      "Missed",
    ]) {
      const last = row(2, 0, 50, { [key]: missing });
      const s = earnings([first, last], end, 7);
      assert.equal(s.totals.Amount, 100);
      assert.equal(s.totals.Missed, key === "Missed" ? null : 7);
      assert.equal(s.ownReturn, key === "OwnStake" ? null : 0.01);
      assert.equal(
        s.rate,
        ["Attested", "MissedAttestations"].includes(key) ? null : 1,
      );
    }
  }
  assert.equal(
    earnings([first, row(2, 0, 50, { OwnStake: 0 })], end, 7).ownReturn,
    null,
  );
});

test("Пропуск цикла в любом из сравниваемых периодов скрывает динамику", () => {
  const old = row(1, day * 8, 100);
  const prior = row(2, day * 7, 100);
  const first = row(3, day, 300);
  const last = row(5, 0, 150);
  const s = earnings([prior, first, last], end, 7);
  assert.equal(s.gap, true);
  assert.equal(s.ownReturn, null);
  assert.equal(s.change, null);
  assert.equal(s.totals.Amount, 450);
  const olderGap = earnings(
    [old, row(3, day * 7, 100), row(4, 0, 300)],
    end,
    7,
  );
  assert.equal(olderGap.change, null);
  assert.equal(olderGap.gap, false);
  assert.equal(olderGap.ownReturn, 0.03);
  assert.equal(earnings([old, prior, first], end, 7).change, 0.5);
});

test("Точность до мьютеза сохраняется при делении и форматировании", () => {
  const en = xtzFormatter("en-US");
  assert.equal(en(null), "—");
  assert.equal(en(0), "0");
  assert.equal(en(1), "0.000001");
  assert.equal(en(1_200_000), "1.2");
  assert.equal(en(max), "9,007,199,254.740991");
  assert.equal(xtzFormatter("ru-RU")(1_000_001), "1,000001");
  const s = earnings([row(1, 2, max - 2), row(2, 1, 1), row(3, 0, 1)], end, 7);
  assert.equal(s.totals.Amount, max);
  assert.equal(s.average, 3_002_399_751_580_330);
  assert.equal(earnings([row(1, day, max), row(2, 0, 1)], end, 7), null);
  assert.equal(participation({ Attested: max, MissedAttestations: 1 }), null);
});

test("Отбрасываем повреждённые строки, неверные суммы и дубли", () => {
  const good = row(1, day, 10);
  for (const invalid of [0, -1, NaN, Infinity, max])
    assert.equal(earnings([good], invalid, 7), null);
  for (const bad of [
    null,
    undefined,
    [null],
    [good, good],
    [row(2, 0, 1), good],
  ])
    assert.equal(earnings(bad, end, 7), null);
  for (const fields of [
    { Cycle: 1 },
    { Cycle: -1 },
    { Time: 0 },
    { Time: end + 1 },
    { Time: good.Time },
    { Edge: -1, Delegated: 1 },
    { Own: 0 },
    { Blocks: 0 },
    { DAL: undefined },
    { Attestations: null },
    { Revelations: 0.1 },
    { Missed: max + 1 },
    { OwnStake: -1 },
    { Attested: NaN },
    { MissedAttestations: 0.5 },
  ]) {
    assert.equal(earnings([good, row(2, 0, 1, fields)], end, 7), null);
  }
});
