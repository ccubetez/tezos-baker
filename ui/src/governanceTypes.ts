export type VoteChoice = {
  Period: number;
  Phase: string;
  Proposal: string;
  Choice: "support" | "yay" | "nay" | "pass";
};
export type GovernanceData = {
  Branch: string;
  Protocol: string;
  Address: string;
  Phase: string;
  Model: string;
  Proposal: string;
  Ballot: string;
  HeadTime: string;
  Power: string;
  Total: string;
  Yea: string;
  Nay: string;
  Pass: string;
  Level: number;
  Period: number;
  Position: number;
  Remaining: number;
  BlockDelay: number;
  Quorum: number;
  MinProposalQuorum: number;
  ProposalsLeft: number;
  Proposals: { Hash: string; Power: string }[];
  Supported: string[];
};
export type GovernanceState = {
  Status: "waiting" | "loading" | "ready" | "stale" | "error";
  Data: GovernanceData | null;
  CanVote: boolean;
  Busy: boolean;
  Pending:
    | (VoteChoice & {
        Status: "review" | "unknown" | "submitted" | "confirmed";
        Hash: string;
        CanReset: boolean;
      })
    | null;
  Problem: string;
};
