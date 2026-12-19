import type { Batch, Debt } from "./payoutTypes";

const max = BigInt(Number.MAX_SAFE_INTEGER);
const positiveAmount = (v: string) =>
  /^[1-9]\d{0,15}$/.test(v) && BigInt(v) <= max;
export function parseMinimum(raw: string) {
  const match = /^(\d{1,10})(?:[,.](\d{1,6}))?$/.exec(raw.trim());
  if (!match) return null;
  const n = BigInt(match[1] + (match[2] || "").padEnd(6, "0"));
  return n <= max ? n.toString() : null;
}
export function displayMinimum(raw: string, locale: string) {
  if (!/^\d{1,16}$/.test(raw)) return "";
  const n = BigInt(raw);
  const part = (n % 1000000n).toString().padStart(6, "0").replace(/0+$/, "");
  return (
    String(n / 1000000n) + (part ? (1.1).toLocaleString(locale)[1] + part : "")
  );
}

export function validFirst(text: string, current: number) {
  return (
    /^(0|[1-9]\d{0,9})$/.test(text) &&
    Number.isSafeInteger(current) &&
    current > 0 &&
    Number(text) < current &&
    Number(text) >= current - 60
  );
}

// Для каждого перевода показываем весь накопленный долг по адресу.
export function validBatch(
  batch: Batch,
  manager: string,
  owed: Debt[],
  minimum: string,
) {
  if (
    !/^[A-Za-z0-9_-]{1,128}$/.test(batch.ID) ||
    !Array.isArray(batch.Lines) ||
    !batch.Lines.length ||
    batch.Lines.length > 40 ||
    !positiveAmount(batch.Total) ||
    !/^\d{1,16}$/.test(minimum)
  )
    return false;
  const due = new Map(owed.map((row) => [row.Address, row]));
  const seen = new Set<string>();
  let sum = 0n;
  for (const { Address, Amount } of batch.Lines) {
    const debt = due.get(Address);
    if (
      !/^tz[1-4][1-9A-HJ-NP-Za-km-z]{33}$/.test(Address) ||
      Address === manager ||
      seen.has(Address) ||
      !debt ||
      debt.Manual ||
      !Number.isSafeInteger(debt.Amount) ||
      String(debt.Amount) !== Amount ||
      !positiveAmount(Amount) ||
      BigInt(Amount) < BigInt(minimum)
    )
      return false;
    seen.add(Address);
    sum += BigInt(Amount);
  }
  return String(sum) === batch.Total;
}
