export type Repair = "node" | "dal" | "power";

export type DiagnosticCheck = {
  ID: string;
  Severity: "ok" | "info" | "warning" | "error";
  Code: string;
  Value: number;
  Fix: "" | Repair;
};

export type DiagnosticState = {
  Checked: number;
  Busy: boolean;
  Nonce: string;
  Items: DiagnosticCheck[] | null;
  Repair: "" | Repair;
  Result: "" | "started" | "recovered" | "failed" | "cancelled";
  UpdatedFrom: string;
  OctezUpdated: boolean;
};
