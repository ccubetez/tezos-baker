import { test } from "node:test";
import assert from "node:assert/strict";
import { getEventListeners } from "node:events";
import { webcrypto } from "node:crypto";
import { build } from "esbuild";

globalThis.crypto ??= webcrypto;
const { outputFiles } = await build({
  entryPoints: ["ui/wallet/temple.ts"],
  write: false,
  format: "esm",
  bundle: true,
});
const { connect, disconnect, bind, stake, setPolicy, payout, TempleError } =
  await import(
    "data:text/javascript;base64," +
      Buffer.from(outputFiles[0].contents).toString("base64")
  );

// Base58Check fixtures with synthetic payloads. No wallet, signer or RPC.
const manager = "tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY";
const other = "tz1L1GCuEBr4CrrKB1JwZ4SX2RskzLEbC8Mo";
const pk = "edpktfYsKU8VnfSYBFmLa99mxsLtjwZsmv52KsQn4tscpyYxJWA91m";
// Формат кадра сверен с @taquito/local-forging 25.2.0.
// В строках signature и generic только контрольная сумма и 64 байта 0x07.
const signature =
  "edsigtYj61UZryL5fhmj8GuPjkzXCi5xEieuNS3SKKQ2YSD3KxnJY1WK3jbVdKmNCnBb2HsUwsThyWvCw6ftBVfWdjLdPhgiQv6";
const generic =
  "sigNuctRLxhPtdeajq8sYYohEgwFsJk22n4Mgab42ZRs2NexMwWcPxeYFiHAkQgiQfrL1KwwvcgJFAMsqyqXAfYHZHqfWRU8";
const plan = Object.freeze({
  Payload:
    "03c00bd8326e5360e90c9def401811c604605523afd4ecfa057d104538381d36cd72000303030303030303030303030303030303030303d00f7c98750000030303030303030303030303030303030303030303030303030303030303030300",
  Branch: "BMAru942aF3wWfbeLLWJ4DqLKXJh3JsjQ6WShU1PsoXTKPiUQcn",
  Counter: "124",
  Gas: "15000",
  Fee: "2000",
  Level: 6360439,
});
const policy = Object.freeze({
  Limit: 2_500_001,
  Edge: 35_000_001,
  PreviousLimit: 0,
  PreviousEdge: 1_000_000_000,
  MaxLimit: 9_000_000,
  Delay: 5,
});
const opHash = "onfYCj5ukLdadXBt5YHPrRsfN8doR2W72Vx7QirMB5AAX1uUFxy";
const rpc = "https://rpc.shadownet.teztnets.com";
const origin = "http://127.0.0.1:41329";
const beforeSubmission = { name: "TempleError", cancelled: true };

function extension(t) {
  const win = new EventTarget();
  globalThis.window = win;
  win.top = win;
  win.location = new URL(origin);
  const requests = [];
  const ids = new Set();
  const mock = {
    requests,
    permission: { pkh: manager, rpc },
    send({ payload }, reply) {
      if (payload === "PING") return reply("PONG");
      switch (payload.type) {
        case "PERMISSION_REQUEST":
          return reply({ type: "PERMISSION_RESPONSE", ...mock.permission });
        case "GET_CURRENT_PERMISSION_REQUEST":
          return reply({
            type: "GET_CURRENT_PERMISSION_RESPONSE",
            permission: mock.permission,
          });
        case "SIGN_REQUEST":
          return reply({ type: "SIGN_RESPONSE", signature });
        case "OPERATION_REQUEST":
          return reply({ type: "OPERATION_RESPONSE", opHash });
        default:
          assert.fail("Unexpected Temple request");
      }
    },
  };
  win.postMessage = (data, target) => {
    requests.push(data.payload);
    queueMicrotask(() => {
      assert.equal(target, origin);
      assert.equal(data.type, "TEMPLE_PAGE_REQUEST");
      assert.equal(typeof data.reqId, "string");
      assert.ok(!ids.has(data.reqId));
      ids.add(data.reqId);
      mock.send(data, (payload, options = {}) => {
        const event = Object.assign(new Event("message"), {
          origin: options.origin ?? origin,
          source: options.source ?? win,
          data: {
            type: options.error
              ? "TEMPLE_PAGE_ERROR_RESPONSE"
              : "TEMPLE_PAGE_RESPONSE",
            payload,
            reqId: options.reqId ?? data.reqId,
          },
        });
        win.dispatchEvent(event);
      });
    });
  };
  t.after(() => {
    disconnect();
    assert.equal(getEventListeners(win, "message").length, 0);
    delete globalThis.window;
  });
  return mock;
}

