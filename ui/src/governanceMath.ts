import type {
  GovernanceData,
  GovernanceState,
  VoteChoice,
} from "./governanceTypes";
import { fresh } from "./wizardFlow";

const full = [
  "proposal",
  "exploration",
  "cooldown",
  "promotion",
  "adoption",
] as const;
const compact = ["proposal", "promotion", "adoption"] as const;
export type Phase = (typeof full)[number];
export const ballots = ["yay", "nay", "pass"] as const;
export type Ballot = (typeof ballots)[number];
export const isBallot = (value: string): value is Ballot =>
  ballots.some((b) => b === value);
export const balloting = (phase: string) =>
  phase === "exploration" || phase === "promotion";

export function phases({
  Phase,
  Model,
}: Pick<GovernanceData, "Phase" | "Model">): readonly Phase[] {
  if (!full.some((p) => p === Phase)) return [];
  if (Model === "full") return full;
  if (Model === "compact")
    return compact.some((p) => p === Phase) ? compact : [];
  // Не угадываем следующие этапы, если узел не сообщил схему.
  return [Phase as Phase];
}

const exact = (n: number) => Number.isSafeInteger(n) && n >= 0;
export const power = (value: string) =>
  typeof value === "string" && /^(0|[1-9]\d{0,18})$/.test(value)
    ? BigInt(value)
    : null;

export function threshold(bps: number) {
  return exact(bps) && bps <= 10000 ? bps / 10000 : null;
}

// Доли для интерфейса. Не объявляем исход голосования до смены периода.
export function share(part: bigint | null, total: bigint | null) {
  return !total || part === null || part < 0n || part > total
    ? null
    : Number(part) / Number(total);
}

export function results(
  d: Pick<GovernanceData, "Yea" | "Nay" | "Pass" | "Total">,
) {
  const yes = power(d.Yea),
    no = power(d.Nay),
    pass = power(d.Pass),
    total = power(d.Total);
  if (yes === null || no === null || pass === null) return null;
  const votes = yes + no + pass;
  if (total !== null && votes > total) return null;
  // Воздержавшиеся влияют только на явку.
  return {
    participation: share(votes, total),
    approval: share(yes, yes + no),
    distribution: {
      yay: share(yes, votes),
      nay: share(no, votes),
      pass: share(pass, votes),
    },
  };
}

export function timeLeft(
  d: Pick<GovernanceData, "HeadTime" | "Remaining" | "BlockDelay">,
  now: number,
) {
  if (
    !fresh(d.HeadTime, now) ||
    !exact(d.Remaining) ||
    !exact(d.BlockDelay) ||
    d.BlockDelay === 0
  )
    return null;
  const seconds =
    Math.ceil((Date.parse(d.HeadTime) - now) / 1000) +
    d.Remaining * d.BlockDelay;
  return Number.isSafeInteger(seconds) && seconds > 0 && d.Remaining > 0
    ? seconds
    : null;
}

export function progress(d: Pick<GovernanceData, "Position" | "Remaining">) {
  if (!exact(d.Position) || !exact(d.Remaining)) return null;
  // Позиция начинается с нуля, текущий блок уже получен.
  return (d.Position + 1) / (d.Position + 1 + d.Remaining);
}

type Ready = {
  network: string;
  address: string;
  protocol: string;
  synced: boolean;
  watch: boolean;
};
export function voteAvailable(g: GovernanceState, profile: Ready, now: number) {
  const d = g.Data;
  return !!(
    d &&
    g.CanVote &&
    g.Status === "ready" &&
    !g.Busy &&
    !g.Problem &&
    (!g.Pending || g.Pending.Status === "confirmed") &&
    profile.synced &&
    !profile.watch &&
    (profile.network === "shadownet" || profile.network === "mainnet") &&
    d.Address === profile.address &&
    /^tz1[1-9A-HJ-NP-Za-km-z]{33}$/.test(profile.address) &&
    d.Protocol === profile.protocol &&
    d.Protocol &&
    phases(d).length &&
    fresh(d.HeadTime, now) &&
    exact(d.Period) &&
    exact(d.Remaining) &&
    d.Remaining > 1 &&
    power(d.Power) &&
    (d.Phase === "proposal"
      ? d.ProposalsLeft > 0
      : balloting(d.Phase) && d.Ballot === "")
  );
}

// При повторной проверке модального окна выбор сравнивается с новым снимком.
export function matches(d: GovernanceData, v: VoteChoice) {
  if (
    d.Phase !== v.Phase ||
    d.Period !== v.Period ||
    !/^P[1-9A-HJ-NP-Za-km-z]{50}$/.test(v.Proposal)
  )
    return false;
  if (d.Phase === "proposal") {
    return (
      v.Choice === "support" &&
      d.ProposalsLeft > 0 &&
      !!d.Proposals?.some((row) => row.Hash === v.Proposal) &&
      !d.Supported?.includes(v.Proposal)
    );
  }
  return (
    balloting(d.Phase) &&
    isBallot(v.Choice) &&
    d.Ballot === "" &&
    v.Proposal === d.Proposal
  );
}

export function voteIntent(
  g: GovernanceState,
  profile: Ready,
  v: VoteChoice,
  now: number,
) {
  if (!g.Data || !voteAvailable(g, profile, now) || !matches(g.Data, v))
    return null;
  return [
    "governance",
    profile.network,
    profile.address,
    v.Period,
    v.Phase,
    v.Proposal,
    v.Choice,
  ].join(":");
}
