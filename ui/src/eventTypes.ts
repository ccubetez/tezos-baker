export const eventKinds = [
  "baked",
  "rewards",
  "delegator",
  "vote",
  "missed",
  "stopped",
  "disk",
  "octez",
  "activation",
  "payout",
  "summary",
] as const;
export type EventKind = (typeof eventKinds)[number];
export type CalendarKind =
  | "attestation"
  | "baking"
  | "reserve"
  | "cycle"
  | "vote"
  | "activation"
  | "payout";
export type CalendarItem = {
  Kind: CalendarKind;
  Time: number; // estimated unix seconds, 0 if no ETA
  Level: number; // 0 unavailable
  Value: number; // cycle number, round, voting period, otherwise 0
};
export type EventItem = {
  ID: number;
  Kind: EventKind;
  Time: number;
  Value: number; // baked level, number missed/new delegators, voting period, rewards cycle, disk GiB left, otherwise 0
  Read: boolean;
};
export type DayReport = {
  Date: string; // local YYYY-MM-DD or empty
  Observed: number; // seconds observed by app
  Running: number; // seconds baker running
  Baked: number; // -1 when unavailable
  Attested: number; // -1 unavailable
  Missed: number; // -1 unavailable
  Rewards: number; // mutez of cycles ending on that day, -1 if unavailable
  Delegators: number; // last known count for the day, -1 unavailable
  Joined: number; // new delegators observed, -1 unavailable
};
export type EventState = {
  Scope: string; // opaque profile token for actions
  Status: "waiting" | "ready" | "loading" | "stale" | "error";
  Problem: "" | "storage" | "notify";
  Testing: boolean;
  Tested: boolean;
  Native: boolean;
  Enabled: EventKind[]; // system categories
  PayoutAt: number; // next manual payout review reminder, unix seconds or 0
  PayoutDays: number; // 0 one-time, 1,7,14,30
  Calendar: CalendarItem[];
  Items: EventItem[]; // most recent first
  Unread: number;
  Today: DayReport;
  Yesterday: DayReport;
  Phase: string; // raw RPC e.g. exploration
  Proposal: string;
  Readiness: "none" | "unknown" | "ready" | "upgrade";
  Updated: number; // schedule head timestamp, unix
};