test("Temple получает только разрешение Shadownet и по одной явно выбранной операции", async (t) => {
  const mock = extension(t);
  await connect(manager);
  assert.deepEqual(mock.requests, [
    "PING",
    {
      type: "PERMISSION_REQUEST",
      network: { name: "Shadownet", rpc },
      appMeta: { name: "Tezos Baker · Shadownet" },
      force: true,
    },
  ]);
  assert.equal(await bind(manager, pk, plan), signature);
  assert.equal(await stake(manager, "6000000001"), opHash);
  assert.deepEqual(mock.requests.slice(2), [
    { type: "GET_CURRENT_PERMISSION_REQUEST" },
    {
      type: "SIGN_REQUEST",
      sourcePkh: manager,
      payload: plan.Payload,
    },
    { type: "GET_CURRENT_PERMISSION_REQUEST" },
    {
      type: "OPERATION_REQUEST",
      sourcePkh: manager,
      opParams: [
        {
          kind: "transaction",
          to: manager,
          amount: 6000000001,
          mutez: true,
          parameter: { entrypoint: "stake", value: { prim: "Unit" } },
        },
      ],
    },
  ]);
  disconnect();
  await assert.rejects(stake(manager, "1"), beforeSubmission);
  assert.equal(mock.requests.length, 6);
});

test("Запросы из iframe и с внешнего сайта отклоняются до обращения к Temple", async (t) => {
  const mock = extension(t);
  window.top = {};
  await assert.rejects(connect(manager), beforeSubmission);
  window.top = window;
  window.location = new URL("http://127.0.0.1.example.org:41329/");
  await assert.rejects(connect(manager), beforeSubmission);
  assert.equal(mock.requests.length, 0);
});

test("Посторонние отправители, источники и идентификаторы ответа игнорируются", async (t) => {
  const mock = extension(t);
  const valid = mock.send;
  mock.send = (req, reply) => {
    reply("NOT_GRANTED", { error: true, source: {} });
    reply("NOT_GRANTED", { error: true, origin: "http://127.0.0.1:41330" });
    reply("NOT_GRANTED", { error: true, reqId: "different" });
    valid(req, reply);
  };
  await connect(manager);
  assert.equal(await bind(manager, pk, plan), signature);
});

test("Другая сеть или адрес блокируют подключение и замену активного разрешения", async (t) => {
  const mock = extension(t);
  for (const invalid of [
    { pkh: other, rpc },
    { pkh: manager, rpc: "https://rpc.mainnet.teztnets.com" },
    { pkh: manager, rpc: rpc + ".example.org" },
    { pkh: manager },
    null,
  ]) {
    mock.permission = invalid;
    await assert.rejects(connect(manager), beforeSubmission);
    await assert.rejects(stake(manager, "1"), beforeSubmission);
    mock.permission = { pkh: manager, rpc };
    await connect(manager);
    mock.permission = invalid;
    await assert.rejects(bind(manager, pk, plan), beforeSubmission);
    mock.permission = { pkh: manager, rpc };
    await assert.rejects(stake(manager, "1"), beforeSubmission);
  }
  assert.ok(
    !mock.requests.some(
      (req) => req.type === "OPERATION_REQUEST" || req.type === "SIGN_REQUEST",
    ),
  );
});

test("Неверные контрольные суммы, подмена адреса и неточные суммы не попадают в Temple", async (t) => {
  const mock = extension(t);
  await assert.rejects(connect(manager.slice(0, -1) + "Z"), beforeSubmission);
  await connect(manager);
  await assert.rejects(bind(other, pk, plan), beforeSubmission);
  await assert.rejects(stake(other, "123"), beforeSubmission);
  for (const invalid of [
    "",
    manager,
    pk.slice(0, -1) + "n",
    "edsk" + "1".repeat(50),
  ]) {
    await assert.rejects(bind(manager, invalid, plan), beforeSubmission);
  }
  for (const invalid of [
    "0",
    "01",
    " 1",
    "2.5",
    "1e9",
    "-1",
    "9007199254740993",
    42,
  ]) {
    await assert.rejects(stake(manager, invalid), beforeSubmission);
  }
  assert.equal(mock.requests.length, 2);
});

