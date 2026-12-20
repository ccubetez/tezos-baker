import type { PayoutState } from "./payoutTypes";

export type Period = 7 | 30 | 60;
export type Point = { time: number; value: number };
export type Summary = {
  time: number;
  count: number;
  delegated: number;
  staked: number;
};
export type Member = {
  address: string;
  role: "delegate" | "staker" | "both";
  status: "new" | "active" | "left";
  delegated: number;
  staked: number;
  change: number | null;
  joined: number;
  history: Point[];
  due: number | null;
};
export type DirectoryStatus = {
  Enabled: boolean;
  Status:
    | "off"
    | "waiting"
    | "loading"
    | "ready"
    | "limitExceeded"
    | "storage"
    | "stale"
    | "error";
  Revision: string;
  Busy: boolean;
  CanRefresh: boolean;
};
export type Directory = {
  Network: string;
  Baker: string;
  Revision: string;
  Level: number;
  Samples: Summary[];
  Rows: {
    Address: string;
    Delegated: number;
    Staked: number;
    Joined: number;
    Role: Member["role"];
    Balances: number[];
  }[];
  Payouts?: PayoutState;
};
