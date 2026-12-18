import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

// Проверяем сам скрипт из пакета. В Linux подменены только системные API JXA.
const source = readFileSync("internal/desktop/password.js", "utf8");
const first = "тестовый пример 123 🧪";
const another = "другой пример 234";
const cancel = { errorNumber: -128 };
function dialog(steps) {
  const calls = [];
  const output = [];
  const app = {
    displayDialog(text, options) {
      calls.push({ text, options });
      const step = steps.shift();
      if (typeof step === "string")
        return { buttonReturned: options.defaultButton, textReturned: step };
      if (step?.buttonReturned) return step;
      throw step;
    },
  };
  const $ = (text) => ({ dataUsingEncoding: () => Buffer.from(text) });
  $.NSFileHandle = {
    fileHandleWithStandardOutput: { writeData: (data) => output.push(data) },
  };
  const result = vm.runInNewContext(
    source + "\nrun()",
    {
      Application: { currentApplication: () => app },
      ObjC: { import() {} },
      $,
    },
    { timeout: 1000 },
  );
  assert.equal(result, undefined);
  assert.equal(app.includeStandardAdditions, true);
  assert.equal(steps.length, 0);
  assert.equal(output.length, 1);
  for (const { text, options: o } of calls) {
    assert.equal(o.hiddenAnswer, true);
    assert.equal(o.defaultAnswer, "");
    assert.equal(o.cancelButton, "Отмена");
    assert.ok(!text.includes(first) && !text.includes(another));
  }
  return { calls, bytes: output[0].toString() };
}

test("Два системных окна и подтверждённый пароль в канале Octez", () => {
  for (const pass of [
    first,
    "🔐".repeat(128),
    "x".repeat(12),
    ' %+ $() `"Тест"\\ ',
  ]) {
    const { calls, bytes } = dialog([pass, pass]);
    assert.deepEqual(
      calls.map((x) => x.options.defaultButton),
      ["Продолжить", "Создать ключ"],
    );
    assert.equal(bytes, "K" + (pass + "\n").repeat(2));
  }
});
test("Только явная отмена в одном из двух окон возвращает C", () => {
  for (const steps of [
    [cancel],
    [first, cancel],
    [{ number: -128 }],
    [{ buttonReturned: "Отмена" }],
  ])
    assert.equal(dialog(steps).bytes, "C");
});
test("Ошибка системного окна не имитирует отмену и не выдаёт текст ошибки", () => {
  for (const steps of [
    [new Error(first)],
    [first, { errorNumber: -1708 }],
    [{ buttonReturned: "другое" }],
    [{ buttonReturned: "Продолжить" }],
  ])
    assert.equal(dialog(steps).bytes, "E");
});
test("Несовпадение или недопустимая длина не отправляют первый ввод", () => {
  const fixed = dialog([first, another, another, another]);
  assert.match(fixed.calls[2].text, /не совпадают/);
  assert.equal(fixed.bytes, "K" + (another + "\n").repeat(2));
  for (const bad of [
    "",
    "x".repeat(11),
    " ".repeat(20),
    "x".repeat(129),
    first + "\n",
    first + "\0",
  ])
    assert.equal(dialog([bad, cancel]).bytes, "C");
});
