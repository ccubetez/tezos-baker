import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/delegatorList.ts"],
  bundle: true,
  format: "esm",
  write: false,
});
const { counts, initialFilters, visibleMembers, transfersFor } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);

const first = "tz1PNv89mrNEwFfiUC2kfBNPqw3UmsgstcEX";
const second = "tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY";
const rows = Object.freeze([
  {
    address: first,
    role: "both",
    status: "new",
    delegated: 500000,
    staked: 500001,
    change: 1,
    due: 3,
  },
  {
    address: second,
    role: "staker",
    status: "active",
    delegated: 0,
    staked: 1000000,
    change: null,
    due: null,
  },
  {
    address: "old",
    role: "delegate",
    status: "left",
    delegated: 0,
    staked: 0,
    change: -20,
    due: 4,
  },
  {
    address: "other",
    role: "delegate",
    status: "active",
    delegated: 9,
    staked: 0,
    change: -4,
    due: 0,
  },
]);
const list = ({
  tab = "all",
  query = "",
  filters = {},
  sort = "bal",
  direction = -1,
} = {}) =>
  visibleMembers(
    rows,
    tab,
    query,
    { ...initialFilters, ...filters },
    sort,
    direction,
  ).map((row) => row.address);
test("Адрес с двумя ролями входит в оба раздела, но учитывается один раз в общей сумме", () => {
  assert.deepEqual(counts(rows), { all: 3, delegate: 2, staker: 2, lefts: 1 });
  assert.deepEqual(list(), [first, second, "other"]);
  assert.deepEqual(list({ tab: "delegate" }), [first, "other"]);
  assert.deepEqual(list({ tab: "staker" }), [first, second]);
  assert.deepEqual(list({ tab: "lefts" }), ["old"]);
  assert.deepEqual(list({ tab: "lefts", filters: { role: "staker" } }), []);
});
test("Поиск по сокращённому и полному адресу", () => {
  assert.deepEqual(list({ query: "PNv89" }), [first]);
  assert.deepEqual(list({ query: "tz1PNv89…stcEX" }), [first]);
  assert.deepEqual(list({ query: "tz1PN...PvEY" }), []);
  assert.deepEqual(list({ query: first }), [first]);
  assert.deepEqual(list({ query: first.toLowerCase() }), []);
});
test("Фильтры учитывают мьютезы и начисления, неизвестное изменение идёт последним", () => {
  assert.deepEqual(list({ filters: { min: "1,000001" } }), [first]);
  assert.deepEqual(list({ filters: { min: "1.0000001" } }), []);
  assert.deepEqual(list({ filters: { status: "new" } }), [first]);
  assert.deepEqual(list({ filters: { due: true } }), [first]);
  for (const sort of ["due", "change"]) {
    assert.deepEqual(list({ sort }), [first, "other", second]);
    assert.deepEqual(list({ sort, direction: 1 }), ["other", first, second]);
  }
});
test("В сумму выплаченного попадают только подтверждённые переводы конкретному адресу", () => {
  const batches = [
    "paid",
    "review",
    "unknown",
    "submitted",
    "failed",
    "rejected",
    "dismissed",
    "paid",
  ].map((Status, i) => ({
    ID: String(i),
    Status,
    Cycle: 50 + i,
    Lines: [
      { Address: first, Amount: "9007199254740991" },
      { Address: second, Amount: "4" },
    ],
  }));
  const r = transfersFor(batches, first);
  assert.equal(r.paid, 18014398509481982n);
  assert.equal(r.items.length, batches.length);
  assert.equal(r.items[0].through, 57);
  assert.equal(transfersFor(batches, second).paid, 8n);
  assert.equal(transfersFor(batches, "missing").items.length, 0);
  batches[1].Lines[0].Amount = "1.25";
  assert.equal(transfersFor(batches, first), null);
});
