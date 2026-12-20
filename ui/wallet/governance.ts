// Параметры, показанные пользователю, фиксируются до подготовки операции.
export type VoteDraft = {
  Period: number;
  Phase: "proposal" | "exploration" | "promotion";
  Proposal: string;
  Choice: "support" | "yay" | "nay" | "pass";
};

export type Vote = VoteDraft & {
  ID: string;
  Status: "draft" | "review" | "unknown" | "submitted" | "confirmed";
  Hash: string;
  Branch: string;
  Level: number;
  Payload: string;
};

export function voteDraft({
  Period,
  Phase,
  Proposal,
  Choice,
}: VoteDraft): VoteDraft {
  return { Period, Phase, Proposal, Choice };
}

function exact(value: unknown, fields: string[]) {
  return (
    !!value &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    Object.keys(value).length === fields.length &&
    fields.every((key) => Object.prototype.hasOwnProperty.call(value, key))
  );
}

export function validDraft(v: VoteDraft) {
  return (
    exact(v, ["Period", "Phase", "Proposal", "Choice"]) &&
    Number.isInteger(v.Period) &&
    v.Period >= 0 &&
    v.Period <= 2147483647 &&
    typeof v.Proposal === "string" &&
    /^P[1-9A-HJ-NP-Za-km-z]{50}$/.test(v.Proposal) &&
    (v.Phase === "proposal"
      ? v.Choice === "support"
      : (v.Phase === "exploration" || v.Phase === "promotion") &&
        ["yay", "nay", "pass"].includes(v.Choice))
  );
}

export function validVote(v: Vote | undefined, prepared: boolean): v is Vote {
  if (
    !v ||
    !exact(v, [
      "Period",
      "Phase",
      "Proposal",
      "Choice",
      "ID",
      "Status",
      "Hash",
      "Branch",
      "Level",
      "Payload",
    ]) ||
    !validDraft(voteDraft(v)) ||
    typeof v.ID !== "string" ||
    typeof v.Branch !== "string" ||
    typeof v.Hash !== "string" ||
    typeof v.Payload !== "string"
  )
    return false;
  if (v.Status === "draft") {
    return (
      !prepared && !v.ID && !v.Branch && !v.Hash && !v.Payload && v.Level === 0
    );
  }
  if (
    !/^[A-Z2-7]{26}$/.test(v.ID) ||
    !/^B[1-9A-HJ-NP-Za-km-z]{50}$/.test(v.Branch) ||
    !Number.isInteger(v.Level) ||
    v.Level < 1 ||
    v.Level > 2147483647
  )
    return false;
  if (v.Status === "review") {
    return (
      !v.Hash &&
      (prepared
        ? v.Payload.length === (v.Choice === "support" ? 190 : 184)
        : v.Payload === "")
    );
  }
  return (
    !prepared &&
    !v.Payload &&
    ["unknown", "submitted", "confirmed"].includes(v.Status) &&
    /^o[1-9A-HJ-NP-Za-km-z]{50}$/.test(v.Hash)
  );
}
