// Ответ контроллера содержит только данные проверяемого пакета.
// Кошелёк не принимает готовые операции или параметры контрактов.
export type Payout = {
  ID: string;
  Cycle: number;
  FeeBPS: number;
  Total: string;
  Lines: { Address: string; Amount: string }[];
};

function exact(value: unknown, fields: string[]) {
  return (
    value !== null &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    Object.keys(value).length === fields.length &&
    fields.every((k) => Object.prototype.hasOwnProperty.call(value, k))
  );
}

function positive(value: unknown): value is string {
  return (
    typeof value === "string" &&
    /^[1-9][0-9]{0,15}$/.test(value) &&
    Number.isSafeInteger(Number(value))
  );
}

export function validPayout(manager: string, p?: Payout): p is Payout {
  if (
    !p ||
    !exact(p, ["ID", "Cycle", "FeeBPS", "Total", "Lines"]) ||
    typeof p.ID !== "string" ||
    !/^[a-f0-9]{64}$/.test(p.ID) ||
    !Number.isSafeInteger(p.Cycle) ||
    p.Cycle < 0 ||
    p.Cycle > 2147483647 ||
    !Number.isSafeInteger(p.FeeBPS) ||
    p.FeeBPS < 0 ||
    p.FeeBPS > 10000 ||
    !positive(p.Total) ||
    !Array.isArray(p.Lines) ||
    !p.Lines.length ||
    p.Lines.length > 40
  )
    return false;
  const seen = new Set([manager]);
  let sum = 0n;
  for (const line of p.Lines) {
    if (
      !exact(line, ["Address", "Amount"]) ||
      typeof line.Address !== "string" ||
      !/^tz[1-4][1-9A-HJ-NP-Za-km-z]{33}$/.test(line.Address) ||
      seen.has(line.Address) ||
      !positive(line.Amount)
    )
      return false;
    seen.add(line.Address);
    sum += BigInt(line.Amount);
  }
  return sum === BigInt(p.Total);
}

// Фиксируем также порядок строк, чтобы сверка в Temple не менялась.
export function payoutIdentity(p: Payout) {
  return [
    p.ID,
    p.Cycle,
    p.FeeBPS,
    p.Total,
    p.Lines.map((r) => [r.Address, r.Amount]),
  ];
}