test("Отказ в подключении не открывает сеанс и не вызывает операцию", async (t) => {
  const mock = extension(t);
  const valid = mock.send;
  mock.send = (req, reply) =>
    req.payload.type === "PERMISSION_REQUEST"
      ? reply("NOT_GRANTED", { error: true })
      : valid(req, reply);
  await assert.rejects(connect(manager), beforeSubmission);
  await assert.rejects(stake(manager, "1"), beforeSubmission);
  assert.equal(mock.requests.length, 2);
});

test("При неизвестном результате или закрытии окна нет повторной отправки и вывода данных ошибки", async (t) => {
  const mock = extension(t);
  const valid = mock.send;
  await connect(manager);
  const cases = [
    ["NOT_GRANTED", true, false],
    ["INVALID_PARAMS", true, false],
    [["TEZOS_OPERATION", ["untrusted detail"]], true, false],
    ["untrusted detail", true, false],
    [{ type: "UNEXPECTED", opHash }, false, false],
    [
      { type: "OPERATION_RESPONSE", opHash: opHash.slice(0, -1) + "z" },
      false,
      false,
    ],
  ];
  for (const [result, error, cancelled] of cases) {
    mock.send = (req, reply) =>
      req.payload.type === "OPERATION_REQUEST"
        ? reply(result, { error })
        : valid(req, reply);
    await assert.rejects(
      stake(manager, "23"),
      (err) =>
        err instanceof TempleError &&
        err.cancelled === cancelled &&
        !err.message.includes("untrusted detail"),
    );
  }
  assert.equal(
    mock.requests.filter((req) => req.type === "OPERATION_REQUEST").length,
    cases.length,
  );
});

test("Повторный клик и отключение во время проверки не вызывают отправки", async (t) => {
  const mock = extension(t);
  await connect(manager);
  mock.send = (_, reply) => {
    disconnect();
    reply({
      type: "GET_CURRENT_PERMISSION_RESPONSE",
      permission: mock.permission,
    });
  };
  const pending = stake(manager, "1000");
  await assert.rejects(stake(manager, "1000"), /предыдущий запрос/);
  await assert.rejects(pending, beforeSubmission);
  assert.deepEqual(mock.requests.slice(2), [
    { type: "GET_CURRENT_PERMISSION_REQUEST" },
  ]);
});

test("Молчание после запроса подписи не означает отказ", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const valid = mock.send;
  mock.send = (req, reply) => {
    if (req.payload.type !== "OPERATION_REQUEST") valid(req, reply);
  };
  const timeout = setTimeout;
  t.mock.method(globalThis, "setTimeout", (fn) => timeout(fn, 1));
  await assert.rejects(stake(manager, "10"), {
    name: "TempleError",
    cancelled: false,
  });
  assert.equal(
    mock.requests.filter((req) => req.type === "OPERATION_REQUEST").length,
    1,
  );
});

test("Ключ · другой адрес, тип, сеть или данные узла не попадают в запрос подписи", async (t) => {
  const mock = extension(t);
  await connect(manager);
  for (const invalid of [
    undefined,
    null,
    "",
    {},
    { ...plan, Branch: plan.Branch.slice(0, -1) + "m" },
    { ...plan, Level: 0 },
    { ...plan, Level: "6360439" },
    { ...plan, Level: 2147483648 },
    { ...plan, Fee: "2001", Payload: plan.Payload.replace("d00f7c", "d10f7c") },
    {
      ...plan,
      Gas: "15001",
      Payload: plan.Payload.replace("7c9875", "7c9975"),
    },
    { ...plan, Payload: "" },
    { ...plan, Payload: undefined },
    { ...plan, Payload: plan.Payload.slice(2) },
    { ...plan, Payload: plan.Payload + plan.Payload.slice(66) },
    { ...plan, Payload: plan.Payload + "00" },
    { ...plan, Payload: plan.Payload.replace("7c9875", "fc009875") },
    ...[
      "",
      "0124",
      "124 ",
      "+124",
      "1e3",
      "124.1",
      "0",
      "125",
      "-1",
      124,
      "9223372036854775808",
    ].map((Counter) => ({ ...plan, Counter })),
  ]) {
    await assert.rejects(bind(manager, pk, invalid), beforeSubmission);
  }
  // Изменяем каждый полубайт независимо, включая watermark, branch, поля операции и флаг proof.
  for (let i = 0; i < plan.Payload.length; i++) {
    const Payload =
      plan.Payload.slice(0, i) +
      (plan.Payload[i] === "0" ? "1" : "0") +
      plan.Payload.slice(i + 1);
    await assert.rejects(
      bind(manager, pk, { ...plan, Payload }),
      beforeSubmission,
    );
  }
  await assert.rejects(
    bind(
      manager,
      "edpkteE38F3sjXHPrNR1sfRMgdjXsSLDeJnBPAewkBtN5nmV3KcA7Q",
      plan,
    ),
    beforeSubmission,
  );
  assert.equal(mock.requests.length, 2);
  const tz2 = "tz28bAJAz2DJGU6hqDAB6a4R5495awDqS4ww";
  mock.permission = { rpc, pkh: tz2 };
  await connect(tz2);
  await assert.rejects(bind(tz2, pk, plan), beforeSubmission);
  assert.equal(mock.requests.length, 4);
});

