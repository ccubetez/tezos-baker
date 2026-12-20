import { useState, useEffect, useLayoutEffect, useRef } from "react";
import {
  ArrowRight,
  ArrowUpRight,
  BookOpenCheck,
  Check,
  CheckCircle2,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  CircleMinus,
  CircleX,
  Clock3,
  Copy,
  FileCheck2,
  Info,
  Landmark,
  Layers3,
  LoaderCircle,
  RefreshCw,
  Scale,
  Server,
  Vote,
  Wallet,
  X,
} from "lucide-react";
import { fresh } from "./wizardFlow";
import { syncedNetwork } from "./QuickLaunch";
import { formatXTZ } from "./policyMath";
import { desktopFormat, type Language } from "./ru";
import type { State } from "./wire";
import type {
  GovernanceData,
  GovernanceState,
  VoteChoice,
} from "./governanceTypes";
import { governanceLabels } from "./governanceLocales";
import {
  ballots,
  balloting,
  isBallot,
  matches,
  phases,
  power,
  progress,
  results,
  share,
  threshold,
  timeLeft,
  voteAvailable,
  voteIntent,
  type Ballot,
  type Phase,
} from "./governanceMath";
import "./governance.css";

type Props = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
  go: (page: number) => void;
};
type Pending = NonNullable<GovernanceState["Pending"]>;
const choiceIcons = { yay: CircleCheck, nay: CircleX, pass: CircleMinus };
const phaseIcons = {
  proposal: Layers3,
  exploration: BookOpenCheck,
  cooldown: Clock3,
  promotion: Vote,
  adoption: FileCheck2,
};

function format(lang: Language) {
  const t = governanceLabels(lang),
    { locale, count } = desktopFormat(lang);
  const local = (value: number, digits: number) =>
    value.toLocaleString(locale, {
      style: "percent",
      maximumFractionDigits: digits,
    });
  function percent(value: number | null, digits = 2) {
    if (value === null) return "—";
    const min = 10 ** (-digits - 2);
    if (value > 0 && value < min) return "<" + local(min, digits);
    if (value < 1 && value > 1 - min) return ">" + local(1 - min, digits);
    return local(value, digits);
  }
  function duration(seconds: number | null) {
    if (seconds === null) return "—";
    const days = Math.floor(seconds / 86400),
      hours = Math.floor(seconds / 3600) % 24,
      minutes = Math.floor(seconds / 60) % 60;
    const tail = minutes + " " + t.minute;
    return days
      ? days + " " + t.day + " " + hours + " " + t.hour + " " + tail
      : (hours ? hours + " " + t.hour + " " : "") +
          (minutes || hours ? tail + " " : "") +
          (seconds % 60) +
          " " +
          t.second;
  }
  return {
    t,
    count,
    percent,
    duration,
    amount: (raw: string) => formatXTZ(power(raw), locale),
    choice: (c: VoteChoice["Choice"]) => (c === "yay" ? t.yea : t[c]),
  };
}
type Words = ReturnType<typeof format>;
type DataProps = { d: GovernanceData; f: Words };

function Code({ value, f }: { value: string; f: Words }) {
  const [copied, set] = useState(false);
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    if (copied) {
      const id = setTimeout(() => set(false), 1800);
      return () => clearTimeout(id);
    }
  }, [copied]);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      set(true);
    } catch {
      if (ref.current) getSelection()?.selectAllChildren(ref.current);
    }
  }
  const label = copied ? f.t.copied : f.t.copy;
  return (
    <span className="gv-code">
      <code ref={ref}>{value || "—"}</code>
      {value && (
        <button
          type="button"
          className="gv-plain"
          title={label}
          aria-label={label}
          onClick={copy}
        >
          {copied ? <Check /> : <Copy />}
        </button>
      )}
    </span>
  );
}

