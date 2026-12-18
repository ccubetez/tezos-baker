import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

// Собираем тот же модуль, который использует окно WebKit.
const { outputFiles } = await build({
  entryPoints: ["ui/src/ru.ts"],
  write: false,
  format: "esm",
  bundle: true,
});
const { eta, count, rate, storage, headline } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);

test("Шкала блока и скорость различают ноль и отсутствие данных", () => {
  assert.equal(count(99.999), "99,999");
  assert.equal(count(0), "0");
  assert.equal(rate(-1), "—");
  assert.equal(rate(0), "0 бл/с");
  assert.equal(rate(0.175), "0,18 бл/с");
});
test("Время синхронизации отображается с подходящей единицей", () => {
  assert.equal(eta(-1), "—");
  assert.equal(eta(0), "Готово");
  assert.equal(eta(7), "≈ 7 с");
  assert.equal(eta(990), "≈ 17 мин");
  assert.equal(eta(8300), "≈ 2 ч 18 мин");
  assert.equal(eta(129600), "≈ 1,5 дн.");
});
test("Место на диске вычисляется в двоичных единицах", () => {
  assert.equal(storage(-1), "—");
  assert.equal(storage(0), "0 Б");
  assert.equal(storage(5120), "5 КиБ");
  assert.equal(storage(83886080), "80 МиБ");
  assert.equal(storage(1103626240), "1,03 ГиБ");
  assert.equal(storage(2 ** 40), "1 ТиБ");
});
test("Различаем запуск, загрузку, импорт, отсутствие пиров и блок 0", () => {
  const view = (Phase, level = 0, peers = 0) =>
    headline({
      Phase,
      Version: "26.0",
      Fresh: true,
      Task: "planSnapshot",
      Node: { Level: level, Peers: peers },
      Metrics: { Remaining: 100, Speed: 0 },
    });
  assert.equal(view("idle").title, "Быстрый старт");
  assert.equal(view("download").title, "Загружаем снимок");
  assert.equal(view("import").title, "Импортируем снимок");
  assert.equal(view("sync", 0, 17).title, "Ожидаем первый блок");
  assert.equal(view("sync", 123, 0).title, "Ищем подключения");
  assert.equal(view("sync", 123, 17).k, "sync");
});
