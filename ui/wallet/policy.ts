// Единицы Octez 026: миллионные доли лимита и миллиардные доли наград.
export type Policy = {
  Limit: number;
  Edge: number;
  PreviousLimit: number;
  PreviousEdge: number;
  MaxLimit: number;
  Delay: number;
};

const fields: (keyof Policy)[] = [
  "Limit",
  "Edge",
  "PreviousLimit",
  "PreviousEdge",
  "MaxLimit",
  "Delay",
];

export function validPolicy(p: Policy | undefined): p is Policy {
  return (
    !!p &&
    typeof p === "object" &&
    !Array.isArray(p) &&
    Object.keys(p).length === fields.length &&
    fields.every(
      (k) =>
        Object.prototype.hasOwnProperty.call(p, k) &&
        Number.isSafeInteger(p[k]) &&
        p[k] >= 0,
    ) &&
    p.MaxLimit > 0 &&
    p.MaxLimit <= 2_147_483_647 &&
    p.Limit <= p.MaxLimit &&
    p.PreviousLimit <= 2_147_483_647 &&
    p.Edge <= 1_000_000_000 &&
    p.PreviousEdge <= 1_000_000_000 &&
    p.Delay < 2_147_483_647 &&
    (p.Limit !== p.PreviousLimit || p.Edge !== p.PreviousEdge)
  );
}

export function samePolicy(a: Policy | undefined, b: Policy | undefined) {
  return validPolicy(a) && validPolicy(b) && fields.every((k) => a[k] === b[k]);
}

export function policyIdentity(p: Policy) {
  return fields.map((k) => p[k]);
}