function Summary({
  d,
  f,
  now,
  network,
  phase,
}: { now: number; network: string; phase: Phase } & DataProps) {
  const { t } = f;
  const Icon = phaseIcons[phase];
  const flow = phases(d);
  const elapsed = progress(d);
  return (
    <section className="gv-hero">
      <div className="gv-hero-body">
        <div>
          <div className="gv-eyebrow">
            <Icon /> {network} <i /> {t.period} {d.Period}
          </div>
          <h2 data-testid="governance-phase">{t[phase]}</h2>
          <p>{t[(phase + "Hint") as `${Phase}Hint`]}</p>
        </div>
        <div className="gv-clock">
          <div>
            <Clock3 />
            {t.timeLeft}
          </div>
          <strong>{f.duration(timeLeft(d, now))}</strong>
          <div
            className="gv-timer"
            role="progressbar"
            aria-label={t.periodProgress}
            aria-valuenow={
              elapsed === null ? undefined : Math.floor(elapsed * 100)
            }
          >
            <span style={{ width: 100 * (elapsed ?? 0) + "%" }} />
          </div>
          <div className="gv-between">
            <span>{t.blocksLeft}</span>
            <b data-testid="governance-remaining">{f.count(d.Remaining)}</b>
          </div>
        </div>
      </div>
      {flow.length > 1 && (
        <ol className="gv-steps" data-testid="governance-steps">
          {flow.map((p, i) => (
            <li
              key={p}
              aria-current={p === phase ? "step" : undefined}
              className={i < flow.indexOf(phase) ? "gv-done" : ""}
            >
              <b>{i < flow.indexOf(phase) ? <Check /> : i + 1}</b>
              <span>{t[p]}</span>
              {i < flow.length - 1 && <ChevronRight />}
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function Bar({
  value,
  target,
}: {
  value: number | null;
  target?: number | null;
}) {
  return (
    <div className="gv-bar" aria-hidden="true">
      <span style={{ width: 100 * (value ?? 0) + "%" }} />
      {target != null && <i style={{ left: target * 100 + "%" }} />}
    </div>
  );
}

function BallotResults({ d, f }: DataProps) {
  const { t } = f;
  const tally = results(d);
  const metrics = [
    ["participation", "quorum", threshold(d.Quorum)],
    ["approval", "supermajority", 0.8],
  ] as const;
  return (
    <section className="panel gv-card">
      <h2>
        <Scale />
        {t.results}
      </h2>
      <div className="gv-proposal" data-testid="governance-proposal">
        <small>{t.proposalHash}</small>
        <Code value={d.Proposal} f={f} />
      </div>
      <div className="gv-votes" aria-hidden="true">
        {ballots.map((c) => (
          <span
            key={c}
            className={"gv-" + c}
            style={{ width: (tally?.distribution[c] ?? 0) * 100 + "%" }}
          />
        ))}
      </div>
      {ballots.map((c) => (
        <div key={c} className={"gv-count gv-" + c}>
          <span>
            <i />
            {f.choice(c)}
          </span>
          <span>
            {tally
              ? f.amount(c === "yay" ? d.Yea : c === "nay" ? d.Nay : d.Pass)
              : "—"}
          </span>
          <strong>{f.percent(tally?.distribution[c] ?? null)}</strong>
        </div>
      ))}
      <div className="gv-metrics">
        {metrics.map(([key, label, limit]) => (
          <div key={key} className={"gv-" + key}>
            <small>{t[key]}</small>
            <strong data-testid={"governance-" + key}>
              {f.percent(tally?.[key] ?? null)}
            </strong>
            <Bar value={tally?.[key] ?? null} target={limit} />
            <small>
              {t[label]} <b>{f.percent(limit)}</b>
            </small>
          </div>
        ))}
      </div>
      <p className="gv-hint">
        <Info />
        {t.passHint}
      </p>
    </section>
  );
}

type Review = (vote: VoteChoice) => void;
function Proposals({
  d,
  f,
  enabled,
  review,
}: DataProps & { enabled: boolean; review: Review }) {
  const { t } = f;
  const target = threshold(d.MinProposalQuorum),
    rows = d.Proposals ?? [];
  return (
    <section className="panel gv-card">
      <div className="gv-between">
        <h2>
          <Layers3 />
          {t.proposals} <span className="gv-tag">{rows.length}</span>
        </h2>
        <small>
          {t.threshold} <b>{f.percent(target)}</b>
        </small>
      </div>
      {!rows.length && (
        <div className="gv-empty">
          <Layers3 />
          <h3>{t.noProposals}</h3>
        </div>
      )}
      {rows.map((row) => {
        const v: VoteChoice = {
          Phase: d.Phase,
          Period: d.Period,
          Proposal: row.Hash,
          Choice: "support",
        };
        const ratio = share(power(row.Power), power(d.Total));
        const done = d.Supported?.includes(row.Hash);
        return (
          <div
            className="gv-item"
            key={row.Hash}
            data-testid="governance-proposal"
          >
            <Code value={row.Hash} f={f} />
            <div className="gv-between">
              <div className="gv-support">
                <div className="gv-between">
                  <strong>{f.percent(ratio)}</strong>
                  <small>{f.amount(row.Power)}</small>
                </div>
                <Bar value={ratio} target={target} />
              </div>
              {done ? (
                <span className="gv-tag gv-good">
                  <Check />
                  {t.supported}
                </span>
              ) : (
                <button
                  data-testid="governance-support"
                  aria-haspopup="dialog"
                  disabled={!enabled || !matches(d, v)}
                  onClick={() => review(v)}
                >
                  {t.support}
                  <ArrowRight />
                </button>
              )}
            </div>
          </div>
        );
      })}
      <p className="gv-hint">
        <Info />
        {t.proposalRule}
      </p>
    </section>
  );
}

function Quiet({ d, f, go }: DataProps & Pick<Props, "go">) {
  return (
    <section className="panel gv-card">
      <h2>
        <FileCheck2 />
        {f.t.proposalHash}
      </h2>
      <div className="gv-proposal" data-testid="governance-proposal">
        <Code value={d.Proposal} f={f} />
      </div>
      <p className="gv-hint">
        <Info />
        {f.t.hashHint}
      </p>
      {d.Phase === "adoption" && (
        <button className="primary gv-updates" onClick={() => go(7)}>
          {f.t.updates}
          <ArrowRight />
        </button>
      )}
    </section>
  );
}

function Choices({
  d,
  f,
  enabled,
  review,
}: DataProps & { enabled: boolean; review: Review }) {
  const [pick, set] = useState<Ballot | null>(null);
  const v: VoteChoice | null = pick
    ? { Period: d.Period, Phase: d.Phase, Proposal: d.Proposal, Choice: pick }
    : null;
  return (
    <div className="gv-choices">
      <h3>{f.t.choose}</h3>
      <div role="group" aria-label={f.t.choose}>
        {ballots.map((c) => {
          const Icon = choiceIcons[c];
          return (
            <button
              key={c}
              className={"gv-" + c}
              aria-pressed={pick === c}
              disabled={!enabled}
              data-testid={"governance-" + c}
              onClick={() => set(c)}
            >
              <Icon />
              {f.choice(c)}
            </button>
          );
        })}
      </div>
      <button
        className="primary"
        data-testid="governance-review"
        aria-haspopup="dialog"
        disabled={!enabled || !v || !matches(d, v)}
        onClick={() => v && review(v)}
      >
        {f.t.review}
        <ArrowRight />
      </button>
    </div>
  );
}

function Receipt({
  a,
  f,
  reset,
  busy,
}: {
  a: Pending;
  f: Words;
  reset: () => void;
  busy: boolean;
}) {
  const confirmed = a.Status === "confirmed";
  const { t } = f;
  const status = a.Status === "review" ? t.reviewPending : t[a.Status];
  return (
    <div className="gv-receipt" data-testid="governance-operation">
      <p className={confirmed ? "gv-positive" : "gv-note"}>
        {confirmed ? <CheckCircle2 /> : <Clock3 />}
        {status}
      </p>
      <b>
        {t.period} {a.Period} · {f.choice(a.Choice)}
      </b>
      <small>{t.proposalHash}</small>
      <Code value={a.Proposal} f={f} />
      {a.Hash && (
        <>
          <small>{t.operation}</small>
          <Code value={a.Hash} f={f} />
        </>
      )}
      {a.CanReset && !confirmed && (
        <button
          onClick={reset}
          disabled={busy}
          data-testid="governance-reset"
          aria-haspopup="dialog"
        >
          {t.reset}
        </button>
      )}
    </div>
  );
}

function Account({
  d,
  f,
  g,
  enabled,
  reason,
  busy,
  review,
  go,
  reset,
  opened,
}: DataProps & {
  g: GovernanceState;
  enabled: boolean;
  reason: string;
  review: Review;
  reset: () => void;
  opened: boolean;
} & Pick<Props, "busy" | "go">) {
  const { t } = f;
  const active = balloting(d.Phase),
    vote = isBallot(d.Ballot) ? d.Ballot : null;
  const waiting = g.Pending && g.Pending.Status !== "confirmed";
  const ratio = share(power(d.Power), power(d.Total));
  return (
    <section className="panel gv-card gv-account">
      <div className="gv-between">
        <h2>
          <Vote />
          {t.yourVote}
        </h2>
        {enabled && (
          <span className="gv-tag gv-good">
            <Check />
            {t.ready}
          </span>
        )}
        {!active && d.Phase !== "proposal" && (
          <span className="gv-tag">{t.closed}</span>
        )}
      </div>
      {d.Address && (
        <>
          <div className="gv-power">
            <small>{t.votingPower}</small>
            <strong data-testid="governance-power">{f.amount(d.Power)}</strong>
            <span>
              {t.networkShare} · {f.percent(ratio, 5)}
            </span>
          </div>
          <div className="gv-baker">
            <Wallet />
            <Code value={d.Address} f={f} />
          </div>
          <small>{t.weightHint}</small>
          {d.Phase === "proposal" && d.ProposalsLeft >= 0 && (
            <div className="gv-between gv-left">
              <span>{t.remaining}</span>
              <b>{d.ProposalsLeft}</b>
            </div>
          )}
        </>
      )}
      {active && vote && (
        <p className="gv-positive">
          <CheckCircle2 />
          {t.voted} · {f.choice(vote)}
        </p>
      )}
      {reason && !vote && !waiting && (
        <p className="gv-note">
          <Info />
          {reason}
        </p>
      )}
      {!d.Address && (
        <button onClick={() => go(2)}>
          {t.setup}
          <ArrowRight />
        </button>
      )}
      {active && !vote && !waiting && d.Address && (
        <Choices
          key={[d.Period, d.Phase, d.Proposal].join(":")}
          d={d}
          f={f}
          enabled={enabled && !busy}
          review={review}
        />
      )}
      {opened && !g.Pending && !vote && (
        <p className="gv-hint" role="status">
          <Info />
          {t.saved}
        </p>
      )}
      {g.Pending && <Receipt a={g.Pending} f={f} reset={reset} busy={busy} />}
    </section>
  );
}
type Draft = {
  vote: VoteChoice;
  network: string;
  address: string;
  protocol: string;
  reset?: Pending;
};

function ReviewDialog({
  draft,
  f,
  disabled,
  busy,
  cancel,
  confirm,
}: {
  draft: Draft;
  f: Words;
  disabled: boolean;
  busy: boolean;
  cancel: () => void;
  confirm: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const el = ref.current!;
    el.showModal();
    return () => el.close();
  }, []);
  const { t } = f;
  const { network, address, vote, reset } = draft;
  const mainnet = network === "mainnet";
  const title = reset ? t.reset : t.review;
  const phase = phases({ Phase: vote.Phase, Model: "" })[0];
  return (
    <dialog
      ref={ref}
      aria-label={title}
      className="gv-modal"
      data-testid="governance-dialog"
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) cancel();
      }}
    >
      <div className="gv-between">
        <h2>{title}</h2>
        <button
          className="gv-plain"
          disabled={busy}
          onClick={cancel}
          aria-label={t.close}
        >
          <X />
        </button>
      </div>
      <div className="gv-decision">
        <span>
          <Vote />
          {f.choice(vote.Choice)}
        </span>
        <b>{mainnet ? "Mainnet" : "Shadownet"}</b>
      </div>
      <dl>
        <dt>{t.period}</dt>
        <dd>
          {vote.Period} · {phase ? t[phase] : "—"}
        </dd>
        <dt>{t.baker}</dt>
        <dd>
          <Code value={address} f={f} />
        </dd>
        <dt>{t.proposalHash}</dt>
        <dd>
          <Code value={vote.Proposal} f={f} />
        </dd>
        {reset?.Hash && (
          <>
            <dt>{t.operation}</dt>
            <dd>
              <Code value={reset.Hash} f={f} />
            </dd>
          </>
        )}
      </dl>
      <p>{reset ? t.resetHint : t.reviewHint}</p>
      {disabled ? (
        <p className="gv-note" role="alert">
          <CircleAlert />
          {t.changed}
        </p>
      ) : (
        !reset &&
        mainnet && (
          <p className="gv-note">
            <CircleAlert />
            {t.mainnet}
          </p>
        )
      )}
      <div className="gv-actions">
        <button
          data-testid="governance-cancel"
          disabled={busy}
          onClick={cancel}
        >
          {t.cancel}
        </button>
        <button
          className="primary"
          data-testid="governance-confirm"
          disabled={busy || disabled}
          onClick={confirm}
        >
          {reset ? (
            t.reset
          ) : (
            <>
              {t.sign}
              <ArrowUpRight />
            </>
          )}
        </button>
      </div>
    </dialog>
  );
}

function lockedReason(g: GovernanceState, f: Words, s: State) {
  const { t } = f,
    d = g.Data;
  if (!d) return "";
  if (!d.Address) return t.noAddress;
  if (!balloting(d.Phase) && d.Phase !== "proposal") return "";
  if (s.Config.WatchOnly || g.Problem === "watch") return t.watchOnly;
  if (g.Problem === "unsupported") return t.unsupported;
  if (g.Problem === "storage") return t.storage;
  if (g.Problem === "closing" || d.Remaining <= 1) return t.tooLate;
  if (g.Problem === "address" || !d.Address.startsWith("tz1"))
    return t.unsupportedAddress;
  if (g.Problem === "busy") return t.locked;
  if (power(d.Power) === 0n) return t.noPower;
  if (d.Phase === "proposal" && d.ProposalsLeft === 0) return t.closed;
  if (
    d.Phase === "proposal" &&
    !g.Problem &&
    !d.Proposals?.some((p) => !d.Supported?.includes(p.Hash))
  )
    return "";
  return t.notReady;
}
export function Governance({ s, busy, send, go }: Props) {
  const [now, tick] = useState(Date.now);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [opened, markOpened] = useState("");
  const sending = useRef(false);
  useEffect(() => {
    const id = setInterval(() => tick(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  const f = format(s.Language),
    { t } = f;
  const g = s.Governance;
  const { Network: network, Address: address } = s.Config;
  const profile = {
    network,
    address,
    protocol: s.Node.Protocol,
    synced:
      syncedNetwork(s) &&
      network === s.NetworkName &&
      fresh(s.Node.HeadTime, Date.now()),
    watch: s.Config.WatchOnly,
  };
  const d = g?.Data && g.Data.Address === address ? g.Data : null;
  const flow = d ? phases(d) : [];
  const phase = flow.find((p) => p === d?.Phase);
  const status = g?.Status ?? "loading";
  const visible = !!(d && phase);
  const stale =
    status === "ready" &&
    (!visible || !profile.synced || !d || !fresh(d.HeadTime, Date.now()));
  const enabled = !!(g && voteAvailable(g, profile, Date.now()));
  const current = d
    ? [d.Protocol, d.Period, d.Phase, d.Proposal].join(":")
    : "";
  useEffect(() => {
    if (!opened) return;
    if (opened !== current || g?.Pending?.Status === "review") {
      markOpened("");
      return;
    }
    const timer = setTimeout(() => markOpened(""), 120000);
    return () => clearTimeout(timer);
  }, [opened, current, g?.Pending?.Status]);
  const base = { network, address, protocol: profile.protocol };
  function order() {
    if (
      !draft ||
      !g ||
      draft.network !== network ||
      draft.address !== address ||
      draft.protocol !== profile.protocol
    )
      return null;
    const pending = g.Pending;
    if (draft.reset) {
      if (
        !pending?.CanReset ||
        pending.Status === "confirmed" ||
        pending.Period !== draft.reset.Period ||
        pending.Hash !== draft.reset.Hash ||
        pending.Proposal !== draft.reset.Proposal ||
        pending.Choice !== draft.reset.Choice ||
        status !== "ready" ||
        stale ||
        !profile.synced ||
        profile.watch ||
        g.Busy
      )
        return null;
      return [network, address, pending.Period, pending.Hash].join(":");
    }
    return voteIntent(g, profile, draft.vote, Date.now());
  }
  async function confirm() {
    const value = order();
    if (!value || !draft || busy || sending.current) return;
    sending.current = true;
    try {
      if (await send(draft.reset ? "governanceReset" : "openTemple", value)) {
        markOpened(draft.reset ? "" : current);
      }
      setDraft(null);
    } finally {
      sending.current = false;
    }
  }
  const review = (vote: VoteChoice) => {
    if (g && voteIntent(g, profile, vote, Date.now()))
      setDraft({ ...base, vote });
  };
  const refresh = (
    <button
      type="button"
      className="gv-refresh"
      disabled={busy || !g || g.Busy || status === "waiting"}
      data-testid="governance-refresh"
      onClick={() => send("governanceRefresh")}
    >
      <RefreshCw className={g?.Busy ? "gv-spin" : ""} />
      {t.refresh}
    </button>
  );
  return (
    <div className="gov" data-testid="governance-page">
      {!d || !phase || !g ? (
        <div className="panel gv-empty gv-placeholder">
          {status === "loading" ? (
            <LoaderCircle className="gv-spin" />
          ) : (
            <Landmark />
          )}
          <h3>{status === "ready" ? t.error : t[status]}</h3>
          <p>{t.subtitle}</p>
          {status === "waiting" ? (
            <button className="primary" onClick={() => go(0)}>
              {t.overview}
              <ArrowRight />
            </button>
          ) : (
            status !== "loading" && refresh
          )}
        </div>
      ) : (
        <>
          {status !== "ready" || stale ? (
            <p role="status" className="gv-note">
              <CircleAlert />
              {status === "ready" ? t.stale : t[status]}
            </p>
          ) : null}
          <Summary
            d={d}
            f={f}
            phase={phase}
            now={now}
            network={network === "mainnet" ? "Mainnet" : "Shadownet"}
          />
          <div className="gv-grid">
            {phase === "proposal" ? (
              <Proposals
                d={d}
                f={f}
                enabled={enabled && !busy}
                review={review}
              />
            ) : balloting(phase) ? (
              <BallotResults d={d} f={f} />
            ) : (
              <Quiet d={d} f={f} go={go} />
            )}
            <Account
              d={d}
              f={f}
              g={g}
              enabled={enabled}
              reason={
                enabled || status !== "ready" || stale
                  ? ""
                  : lockedReason(g, f, s)
              }
              busy={busy}
              go={go}
              review={review}
              opened={current === opened}
              reset={() => {
                if (g.Pending?.CanReset)
                  setDraft({ ...base, vote: g.Pending, reset: g.Pending });
              }}
            />
          </div>
          <div className="gv-between gv-source">
            <small>
              <Server />
              {t.local} · {t.block} {f.count(d.Level)}
            </small>
            {refresh}
          </div>
          <small className="gv-subtitle">{t.subtitle}</small>
        </>
      )}
      {draft && (
        <ReviewDialog
          draft={draft}
          f={f}
          disabled={!order()}
          busy={busy}
          cancel={() => setDraft(null)}
          confirm={confirm}
        />
      )}
    </div>
  );
}