test("Ключ · корректные многобайтные счётчики Zarith и формат sig", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const valid = mock.send;
  mock.send = (req, reply) =>
    req.payload.type === "SIGN_REQUEST"
      ? reply({ type: "SIGN_RESPONSE", signature: generic })
      : valid(req, reply);
  for (const [Counter, hex] of [
    ["6248077", "8dadfd02"],
    ["2147483648", "8080808008"],
    ["9223372036854775807", "ffffffffffffffff7f"],
  ]) {
    const Payload = plan.Payload.replace("d00f7c9875", "d00f" + hex + "9875");
    assert.equal(
      await bind(manager, pk, { ...plan, Payload, Counter }),
      generic,
    );
    assert.deepEqual(mock.requests.at(-1), {
      type: "SIGN_REQUEST",
      sourcePkh: manager,
      payload: Payload,
    });
  }
});

test("Ключ · после SIGN_REQUEST ответ требует проверки, произвольные детали ошибки не показываются", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const valid = mock.send;
  const cases = [
    ["NOT_GRANTED", true],
    ["INVALID_PARAMS", true],
    ["NOT_FOUND", true],
    [[signature], true],
    [{ type: "OPERATION_RESPONSE", opHash }, false],
    [{ type: "OTHER", signature }, false],
    ...[
      undefined,
      null,
      "",
      opHash,
      signature.slice(0, -1) + "1",
      generic.slice(0, -1) + "1",
      "spsig16jJDUxDAjrn2kjb726hTbv4r5esp5fUXvouMrBsEkx6621khBULbfjZyYKVk7UXw3kUgunF7SPtTAZ6MPrATW6QJCcL2D",
      "untrusted detail",
      signature.repeat(30),
    ].map((value) => [{ type: "SIGN_RESPONSE", signature: value }, false]),
  ];
  for (const [result, error] of cases) {
    mock.send = (req, reply) =>
      req.payload.type === "SIGN_REQUEST"
        ? reply(result, { error })
        : valid(req, reply);
    await assert.rejects(
      bind(manager, pk, plan),
      (e) =>
        e instanceof TempleError &&
        !e.cancelled &&
        !/untrusted detail|edsig|sigNu/.test(e.message),
    );
  }
  assert.equal(
    mock.requests.filter((q) => q.type === "SIGN_REQUEST").length,
    cases.length,
  );
  assert.ok(
    !mock.requests.some((req) =>
      ["BROADCAST_REQUEST", "OPERATION_REQUEST"].includes(req.type),
    ),
  );
});

test("Ключ · завершение сеанса в окне подписи не приводит к передаче подписи в контроллер", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const valid = mock.send;
  mock.send = (req, reply) => {
    valid(req, reply);
    if (req.payload.type === "SIGN_REQUEST") disconnect();
  };
  await assert.rejects(bind(manager, pk, plan), {
    name: "TempleError",
    cancelled: false,
  });
  assert.equal(
    mock.requests.filter((q) => q.type === "SIGN_REQUEST").length,
    1,
  );
});

const liveChain = "NetXdQprcVkpaWU";
const liveRpc = "https://rpc.tzkt.io/mainnet";

test("Mainnet requires its exact RPC and checks the permission again for each operation", async (t) => {
  const mock = extension(t);
  mock.permission.rpc = liveRpc;
  assert.equal(await connect(manager, liveChain, liveRpc), manager);
  assert.deepEqual(mock.requests[1], {
    type: "PERMISSION_REQUEST",
    network: { name: "Mainnet", rpc: liveRpc },
    appMeta: { name: "Tezos Baker · Mainnet" },
    force: true,
  });
  assert.equal(await bind(manager, pk, plan), signature);
  assert.equal(await stake(manager, "12"), opHash);
  for (const fn of [
    () => bind(manager, pk, plan),
    () => stake(manager, "12"),
    () => setPolicy(manager, policy),
  ]) {
    await connect(manager, liveChain, liveRpc);
    mock.permission.rpc = rpc;
    const before = mock.requests.length;
    await assert.rejects(fn, beforeSubmission);
    assert.deepEqual(mock.requests.slice(before), [
      { type: "GET_CURRENT_PERMISSION_REQUEST" },
    ]);
    mock.permission.rpc = liveRpc;
  }
});

