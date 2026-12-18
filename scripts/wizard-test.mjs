import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  stdin: {
    contents: `
      import { renderToStaticMarkup } from "react-dom/server.edge";
      import { createElement } from "react";
      import { Wizard } from "./ui/src/Wizard";
      export { backend } from "./ui/messages";
      export { desktopFormat } from "./ui/src/ru";
      export * from "./ui/src/wizardFlow";
      export const render = (s, lang) =>
        renderToStaticMarkup(createElement(Wizard, {s, lang, canBake: true}));
    `,
    resolveDir: process.cwd(),
  },
  loader: { ".css": "empty" },
  define: { "process.env.NODE_ENV": '"production"' },
  write: false,
  format: "esm",
  bundle: true,
});
const { deriveStep, estimateActivation, desktopFormat, render, backend } =
  await import(
    "data:text/javascript;base64," +
      Buffer.from(outputFiles[0].contents).toString("base64")
  );
const now = Date.now(),
  time = new Date(now).toISOString();
const state = () => ({
  Config: { Wizard: "new", WatchOnly: false, Address: "manager" },
  LocalKey: { State: "ready", Address: "local" },
  LocalServices: true,
  LocalNode: true,
  Version: "26.0",
  Phase: "ready",
  Task: "node",
  Node: { Synced: true, ChainID: "a", HeadTime: time },
  NetworkID: "a",
  DAL: "off",
  Baker: "off",
  Report: {
    address: "manager",
    headTime: time,
    staked: "6000",
    power: "7050",
    ready: true,
    consensus: "manager",
    delegate: "active",
    cycle: 483,
    pendingCycle: 486,
    pendingCount: 1,
    pending: "local",
    activationLevel: 6393601,
    level: 6360000,
    blockDelay: 5,
  },
});
test("Каждый этап можно восстановить по состоянию контроллера", () => {
  let s = state();
  const check = (step) => assert.equal(deriveStep(s, now), step);
  s.Config.Wizard = "welcome";
  check("welcome");
  s.Config.Wizard = "new";
  s.Task = "";
  s.Version = "";
  check("install");
  s.Version = "26";
  s.LocalServices = false;
  check("servicesInstall");
  s.LocalServices = true;
  s.Fresh = true;
  check("snapshot");
  s.Fresh = false;
  check("start");
  s.Task = "node";
  s.Node.Synced = false;
  check("sync");
  s.Node.Synced = true;
  s.Config.Address = "";
  check("address");
  s.Config.Address = "other";
  check("checking");
  s.Config.Address = "manager";
  s.Report.pending = "";
  s.Report.pendingCount = 0;
  s.Report.delegate = "none";
  check("fund");
  s.Report.balance = "6001";
  check("register");
  s.Report.delegate = "active";
  s.Report.ready = false;
  check("stake");
  s.PendingAction = "stake";
  check("previous");
  s.PendingAction = "";
  s.Report.ready = true;
  s.LocalKey.State = "none";
  check("create");
  s.LocalKey.State = "ready";
  check("bind");
  s = state();
  check("countdown");
  s.Report.consensus = "local";
  s.Report.pending = "";
  s.Report.pendingCount = 0;
  check("dal");
  s.DAL = "ready";
  check("signer");
  s.ManagedSigner = "ready";
  check("signer");
  s.Signer = "ready";
  check("launch");
  s.Baker = "running";
  check("baking");
});
test("Мастер и обзор отличают запуск от остановки и прежней аттестации адреса", () => {
  for (const lang of ["ru", "en", "es", "fr", "ja"]) {
    const s = state();
    Object.assign(s, {
      DAL: "ready",
      DALPeers: 4,
      Signer: "ready",
      ManagedSigner: "ready",
      Wallet: {},
      BakerStartLevel: 50,
    });
    Object.assign(s.Report, {
      consensus: "local",
      pending: "",
      pendingCount: 0,
      evidence: "old-attestation",
      evidenceLevel: 51,
    });
    const { headline, t } = desktopFormat(lang);
    const ready = render(s, lang).match(/<h1>(.*?)<\/h1>/)[1];
    s.Baker = "starting";
    const starting = render(s, lang);
    assert.ok(starting.includes("<p>" + t("checkingBaker") + "</p>"));
    assert.equal(headline(s).title, t("bakerStarting"));
    assert.equal(headline(s).sub, t("checkingBaker"));
    s.Baker = "off";
    s.ServiceError = "octez-baker · 7 <failure>";
    const failed = render(s, lang);
    assert.ok(failed.includes("<h1>" + t("bakerStopped") + "</h1>"));
    assert.ok(!failed.includes(ready));
    assert.ok(failed.includes("octez-baker · 7 &lt;failure&gt;"));
    assert.ok(failed.includes(t("openLog")));
    assert.equal(headline(s).title, t("bakerStopped"));
    s.ServiceError = "";
    s.Baker = "running";
    assert.equal(headline(s).title, t("bakerRunning"));
  }
});
test("Причина выхода Octez, код, сигнал и таймаут переводятся вместе", () => {
  const reason = "Проверьте доступность RPC и профиль узла DAL";
  for (const [lang, code, signal] of [
    ["en", "code 37", "signal 15"],
    ["es", "código 37", "señal 15"],
    ["fr", "code 37", "signal 15"],
    ["ja", "コード 37", "シグナル 15"],
  ]) {
    for (const [name, status, expected] of [
      ["octez-baker", "код 37", code],
      [
        "octez-baker",
        "код 37 · starting_agent / ENOENT",
        code + " · starting_agent / ENOENT",
      ],
      ["octez-accuser", "сигнал 15", signal],
    ]) {
      const localized = backend(
        `Процесс ${name} остановился (${status}). ${reason}`,
        lang,
      );
      assert.ok(localized.includes(name) && localized.includes(expected));
      assert.ok(localized.includes("DAL") && localized.includes("RPC"));
      assert.doesNotMatch(localized, /[а-яё]|\$\d/iu);
    }
    const timeout = backend(
      "Нет подтверждения запуска octez-baker за 60 секунд. Проверьте журнал Octez",
      lang,
    );
    assert.ok(timeout.includes("octez-baker") && timeout.includes("60"));
    assert.doesNotMatch(timeout, /[а-яё]|\$\d/iu);
  }
});
test("До подтверждения узлом таймер не открывает доступ к запуску", () => {
  const s = state(),
    r = s.Report;
  assert.equal(estimateActivation(r, now).clock, "46:40:05");
  assert.equal(estimateActivation(r, now + 3000).clock, "46:40:02");
  r.level = r.activationLevel - 1;
  assert.equal(estimateActivation(r, now + 6000), null);
  assert.equal(deriveStep(s, now + 6000), "countdown");
  r.cycle = 486;
  assert.equal(estimateActivation(r, now), null);
  assert.equal(deriveStep(s, now), "countdown");
  r.pending = "other";
  assert.equal(deriveStep(s, now), "foreign");
  r.pending = "local";
  r.pendingCount = 2;
  assert.equal(deriveStep(s, now), "foreign");
});
test("Наблюдение не ведёт к подписи. Проверка свежести и сети имеет приоритет", () => {
  const s = state();
  s.Config.Wizard = "existing";
  s.Config.WatchOnly = true;
  assert.equal(deriveStep(s, now), "observe");
  s.Node.ChainID = "wrong";
  assert.equal(deriveStep(s, now), "sync");
  s.Node.ChainID = "a";
  assert.equal(deriveStep(s, now + 61000), "sync");
  s.Report.headTime = "";
  assert.equal(deriveStep(s, now), "checking");
  s.Config.Address = "";
  assert.equal(deriveStep(s, now), "address");
});
