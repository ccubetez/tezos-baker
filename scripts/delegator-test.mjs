import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/delegatorMath.ts"],
  bundle: true,
  format: "esm",
  write: false,
});
const { participantView } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);
const day = 86400,
  end = 20000 * day + 700;
const fixture = () => ({
  Samples: [
    { time: end - 60 * day, count: 1, delegated: 8, staked: 0 },
    { time: end - 7 * day + 20 * 3600, count: 2, delegated: 12, staked: 3 },
    { time: end, count: 2, delegated: 9, staked: 8 },
  ],
  Rows: [
    {
      Address: "a",
      Role: "delegate",
      Joined: end - 30 * day,
      Delegated: 5,
      Staked: 0,
      Balances: [0, 12, 5],
    },
    {
      Address: "b",
      Role: "both",
      Joined: end - day,
      Delegated: 4,
      Staked: 8,
      Balances: [0, 0, 12],
    },
    {
      Address: "c",
      Role: "staker",
      Joined: 0,
      Delegated: 0,
      Staked: 0,
      Balances: [8, 3, 0],
    },
  ],
});
test("Изменения за 7 и 60 дней считаются по UTC. Нет снимка за 30 дней", () => {
  const d = fixture(),
    week = participantView(d, 7);
  assert.deepEqual(
    week.rows.map((r) => r.change),
    [-7, 12, -3],
  );
  assert.deepEqual(
    week.rows.map((r) => r.status),
    ["active", "new", "left"],
  );
  assert.deepEqual(
    week.rows[1].history.map((p) => p.value),
    [0, 0, 12],
  );
  assert.equal(week.data.length, 2);
  assert.deepEqual(
    participantView(d, 60).rows.map((r) => r.change),
    [5, 12, -8],
  );
  assert.deepEqual(
    participantView(d, 30).rows.map((r) => r.change),
    [null, null, null],
  );
});
test("Сумма включает долги ушедшим адресам. Отсутствие журнала не равно нулю", () => {
  const d = fixture();
  assert.equal(participantView(d, 30).due, null);
  d.Payouts = { Due: null };
  assert.equal(participantView(d, 30).due, 0);
  d.Payouts.Due = [
    { Address: "a", Amount: 10 },
    { Address: "past", Amount: 25 },
  ];
  const view = participantView(d, 30);
  assert.equal(view.due, 35);
  assert.deepEqual(
    view.rows.map((r) => r.due),
    [10, 0, 0],
  );
  d.Payouts.Problem = "ledger";
  assert.equal(participantView(d, 30).rows[0].due, null);
});
test("Неполные, несогласованные и неточные суммы не используются", () => {
  for (const corrupt of [
    (d) => d.Rows[1].Balances.pop(),
    (d) => (d.Rows[0].Staked = -1),
    (d) => (d.Rows[1].Address = "a"),
    (d) => (d.Samples[1].time = end),
    (d) => (d.Samples[2].count = 3),
    (d) => (d.Samples[1].delegated = Number.MAX_SAFE_INTEGER),
    (d) =>
      (d.Payouts = {
        Due: [
          { Address: "a", Amount: Number.MAX_SAFE_INTEGER },
          { Address: "b", Amount: 1 },
        ],
      }),
  ]) {
    const d = fixture();
    corrupt(d);
    assert.equal(participantView(d, 7), null);
  }
});