test("Chain/RPC mismatch aborts before involving the wallet", async (t) => {
  const mock = extension(t);
  for (const [chain, url] of [
    [liveChain, rpc],
    [liveChain, undefined],
    ["NetXsqzbfFenSTS", liveRpc],
    ["other", rpc],
    [liveChain, liveRpc + "?test"],
  ]) {
    await assert.rejects(connect(manager, chain, url), beforeSubmission);
  }
  assert.equal(mock.requests.length, 0);
});

test("An address-only permission never authorizes an operation or signature", async (t) => {
  const mock = extension(t);
  assert.equal(await connect(null), manager);
  await assert.rejects(stake(manager, "12"), beforeSubmission);
  await assert.rejects(setPolicy(manager, policy), beforeSubmission);
  await assert.rejects(bind(manager, pk, plan), beforeSubmission);
  assert.equal(mock.requests.length, 2);
  mock.permission.pkh = manager.slice(0, -1) + "A";
  await assert.rejects(connect(null), beforeSubmission);
  mock.permission.pkh = manager;
  await assert.rejects(connect(null, liveChain, liveRpc), beforeSubmission);
  assert.equal(mock.requests.length, 6);
});

test("Staking terms use one zero-amount self transaction and preserve every digit", async (t) => {
  const mock = extension(t);
  await connect(manager);
  for (const [Limit, Edge] of [
    [policy.Limit, policy.Edge],
    [0, 0],
    [9_000_000, 1_000_000_000],
  ]) {
    const before = mock.requests.length;
    assert.equal(
      await setPolicy(manager, {
        ...policy,
        Limit,
        Edge,
        PreviousLimit: 11_000_000,
      }),
      opHash,
    );
    assert.deepEqual(mock.requests.slice(before), [
      { type: "GET_CURRENT_PERMISSION_REQUEST" },
      {
        type: "OPERATION_REQUEST",
        sourcePkh: manager,
        opParams: [
          {
            kind: "transaction",
            to: manager,
            amount: 0,
            mutez: true,
            parameter: {
              entrypoint: "set_delegate_parameters",
              value: {
                prim: "Pair",
                args: [
                  { int: String(Limit) },
                  {
                    prim: "Pair",
                    args: [{ int: String(Edge) }, { prim: "Unit" }],
                  },
                ],
              },
            },
          },
        ],
      },
    ]);
  }
});
test("Invalid policy snapshots never reach the extension", async (t) => {
  const mock = extension(t);
  await connect(manager);
  await assert.rejects(setPolicy(other, policy), beforeSubmission);
  for (const changes of [
    { Limit: -1 },
    { Limit: 1.5 },
    { Limit: 9_000_001 },
    { Limit: "0" },
    { Edge: 1_000_000_001 },
    { Edge: NaN },
    { Edge: null },
    { Edge: "1" },
    { PreviousLimit: 2_147_483_648 },
    { PreviousEdge: 1_000_000_001 },
    { PreviousLimit: policy.Limit, PreviousEdge: policy.Edge },
    { MaxLimit: 0 },
    { MaxLimit: 2_147_483_648 },
    { Delay: -1 },
    { Delay: 2_147_483_647 },
    { Delay: undefined },
    { Amount: "1" },
    { Manager: other },
  ])
    await assert.rejects(
      setPolicy(manager, { ...policy, ...changes }),
      beforeSubmission,
    );
  assert.equal(mock.requests.length, 2);
});
test("An invalid policy operation hash remains unconfirmed and is never retried", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const normal = mock.send;
  mock.send = (req, reply) =>
    req.payload.type === "OPERATION_REQUEST"
      ? reply({ type: "OPERATION_RESPONSE", opHash: opHash.slice(0, -1) + "T" })
      : normal(req, reply);
  await assert.rejects(setPolicy(manager, policy), {
    name: "TempleError",
    cancelled: false,
  });
  assert.equal(
    mock.requests.filter((q) => q.type === "OPERATION_REQUEST").length,
    1,
  );
});

