import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/policyMath.ts"],
  write: false,
  bundle: true,
  format: "esm",
});
const {
  localRate,
  weeklyParts,
  parseEdge,
  parseLimit,
  fieldText,
  formatXTZ,
  capacity,
  target,
  policyETA,
} = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);

test("Проценты переводятся в миллиардные доли без округления", () => {
  assert.equal(parseEdge("100"), 1_000_000_000);
  assert.equal(parseEdge("10,25"), 102_500_000);
  assert.equal(parseEdge("0.0000001"), 1);
  assert.equal(parseEdge("0"), 0);
  assert.equal(parseEdge("99.9999999"), 999999999);
  for (const bad of [
    "",
    "-1",
    "1e-2",
    "1.2.3",
    "1,0.2",
    "100.0000001",
    "0.00000001",
    "1 0",
    "10%",
    "1.",
    "1,",
    "0x99",
    "9\u00a0000",
    "9007199254740992",
  ])
    assert.equal(parseEdge(bad), null, bad);
});
test("Лимит учитывает заданный сетью максимум и локаль", () => {
  for (const lang of ["en-US", "ru-RU", "es-ES", "fr-FR", "ja-JP"]) {
    for (const n of [0, 1, 1234567, 9000000])
      assert.equal(parseLimit(fieldText(n, 6, lang), 9000000), n);
    for (const n of [0, 1, 999999999, 1000000000])
      assert.equal(parseEdge(fieldText(n, 7, lang)), n);
  }
  assert.equal(parseLimit("1,1", 1100000), 1100000);
  for (const bad of ["1,100001", "9", "0,0000001", "-1", "1e0", "", "Infinity"])
    assert.equal(parseLimit(bad, 1100000), null);
});
test("Закрытие сохраняет комиссию. Открытие требует явного ввода", () => {
  const active = { Limit: 2500000, Edge: 100000000, MaxLimit: 9000000 };
  assert.deepEqual(target("1", "99", false, active), {
    Limit: 0,
    Edge: 100000000,
    valid: true,
  });
  assert.equal(target("2,5", "10", true, active).valid, false);
  const closed = { ...active, Limit: 0 };
  for (const [limit, edge] of [
    ["9", ""],
    ["", "10"],
    ["0", "10"],
    ["10", "10"],
  ])
    assert.equal(target(limit, edge, true, closed).valid, false);
  assert.equal(target("1", "0", true, closed).valid, true);
});
test("Ёмкость без потери микротезов и без вымышленных нулей", () => {
  assert.deepEqual(capacity("6000", "10000000000", 9000000), {
    max: 54000000000n,
    used: 10000000000n,
    free: 44000000000n,
    over: false,
  });
  assert.equal(capacity("0.000001", "0", 1500000).max, 1n);
  assert.equal(
    capacity("9007199254.740993", "1", 1000000).free,
    9007199254740992n,
  );
  assert.equal(capacity("1", "", 9000000).free, null);
  assert.equal(capacity("", "0", 9000000).max, null);
  assert.equal(capacity("1", "5000000", 1000000).free, 0n);
  assert.equal(capacity("1", "5000000", 1000000).over, true);
  assert.equal(
    formatXTZ(9007199254740993n, "en-US"),
    "9,007,199,254.740993 XTZ",
  );
  assert.equal(formatXTZ(0n, "ru-RU"), "0 XTZ");
  assert.equal(formatXTZ(null, "ru-RU"), "—");
});
test("Ожидающие параметры получают только оценку по свежему блоку", () => {
  const now = Date.now();
  const r = {
    level: 15000,
    cycle: 100,
    cyclePosition: 100,
    blocksPerCycle: 1000,
    blockDelay: 6,
    headTime: new Date(now - 3000).toISOString(),
  };
  assert.equal(policyETA(r, 101, now), 5397);
  assert.equal(policyETA(r, 102, now + 1000), 11396);
  for (const change of [
    { cyclePosition: 1000 },
    { cyclePosition: -1 },
    { blockDelay: 0 },
    { headTime: "" },
  ])
    assert.equal(policyETA({ ...r, ...change }, 101, now), null);
  assert.equal(policyETA(r, 100, now), null);
  assert.equal(policyETA(r, 102, now + 61000), null);
  assert.equal(policyETA({ ...r, cyclePosition: 999 }, 101, now + 5000), null);
});

test("Локальная ставка отделяет отсутствие значения от 0% и не округляет ввод", () => {
  for (const bad of ["", "  ", "-1", "5.000", "1e0", "5%", "100.01", "12,3.2"])
    assert.equal(localRate(bad), null);
  for (const [input, expected] of [
    ["0", "0"],
    ["5,25", "5.25"],
    ["05.70", "5.7"],
    ["100.00", "100"],
  ])
    assert.equal(localRate(input), expected);
});

test("Разбивка за неделю проверяет сумму по каждому циклу и не включает лишние дни", () => {
  const end = 2000000;
  const row = { Time: end, Amount: 6, Own: 1, Edge: 2, Delegated: 3 };
  assert.deepEqual(
    weeklyParts(
      [
        row,
        { ...row, Time: end - 604799 },
        { ...row, Time: end - 604800 },
        { ...row, Time: end + 1 },
      ],
      end,
    ),
    { own: 2n, edge: 4n, gross: 6n },
  );
  for (const change of [
    { Amount: 5 },
    { Own: undefined },
    { Edge: -1, Delegated: 6 },
  ])
    assert.equal(weeklyParts([{ ...row, ...change }], end), null);
});
