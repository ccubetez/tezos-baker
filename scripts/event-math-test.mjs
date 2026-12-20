import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/eventMath.ts"],
  bundle: true,
  format: "esm",
  write: false,
});
const {
  calendarItems,
  duration,
  hasReport,
  localInput,
  maxDelay,
  reminderTime,
  repeatDays,
  reportAmount,
  runningRatio,
} = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);

const now = Date.parse("2026-12-20T08:13:00Z") / 1000;
const payout = { Kind: "payout", Time: now + 60, Level: 0 };
const cycle = { Kind: "cycle", Time: now + 1000, Level: 200 };
const attest = { Kind: "attestation", Time: now + 6, Level: 101 };
const activation = { Kind: "activation", Time: now + 30, Level: 105 };
const reserve = { Kind: "reserve", Time: 0, Level: 115, Value: 1 };
const center = {
  Updated: now,
  Phase: "adoption",
  Status: "ready",
  Calendar: [cycle, payout, reserve, activation, attest],
};

test("Network rows require fresh sync. A scheduled review remains visible offline", () => {
  const offline = { items: [payout], live: false };
  assert.deepEqual(calendarItems(center, false, 100, now), offline);
  for (const Status of ["waiting", "stale", "error", "loading"])
    assert.deepEqual(
      calendarItems({ ...center, Status }, true, 100, now),
      offline,
    );
  for (const age of [-16, 61])
    assert.deepEqual(calendarItems(center, true, 100, now + age), offline);
  for (const age of [-15, 60])
    assert.equal(calendarItems(center, true, 100, now + age).live, true);
});

test("Time ordering leaves the controller's snapshot untouched and hides past duty levels", () => {
  assert.deepEqual(calendarItems(center, true, 100, now).items, [
    attest,
    activation,
    payout,
    cycle,
    reserve,
  ]);
  assert.deepEqual(calendarItems(center, true, 101, now).items, [
    activation,
    payout,
    cycle,
    reserve,
  ]);
  assert.deepEqual(calendarItems(center, true, 200, now).items, [payout]);
  assert.deepEqual(center.Calendar, [
    cycle,
    payout,
    reserve,
    activation,
    attest,
  ]);
});

test("Only the adoption phase permits an activation countdown", () => {
  for (const Phase of ["proposal", "exploration", "cooldown", "promotion", ""])
    assert.ok(
      !calendarItems({ ...center, Phase }, true, 100, now).items.includes(
        activation,
      ),
    );
});

test("A payout reminder needs a supported recurrence and a future local minute within one year", () => {
  assert.equal(localInput(0), "");
  assert.equal(localInput(NaN), "");
  assert.equal(localInput(Number.MAX_SAFE_INTEGER), "");
  const saved = now + 93;
  assert.equal(reminderTime(localInput(saved), 7, now, saved), saved);
  for (const days of repeatDays)
    assert.equal(reminderTime(localInput(now + 60), days, now), now + 60);
  assert.equal(
    reminderTime(localInput(now + maxDelay), 0, now),
    now + maxDelay,
  );
  for (const when of [
    localInput(now),
    localInput(now - 60),
    localInput(now + maxDelay + 60),
    "",
    "2027-02-29T04:30",
    "2027-01-01",
    "2027-01-01T04:00Z",
  ])
    assert.equal(reminderTime(when, 0, now), null);
  for (const days of [-1, 0.5, 2, "7", 31])
    assert.equal(reminderTime(localInput(now + 120), days, now), null);
});

test("The reminder editor rejects nonexistent local minutes on the day the clocks advance", () => {
  const old = process.env.TZ;
  try {
    process.env.TZ = "America/New_York";
    assert.equal(localInput(now), "2026-12-20T03:13");
    assert.equal(reminderTime("2027-03-14T02:30", 7, now), null);
    assert.equal(
      reminderTime("2027-03-14T03:30", 7, now),
      Date.parse("2027-03-14T07:30:00Z") / 1000,
    );
  } finally {
    if (old === undefined) delete process.env.TZ;
    else process.env.TZ = old;
  }
});

test("Daily uptime is relative to observed time. No extrapolation outside the window", () => {
  assert.equal(runningRatio(60, 0), null);
  assert.equal(runningRatio(61, 60), null);
  assert.equal(runningRatio(-1, 60), null);
  assert.equal(runningRatio(0, 600), 0);
  assert.equal(runningRatio(300, 600), 0.5);
  assert.equal(runningRatio(600, 600), 1);
});

test("A closed cycle's rewards may be available even without uptime observations", () => {
  const missing = {
    Date: "2026-12-19",
    Observed: 0,
    Baked: -1,
    Attested: -1,
    Missed: -1,
    Rewards: -1,
    Delegators: -1,
    Joined: -1,
  };
  assert.equal(hasReport(missing), false);
  assert.equal(hasReport({ ...missing, Observed: 1 }), true);
  assert.equal(hasReport({ ...missing, Rewards: 1 }), true);
  assert.equal(hasReport({ ...missing, Delegators: 0 }), true);
  assert.equal(hasReport({ ...missing, Date: "", Baked: 0 }), false);
  assert.equal(reportAmount(-1), null);
  assert.equal(reportAmount(0), "0");
  assert.equal(reportAmount(1), "0.000001");
  assert.equal(reportAmount(1250060), "1.25006");
  assert.equal(reportAmount(10000000), "10");
  assert.equal(reportAmount(Number.MAX_SAFE_INTEGER), "9007199254.740991");
  assert.equal(reportAmount(Number.MAX_SAFE_INTEGER + 1), null);
});

test("Countdown uses two units at most, including seconds for short intervals", () => {
  const units = ["d", "h", "m", "s"];
  for (const [input, text] of [
    [-1, "—"],
    [0, "0s"],
    [42, "42s"],
    [80, "1m 20s"],
    [3600, "1h"],
    [3669, "1h 1m"],
    [90061, "1d 1h"],
  ])
    assert.equal(duration(input, units), text);
});
