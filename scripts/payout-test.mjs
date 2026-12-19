import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["ui/src/payoutMath.ts"],
  bundle: true,
  format: "esm",
  write: false,
});
const { parseMinimum, displayMinimum, validFirst, validBatch } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);

test("Порог выплаты не теряет микротезы при вводе и смене локали", () => {
  for (const lang of ["en-US", "ru-RU", "es-ES", "fr-FR", "ja-JP"]) {
    for (const amount of ["0", "1", "1250000", "9007199254740991"]) {
      assert.equal(parseMinimum(displayMinimum(amount, lang)), amount);
    }
  }
  for (const invalid of [
    "",
    "-2",
    "1.0000001",
    "1e5",
    "10 000",
    "NaN",
    "9007199254.740992",
    "0,0.2",
  ])
    assert.equal(parseMinimum(invalid), null);
  assert.equal(parseMinimum("0,000001"), "1");
});

test("Начисления можно начать с одного из 60 завершённых циклов", () => {
  for (const [text, now, result] of [
    ["0", 1, true],
    ["0", 0, false],
    ["60", 120, true],
    ["59", 120, false],
    ["119", 120, true],
    ["120", 120, false],
    ["120", 121, true],
    ["01", 2, false],
    ["1.2", 2, false],
  ])
    assert.equal(validFirst(text, now), result);
});

const manager = "tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY";
const recipient = "tz1PNv89mrNEwFfiUC2kfBNPqw3UmsgstcEX";
const line = { Address: recipient, Amount: "1500000" };
const batch = { ID: "a2", Total: line.Amount, Lines: [line] };
const debt = { Address: recipient, Amount: 1500000, Manual: false };
test("Пакет совпадает с непогашенными начислениями и не включает договоры KT1", () => {
  assert.ok(validBatch(batch, manager, [debt], "1500000"));
  for (const bad of [
    { ID: "" },
    { Total: "1500001" },
    { Lines: [line, line], Total: "3000000" },
    { Lines: [] },
    { Lines: [{ ...line, Amount: "1.5" }] },
  ])
    assert.equal(validBatch({ ...batch, ...bad }, manager, [debt], "0"), false);
  for (const address of [
    manager,
    "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton",
    "oops",
  ])
    assert.equal(
      validBatch(
        { ...batch, Lines: [{ ...line, Address: address }] },
        manager,
        [{ ...debt, Address: address }],
        "0",
      ),
      false,
    );
  assert.equal(validBatch(batch, manager, [debt], "1500001"), false);
  for (const bad of [[], [{ ...debt, Amount: 1 }], [{ ...debt, Manual: true }]])
    assert.equal(validBatch(batch, manager, bad, "0"), false);
});
