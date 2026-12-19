export type Share = {
  Address: string;
  Delegated: number;
  Gross: number;
  Fee: number;
  Net: number;
  Manual: boolean;
};
export type Split = {
  Cycle: number;
  FeeBPS: number;
  Pool: number;
  Own: number;
  Gross: number;
  Fee: number;
  Net: number;
  Rows: Share[] | null;
};
export type Debt = { Address: string; Amount: number; Manual: boolean };
export type Transfer = { Address: string; Amount: string };
export type Batch = {
  ID: string;
  Status:
    | "draft"
    | "review"
    | "submitted"
    | "unknown"
    | "rejected"
    | "paid"
    | "dismissed"
    | "failed";
  Hash: string;
  Total: string;
  Cycle: number;
  FeeBPS: number;
  Created: number;
  Lines: Transfer[];
};
export type PayoutState = {
  Enabled: boolean;
  Minimum: string;
  Start: number;
  Busy: boolean;
  Ready: boolean;
  Problem: string;
  Cycles: Split[] | null;
  Batches: Batch[] | null;
  Due: Debt[] | null;
  Next: Batch | null;
  Pending: Batch | null;
};
export type TableView = "split" | "due" | "history";
