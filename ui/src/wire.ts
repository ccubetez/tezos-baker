export type StakingPolicy = {
  Limit: number;
  Edge: number;
  MaxLimit: number;
  Delay: number;
  Pending: { Limit: number; Edge: number; Cycle: number }[] | null;
  Own: string;
  External: string;
  Delegated: string;
  Stakers: number;
  Delegators: number;
};
export type Report = {
  policy?: StakingPolicy | null;
  pending: string;
  pendingCycle: number;
  pendingCount: number;
  cycle: number;
  activationLevel: number;
  activationDelay: number;
  blocksPerCycle: number;
  cyclePosition: number;
  blockDelay: number;
  headTime: string;
  forbidden: boolean;
  evidenceLevel: number;
  address: string;
  balance: string;
  staked: string;
  power: string;
  minimumPower: string;
  minimumStake: string;
  delegate: string;
  consensus: string;
  companion: string;
  next: string;
  nextKind: "attestation" | "baking" | "reserve" | "none" | "";
  nextLevel: number;
  nextRound: number;
  nextTime: number;
  dalAttested: number;
  dalAttestable: number;
  evidence: string;
  hint: string;
  level: number;
  ready: boolean;
  missed: number;
  dal: string;
};
export type LedgerState = {
  Scope: string;
  Selected: boolean;
  Busy: boolean;
  Stage: "idle" | "scan" | "review" | "authorize" | "check" | "ready" | "lost";
  Problem: string;
  Block: string;
  Index: number;
  Model: string;
  Version: string;
  Address: string;
  PublicKey: string;
  Authorized: boolean;
  Verified: boolean;
};
export type State = {
  Ledger?: LedgerState;
  Center?: import("./eventTypes").EventState;
  Governance?: import("./governanceTypes").GovernanceState;
  Delegators?: import("./delegatorTypes").DirectoryStatus;
  Diagnostics?: import("./diagnosticTypes").DiagnosticState;
  Updates?: import("./updateTypes").UpdateState;
  Watchdog?: import("./watchdogTypes").WatchdogState;
  Telegram?: import("./watchdogTypes").TelegramState;
  Payouts?: import("./payoutTypes").PayoutState;
  Dashboard: {
    Resources: { Time: number; CPU: number; Used: number; Total: number }[];
    Rewards: {
      Time: number;
      Amount: number;
      Cycle: number;
      Own: number;
      Edge: number;
      Delegated: number;
      Blocks: number;
      Attestations: number;
      DAL: number;
      Revelations: number;
      OwnStake: number | null;
      Attested: number | null;
      MissedAttestations: number | null;
      Missed: number | null;
    }[];
    RewardStatus: "off" | "loading" | "ready" | "error" | "stale" | "waiting";
    RewardTime: number;
    Updated: number;
    Started: number;
    Vote: string;
    Totals: {
      cycle: number;
      level: number;
      successful: number;
      assigned: number;
      missed: number;
    } | null;
    Counting: boolean;
  };
  Unlock: {
    Mode: "manual" | "auto" | "touch";
    Automatic: boolean;
    Biometric: boolean;
    Saved: boolean;
    Busy: boolean;
    Error: string;
    Login: boolean;
    Vote: string;
    CanEnable: boolean;
    CanLogin: boolean;
    RetryDelete: boolean;
  };
  LanguageRequired: boolean;
  Language: "ru" | "en" | "es" | "fr" | "ja";
  NetworkName: "shadownet" | "mainnet";
  Notification: string;
  PendingAction: string;
  BakerStartLevel: number;
  Config: {
    Network: string;
    Wizard: "welcome" | "new" | "existing" | "dashboard";
    WatchOnly: boolean;
    Advanced: boolean;
    PayoutFee: string;
    RemindKey: string;
    RemindCycle: number;
    Policy: "off" | "ac" | "always";
    Consent: boolean;
    Theme: string;
    FirstEvidence: string;
    Login: boolean;
    Address: string;
    Root: string;
    NodeFolder?: string;
    Resume: boolean;
  };
  Machine: {
    OS: string;
    Arch: string;
    CPU: number;
    Memory: number;
    Disk: number;
    Directory: string;
    Network: string;
    Clock: string;
  };
  Battery: { Source: string; Percent: number };
  Protection: string;
  ProtectionInfo: string;
  Version: string;
  Fresh: boolean;
  LocalNode: boolean;
  LocalServices: boolean;
  LocalKey: {
    State: "none" | "creating" | "ready" | "blocked" | "failed";
    Address: string;
    PublicKey: string;
    Message: string;
  };
  NodeError: string;
  NetworkID: string;
  Port: number;
  Phase: string;
  Task: string;
  Problem: string;
  Step: string;
  Bytes: number;
  Total: number;
  Try: number;
  Offer: {
    Kind: string;
    Title: string;
    Hash: string;
    Size: number;
    Approval: string;
    Items?:
      | { Kind: string; Title: string; Hash: string; Size: number }[]
      | null;
    SkipSnapshot?: boolean;
    Libraries: { Brew: boolean; Missing: string[] } | null;
  } | null;
  Metrics: {
    NetworkLevel: number;
    NodeBytes: number;
    Remaining: number;
    ETA: number;
    Progress: number;
    Speed: number;
    Source: string;
  };
  Node: {
    ChainID: string;
    Level: number;
    HeadTime: string;
    Synced: boolean;
    Peers: number;
    Protocol: string;
  };
  Report: Report | null;
  AccountError: string;
  DAL: string;
  DALInfo: string;
  DALPort: number;
  DALFailure: string;
  ManagedSigner: "off" | "starting" | "ready" | "failed";
  ManagedSignerInfo: string;
  Wallet: {
    Connected: boolean;
    Address: string;
    Message: string;
    Pending: string;
    PendingCycle: number;
    Cycle: number;
    Busy: boolean;
  };
  Signer: string;
  Baker: string;
  LaunchNonce: string;
  LaunchStage: "" | "node" | "dal" | "signer" | "verify" | "baker";
  LaunchError:
    | ""
    | "interrupted"
    | "timeout"
    | "signer"
    | "dal"
    | "changed"
    | "failed"
    | "cancelled";
  ServiceError: string;
  DALPeers: number;
  Events: { Time: string; Message: string }[];
};
const key = location.hash.slice(1) || sessionStorage.getItem("access") || "";
if (key) {
  sessionStorage.setItem("access", key);
  history.replaceState(null, "", "/");
}
export async function request(
  cmd?: string,
  value = "",
  withPayouts = false,
  withGovernance = false,
): Promise<State> {
  const r = await fetch(cmd ? "/api/action" : "/api/state", {
    cache: "no-store",
    redirect: "error",
    credentials: "omit",
    method: cmd ? "POST" : "GET",
    headers: {
      Authorization: "Bearer " + key,
      ...(withPayouts ? { "X-Payouts": "1" } : {}),
      ...(withGovernance ? { "X-Governance": "1" } : {}),
      "Content-Type": "application/json",
    },
    body: cmd ? JSON.stringify({ Cmd: cmd, Value: value }) : undefined,
  });
  if (r.status === 403)
    throw Error("Сеанс завершён. Откройте приложение снова.");
  const d = await r.json();
  if (!r.ok) throw Error(d.error || "Команда недоступна");
  return d;
}
export async function requestDelegators(
  signal: AbortSignal,
): Promise<import("./delegatorTypes").Directory | null> {
  const response = await fetch("/api/delegators", {
    cache: "no-store",
    redirect: "error",
    credentials: "omit",
    signal,
    headers: { Authorization: "Bearer " + key },
  });
  if (!response.ok) throw Error("delegators");
  return response.json();
}
