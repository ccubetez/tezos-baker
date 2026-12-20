// Offline Temple message emulator and synthetic Taquito 25.2.0 vectors.
import assert from "node:assert/strict";
import { test } from "node:test";
import { webcrypto } from "node:crypto";
import { build } from "esbuild";

globalThis.crypto ??= webcrypto;
const { outputFiles } = await build({
  entryPoints: ["ui/wallet/temple.ts"],
  write: false,
  format: "esm",
  bundle: true,
});
const { connect, disconnect, vote, voteEnvelope } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);
const manager = "tz1hJx5evUmBRViRjFSkTyxSjvdqezaytPPs";
const other = "tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY";
const shadow = ["NetXsqzbfFenSTS", "https://rpc.shadownet.teztnets.com"];
const main = ["NetXdQprcVkpaWU", "https://rpc.tzkt.io/mainnet"];
const signature =
  "edsigtZNyTzt5sXsDbvtfdFE53XNvK9Avin8FPpRoiuntZyAHZT1EmEoCpQ1zKnDzfZwaPRR9D6yx18AXHDNh8sr2cq1n1UbmPK";
const draft = {
  Period: 189,
  Proposal: "PsDsoic2z535nuvf9UKazMU2kVbvSvFwWF8ZpezHJHgR9BdCwZD",
  Choice: "yay",
  Phase: "exploration",
};
const header = "03" + "13".repeat(32);
const sourceAndPeriod = "00edb703b774a90223517758585998f29ca8d40891000000bd";
const protocol = "42".repeat(32);
const ballot = header + "06" + sourceAndPeriod + protocol;
const support = header + "05" + sourceAndPeriod + "00000020" + protocol;
const plan = {
  ...draft,
  Status: "review",
  ID: "A".repeat(26),
  Level: 56930,
  Hash: "",
  Branch: "BKrgZvDbGwQrjraoyG2HvtxtpocF1TcZmjLiT2EW9fcKa5QqcBp",
  Payload: ballot + "00",
};

async function extension(t, net = shadow) {
  const win = (globalThis.window = new EventTarget());
  win.top = win;
  win.location = new URL("http://127.0.0.1:41444");
  const session = { pkh: manager, rpc: net[1] };
  const mock = { calls: [], signature };
  win.postMessage = ({ payload, reqId, type }, origin) =>
    queueMicrotask(() => {
      assert.equal(type, "TEMPLE_PAGE_REQUEST");
      assert.equal(origin, win.location.origin);
      mock.calls.push(payload);
      let response;
      if (payload === "PING") response = "PONG";
      else if (payload.type === "PERMISSION_REQUEST")
        response = { type: "PERMISSION_RESPONSE", ...session };
      else if (payload.type === "GET_CURRENT_PERMISSION_REQUEST")
        response = {
          type: "GET_CURRENT_PERMISSION_RESPONSE",
          permission: session,
        };
      else if (payload.type === "SIGN_REQUEST") {
        if (mock.switch) session.pkh = other;
        response = { type: "SIGN_RESPONSE", signature: mock.signature };
      } else assert.fail("Unexpected Temple request");
      win.dispatchEvent(
        Object.assign(new Event("message"), {
          origin,
          source: win,
          data: { type: "TEMPLE_PAGE_RESPONSE", reqId, payload: response },
        }),
      );
    });
  t.after(() => {
    disconnect();
    delete globalThis.window;
  });
  await connect(manager, ...net);
  mock.calls.length = 0;
  return mock;
}

test("Only a single upvote or one explicit yay/nay/pass ballot can be signed", async (t) => {
  const mock = await extension(t);
  for (const [Choice, Phase, Payload] of [
    ["support", "proposal", support],
    ["yay", "exploration", ballot + "00"],
    ["nay", "promotion", ballot + "01"],
    ["pass", "exploration", ballot + "02"],
  ]) {
    const expected = { ...draft, Choice, Phase };
    const prepared = { ...plan, ...expected, Payload };
    assert.equal(await voteEnvelope(manager, prepared), true);
    assert.equal(
      await vote(manager, ...shadow, expected, prepared, false),
      signature,
    );
    assert.deepEqual(mock.calls.splice(0), [
      { type: "GET_CURRENT_PERMISSION_REQUEST" },
      { type: "SIGN_REQUEST", sourcePkh: manager, payload: Payload },
      { type: "GET_CURRENT_PERMISSION_REQUEST" },
    ]);
  }
});
test("Changes to the displayed choice, period, source, chain, branch or bytes cannot reach Temple", async (t) => {
  const mock = await extension(t);
  const reject = (
    changed,
    shown = draft,
    addr = manager,
    net = shadow,
    mainnet = false,
  ) =>
    assert.rejects(
      vote(addr, ...net, shown, { ...plan, ...changed }, mainnet),
      { name: "TempleError", cancelled: true },
    );
  for (const changes of [
    { Choice: "nay", Payload: ballot + "01" },
    { Phase: "promotion" },
    { Phase: "cooldown" },
    { Period: 190 },
    { Period: -1 },
    { Period: 2147483648 },
    { Proposal: draft.Proposal.slice(0, -1) + "A" },
    { Branch: plan.Branch.slice(0, -1) + "A" },
    { Branch: "BMAru942aF3wWfbeLLWJ4DqLKXJh3JsjQ6WShU1PsoXTKPiUQcn" },
    { Level: 0 },
    { Status: "submitted" },
    { ID: "" },
    { Fee: 1 },
    { Hash: "unexpected" },
    { Payload: "04" + plan.Payload.slice(2) },
    { Payload: plan.Payload.replace("06", "05") },
    { Payload: plan.Payload.replace("bd42", "be42") },
    { Payload: plan.Payload.replace("4242", "4243") },
    { Payload: ballot + "01" },
    { Payload: ballot + "0000" },
    { Payload: support },
  ])
    await reject(changes);
  const upvote = { ...draft, Choice: "support", Phase: "proposal" };
  await reject(
    { ...upvote, Payload: support.replace("00000020", "00000040") },
    upvote,
  );
  await reject({ ...upvote, Payload: support + protocol }, upvote);
  await reject({}, draft, other);
  await reject({}, draft, manager, main, true);
  await reject({}, draft, manager, [shadow[0], main[1]]);
  await reject({}, draft, manager, shadow, true);
  assert.deepEqual(mock.calls, []);
});
test("Mainnet requires its own opt-in. The account must match before and after signing", async (t) => {
  const mock = await extension(t, main);
  await assert.rejects(vote(manager, ...main, draft, plan, false));
  assert.deepEqual(mock.calls, []);
  mock.switch = true;
  await assert.rejects(vote(manager, ...main, draft, plan, true));
  assert.equal(mock.calls.filter((c) => c.type === "SIGN_REQUEST").length, 1);
});
test("Reject a malformed signature", async (t) => {
  const mock = await extension(t);
  mock.signature = signature.slice(0, -1) + "A";
  await assert.rejects(vote(manager, ...shadow, draft, plan, false));
  assert.equal(mock.calls.filter((c) => c.type === "SIGN_REQUEST").length, 1);
});
