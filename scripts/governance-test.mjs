import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/governanceMath.ts"],
  bundle: true,
  format: "esm",
  write: false,
});
const { phases, power, threshold, results, progress, timeLeft, voteIntent } =
  await import(
    "data:text/javascript;base64," +
      Buffer.from(outputFiles[0].contents).toString("base64")
  );

const now = Date.parse("2026-12-20T08:13:46Z");
const profile = {
  network: "shadownet",
  address: "tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M",
  protocol: "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy",
  synced: true,
  watch: false,
};
const proposal = "PtHEaG2dGsvnusvLntRkyqELG7GgrecvAoAcaQn6GV7TLcd9njk";
const other = "PsRCg2PuNp2J6yAmLGU9ypNk3kqEPArtZAd21LbvWemap6pGTfH";
const data = {
  Phase: "exploration",
  Model: "full",
  Period: 42,
  Power: "123456",
  Address: profile.address,
  Protocol: profile.protocol,
  HeadTime: new Date(now).toISOString(),
  Remaining: 41,
  BlockDelay: 6,
  Proposal: proposal,
  Ballot: "",
};
const status = { Data: data, Status: "ready", CanVote: true };
const choice = {
  Period: 42,
  Phase: "exploration",
  Proposal: proposal,
  Choice: "nay",
};

test("Full and compact models have different steps. Unknown models never imply future periods", () => {
  assert.deepEqual(phases(data), [
    "proposal",
    "exploration",
    "cooldown",
    "promotion",
    "adoption",
  ]);
  assert.deepEqual(phases({ Phase: "proposal", Model: "compact" }), [
    "proposal",
    "promotion",
    "adoption",
  ]);
  assert.deepEqual(phases({ Phase: "cooldown", Model: "compact" }), []);
  assert.deepEqual(phases({ Phase: "promotion", Model: "" }), ["promotion"]);
  assert.deepEqual(phases({ Phase: "obsolete", Model: "full" }), []);
});

test("Participation counts passes, approval only counts explicit yes and no", () => {
  const counts = { Yea: "40", Nay: "10", Pass: "12", Total: "100" };
  const r = results(counts);
  assert.equal(r.participation, 0.62);
  assert.equal(r.approval, 0.8);
  assert.equal(r.distribution.pass, 12 / 62);
  assert.equal(results({ ...counts, Yea: "0", Nay: "0" }).approval, null);
  assert.equal(results({ ...counts, Pass: "" }), null);
  assert.equal(results({ ...counts, Total: "61" }), null);
  assert.equal(results({ ...counts, Total: "" }).participation, null);
  assert.equal(
    results({ ...counts, Yea: "0", Nay: "0", Pass: "0" }).participation,
    0,
  );
  assert.equal(power("9007199254740993"), 9007199254740993n);
  assert.equal(power(""), null);
  assert.equal(power("-1"), null);
  assert.equal(threshold(5175), 0.5175);
  assert.equal(threshold(-1), null);
  assert.equal(threshold(10001), null);
});

test("Remaining blocks exclude the current block. No ETA for stale or closed periods", () => {
  assert.equal(progress({ Position: 0, Remaining: 9 }), 0.1);
  assert.equal(progress({ Position: 9, Remaining: 0 }), 1);
  assert.equal(progress({ Position: 2, Remaining: -1 }), null);
  assert.equal(timeLeft(data, now), 246);
  assert.equal(timeLeft(data, now + 12000), 234);
  assert.equal(timeLeft(data, now + 61000), null);
  assert.equal(timeLeft({ ...data, Remaining: 0 }, now), null);
  assert.equal(timeLeft({ ...data, BlockDelay: 0 }, now), null);
});

test("Explicit choices bind address, network, period, phase and protocol hash", () => {
  for (const Phase of ["exploration", "promotion"])
    for (const Choice of ["yay", "nay", "pass"]) {
      assert.equal(
        voteIntent(
          { ...status, Data: { ...data, Phase } },
          profile,
          { ...choice, Choice, Phase },
          now,
        ),
        [
          "governance",
          "shadownet",
          profile.address,
          "42",
          Phase,
          proposal,
          Choice,
        ].join(":"),
      );
    }
  for (const delta of [
    { Choice: "" },
    { Choice: "yes" },
    { Choice: "support" },
    { Period: 43 },
    { Phase: "promotion" },
    { Proposal: other },
  ])
    assert.equal(
      voteIntent(status, profile, { ...choice, ...delta }, now),
      null,
    );
});

test("Stale, ineligible, busy, pending and previously voted states never reach the wallet", () => {
  for (const delta of [
    { Status: "stale" },
    { CanVote: false },
    { Busy: true },
    { Problem: "unsupported" },
    { Pending: { Status: "unknown" } },
    { Pending: { Status: "submitted" } },
    { Data: null },
  ])
    assert.equal(
      voteIntent({ ...status, ...delta }, profile, choice, now),
      null,
    );
  for (const delta of [
    { watch: true },
    { synced: false },
    { address: "" },
    { protocol: other },
    { network: "test" },
  ])
    assert.equal(
      voteIntent(status, { ...profile, ...delta }, choice, now),
      null,
    );
  for (const delta of [
    { Power: "" },
    { Power: "0" },
    { Remaining: 0 },
    { Remaining: 1 },
    { Ballot: "yay" },
    { Phase: "cooldown" },
    { Phase: "adoption" },
    { Protocol: other },
  ])
    assert.equal(
      voteIntent(
        { ...status, Data: { ...data, ...delta } },
        profile,
        choice,
        now,
      ),
      null,
    );
  assert.equal(voteIntent(status, profile, choice, now + 61000), null);
});

test("Support one known proposal, once, only while slots remain", () => {
  const p = {
    ...data,
    Phase: "proposal",
    Proposal: "",
    ProposalsLeft: 1,
    Proposals: [{ Hash: proposal }, { Hash: other }],
    Supported: [other],
  };
  const v = { ...choice, Phase: "proposal", Choice: "support" };
  const g = { ...status, Data: p, Pending: { Status: "confirmed" } };
  assert.equal(
    voteIntent(g, profile, v, now),
    [
      "governance",
      "shadownet",
      profile.address,
      "42",
      "proposal",
      proposal,
      "support",
    ].join(":"),
  );
  for (const delta of [
    { Proposal: other },
    { Proposal: profile.protocol },
    { Choice: "yay" },
  ])
    assert.equal(voteIntent(g, profile, { ...v, ...delta }, now), null);
  for (const delta of [
    { Proposals: null },
    { ProposalsLeft: 0 },
    { ProposalsLeft: -1 },
  ])
    assert.equal(
      voteIntent({ ...g, Data: { ...p, ...delta } }, profile, v, now),
      null,
    );
  const malformed = proposal.slice(1);
  assert.equal(
    voteIntent(
      { ...g, Data: { ...p, Proposals: [{ Hash: malformed }] } },
      profile,
      { ...v, Proposal: malformed },
      now,
    ),
    null,
  );
});