// Эти адреса содержат по 20 байтов 0x04 и контрольную сумму каждого формата.
const batch = {
  ID: "a1".repeat(32),
  Cycle: 482,
  FeeBPS: 525,
  Total: "7000006",
  Lines: [
    { Address: other, Amount: "7000000" },
    { Address: "tz28gUB7pmGR8cVBTBMnDhQma18mWDbp6nyQ", Amount: "1" },
    { Address: "tz3LhH8SidPxXEwUsSS3Des9PN2HH3kCYhEE", Amount: "2" },
    { Address: "tz49NV6fKCpKSzaM9cUstHqPvwHHnw99bura", Amount: "3" },
  ],
};
test("Пакет выплат содержит только явно проверенные переводы в микротезах", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const clone = structuredClone(batch);
  const request = payout(manager, clone);
  clone.Lines[0].Amount = "1";
  clone.Lines[1].Address = manager;
  assert.equal(await request, opHash);
  assert.deepEqual(mock.requests.slice(2), [
    { type: "GET_CURRENT_PERMISSION_REQUEST" },
    {
      type: "OPERATION_REQUEST",
      sourcePkh: manager,
      opParams: batch.Lines.map((line) => ({
        kind: "transaction",
        to: line.Address,
        mutez: true,
        amount: Number(line.Amount),
      })),
    },
  ]);
});
test("Ошибки в одной строке блокируют весь пакет до запроса к Temple", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const invalid = [
    null,
    {},
    [],
    { ...batch, ID: "" },
    { ...batch, ID: "a".repeat(63) },
    { ...batch, ID: "z".repeat(64) },
    { ...batch, Cycle: -1 },
    { ...batch, Cycle: 1.2 },
    { ...batch, FeeBPS: 10001 },
    { ...batch, FeeBPS: -1 },
    { ...batch, Total: 7000006 },
    { ...batch, Total: "7000005" },
    { ...batch, Total: "0", Lines: [] },
    { ...batch, Lines: new Array(41) },
    { ...batch, Lines: new Array(2) },
    { ...batch, Kind: "stake" },
    { ...batch, Lines: [...batch.Lines, null] },
  ];
  const { Address, Amount } = batch.Lines[1];
  for (const row of [
    { Address: manager },
    { Address: other },
    { Address: "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton" },
    { Address: Address.slice(0, -1) + "Z" },
    { parameter: { prim: "Unit" } },
    { Amount: 1 },
    { Amount: "0" },
    { Amount: "-1" },
    { Amount: " 1" },
    { Amount: "001" },
    { Amount: "1.0" },
    { Amount: "1e1" },
  ]) {
    const copy = structuredClone(batch);
    copy.Lines[1] = { Address, Amount, ...row };
    invalid.push(copy);
  }
  const unsafe = "9007199254740992";
  invalid.push({
    ...batch,
    Total: unsafe,
    Lines: [{ Address, Amount: unsafe }],
  });
  for (const b of invalid)
    await assert.rejects(payout(manager, b), beforeSubmission);
  assert.equal(mock.requests.length, 2);
});
test("Смена аккаунта, сети или выбор адреса для просмотра блокируют выплату", async (t) => {
  const mock = extension(t);
  await connect(null);
  await assert.rejects(payout(manager, batch), beforeSubmission);
  await connect(manager);
  mock.permission = { pkh: other, rpc };
  await assert.rejects(payout(manager, batch), beforeSubmission);
  mock.permission = { pkh: manager, rpc };
  await connect(manager);
  mock.permission = { pkh: manager, rpc: liveRpc };
  await assert.rejects(payout(manager, batch), beforeSubmission);
  assert.ok(
    mock.requests.every(
      (r) => !["SIGN_REQUEST", "OPERATION_REQUEST"].includes(r.type),
    ),
  );
});
test("Ответ NOT_GRANTED после передачи выплат не снимает защиту от повтора", async (t) => {
  const mock = extension(t);
  await connect(manager);
  const normal = mock.send;
  mock.send = (req, reply) =>
    req.payload.type === "OPERATION_REQUEST"
      ? reply("NOT_GRANTED", { error: true })
      : normal(req, reply);
  await assert.rejects(payout(manager, batch), {
    name: "TempleError",
    cancelled: false,
  });
  assert.equal(
    mock.requests.filter((q) => q.type === "OPERATION_REQUEST").length,
    1,
  );
});
