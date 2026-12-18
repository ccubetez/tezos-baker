import { test } from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";
const { outputFiles } = await build({
  entryPoints: ["ui/wallet/amount.ts"],
  write: false,
  format: "esm",
  bundle: true,
});
const { mutez, xtz } = await import(
  "data:text/javascript;base64," +
    Buffer.from(outputFiles[0].contents).toString("base64")
);
test("Temple · XTZ converted without rounding", () => {
  for (const [s, n] of [
    ["0,000001", "1"],
    ["0.000010", "10"],
    [" 1 ", "1000000"],
    ["6000", "6000000000"],
    ["9329.999216", "9329999216"],
    ["9007199254.740991", "9007199254740991"],
  ]) {
    assert.equal(mutez(s), n);
    assert.equal(mutez(xtz(n).replace(" XTZ", "").replace(/\s/g, "")), n);
  }
  assert.equal(xtz("0"), "0 XTZ");
});
test("Temple · reject ambiguous inputs", () => {
  for (const s of [
    "",
    "0",
    "0,0",
    "00.1",
    ".9",
    "0.",
    "1e5",
    "1,0.2",
    "2 000",
    "-1",
    "+1",
    "0.0000001",
    "9007199254.740992",
    "0xFF",
    "NaN",
    "∞",
    "2X",
  ])
    assert.equal(mutez(s), "", s);
});
