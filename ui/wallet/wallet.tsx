import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  ArrowUpRight,
  Check,
  CheckCircle2,
  ChevronRight,
  Clock3,
  Coins,
  Copy,
  Globe2,
  KeyRound,
  LoaderCircle,
  LockKeyhole,
  RefreshCw,
  ShieldCheck,
  TriangleAlert,
  Wallet,
  X,
} from "lucide-react";
import {
  vote,
  voteEnvelope,
  type BindPlan,
  networkFor,
  bind,
  connect,
  disconnect,
  stake,
  setPolicy,
  payout,
  TempleError,
} from "./temple";
import { type Vote, type VoteDraft, validVote, voteDraft } from "./governance";
import { type Payout, validPayout, payoutIdentity } from "./payout";
import { type Policy, validPolicy, samePolicy, policyIdentity } from "./policy";
import { mutez, xtz as displayAmount } from "./amount";
import { language, setLanguage, setNetworkName, t } from "./language";
import { backend } from "../messages";
import "./wallet.css";

type Kind = "bind" | "stake" | "policy";
type Info = {
  Level: number;
  Cycle: number;
  Delay: number;
  PendingCycle: number;
  Active: string;
  Pending: string;
  Balance: string;
  Staked: string;
  MinPower: string;
  MinStake: string;
};
type Attempt = {
  Policy?: Policy;
  ID: string;
  Kind: Kind;
  Amount: string;
  KeyAddress: string;
  Hash: string;
  Status: string;
};
type View = {
  Vote?: Vote;
  Payout?: Payout;
  PayoutReadOnly?: boolean;
  Policy?: Policy;
  PolicyReadOnly?: boolean;
  Bind?: BindPlan;
  Address: string;
  KeyAddress: string;
  PublicKey: string;
  Chain: string;
  RPC?: string;
  Intent?: "" | Kind | "connect" | "payout" | "governance";
  Language?: string;
  Info: Info;
  Attempt: Attempt | null;
  Connected: boolean;
  CanReset: boolean;
  Busy: boolean;
  Message: string;
};
type Review = { kind: Kind | "payout"; amount: string; view: View };
const xtz = (amount: string) => displayAmount(amount, language);
function NetworkBadge({ view }: { view: View }) {
  const { name } = networkFor(view.Chain, view.RPC);
  return (
    <span className={name === "Mainnet" ? "badge real" : "badge"}>
      <Globe2 />
      {name}
    </span>
  );
}
const token = location.hash.slice(1);
history.replaceState(null, "", "/");
let leaving = false;
let current = "";
let session = "";
let blocked = false;
function invalidate(): never {
  blocked = true;
  disconnect();
  throw new RequestError(t("sessionChanged") + " " + t("reopen"));
}
// Pin the first server response. A network or key change requires a new tab and token.
function validate(v: View, cmd: string) {
  if (blocked) invalidate();
  if (!session) setLanguage(v.Language);
  const policy = v.Intent === "policy";
  const attempt = v.Attempt;
  const paying = v.Intent === "payout";
  const voting = v.Intent === "governance";
  if (voting) {
    if (
      !validVote(v.Vote, cmd === "prepareVote") ||
      !v.RPC ||
      v.KeyAddress !== "" ||
      v.PublicKey !== "" ||
      v.Bind != null ||
      attempt != null ||
      v.CanReset ||
      typeof v.Connected !== "boolean" ||
      typeof v.Busy !== "boolean"
    )
      invalidate();
  } else if (v.Vote != null) invalidate();
  if (paying) {
    if (
      !validPayout(v.Address, v.Payout) ||
      !v.RPC ||
      v.KeyAddress !== "" ||
      v.PublicKey !== "" ||
      v.Bind != null ||
      attempt != null ||
      (v.PayoutReadOnly !== undefined && typeof v.PayoutReadOnly !== "boolean")
    )
      invalidate();
  } else if (v.Payout != null || v.PayoutReadOnly) invalidate();
  if (policy) {
    if (
      !validPolicy(v.Policy) ||
      v.KeyAddress !== "" ||
      v.PublicKey !== "" ||
      v.Bind != null ||
      (attempt &&
        (attempt.Kind !== "policy" ||
          attempt.Amount !== "" ||
          attempt.KeyAddress !== "" ||
          !samePolicy(attempt.Policy, v.Policy)))
    )
      invalidate();
  } else if (
    v.Policy != null ||
    v.PolicyReadOnly ||
    attempt?.Kind === "policy" ||
    attempt?.Policy != null
  ) {
    invalidate();
  }
  const identity = JSON.stringify([
    v.Chain,
    v.RPC,
    v.Intent,
    v.KeyAddress,
    v.PublicKey,
    v.Policy && policyIdentity(v.Policy),
    v.Payout && payoutIdentity(v.Payout),
    v.Vote && voteDraft(v.Vote),
  ]);
  const select = v.Intent === "connect";
  if (
    (session ? session !== identity : cmd !== "info") ||
    ![
      "",
      "bind",
      "stake",
      "connect",
      "policy",
      "payout",
      "governance",
    ].includes(v.Intent ?? "") ||
    (!select && !v.Address) ||
    (current && current !== v.Address) ||
    !!v.KeyAddress !== !!v.PublicKey ||
    (v.KeyAddress && v.Address === v.KeyAddress) ||
    (!voting &&
      !select &&
      !policy &&
      !paying &&
      v.Intent !== "stake" &&
      !v.KeyAddress)
  )
    invalidate();
  if (!session) {
    try {
      const { name } = networkFor(v.Chain, v.RPC);
      setNetworkName(name);
      document.title = "Temple · " + name + " · Tezos Baker";
    } catch {
      invalidate();
    }
    session = identity;
  }
  current = v.Address;
  return v;
}
class RequestError extends Error {}
class RejectedRequest extends RequestError {}
const message = (error: unknown) =>
  error instanceof TempleError || error instanceof RequestError
    ? error.message
    : t("noApp") + " " + t("reopen");

async function call(
  Cmd: string,
  params: Record<string, string | number | boolean | Policy | VoteDraft> = {},
  keepalive = false,
): Promise<View> {
  if (blocked) invalidate();
  if (!/^[a-f0-9]{64}$/.test(token) || (leaving && !keepalive))
    throw new RequestError(t("reopen"));
  const response = await fetch("/api", {
    method: "POST",
    cache: "no-store",
    credentials: "omit",
    redirect: "error",
    keepalive,
    headers: {
      Authorization: "Bearer " + token,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ Cmd, ...params }),
  });
  if (response.status === 409) {
    const body = await response.json();
    if (!session) setLanguage(body.Language);
    throw new RejectedRequest(backend(body.error, language));
  }
  if (!response.ok) throw new RequestError(t("reopen"));
  const validated = validate(await response.json(), Cmd);
  if (
    validated.Vote &&
    !(await voteEnvelope(validated.Address, validated.Vote))
  )
    invalidate();
  return validated;
}
window.addEventListener("pagehide", () => {
  leaving = true;
  disconnect();
  if (current)
    void call("disconnect", { Manager: current }, true).catch(() => {});
});
window.addEventListener("pageshow", (e) => {
  if (e.persisted) location.reload();
});

function Code({ value }: { value: string }) {
  const [copied, set] = useState(false);
  const [failed, fail] = useState(false);
  return (
    <div className="code">
      <code>{value}</code>
      <button
        className="icon"
        aria-label={t("copy")}
        title={t("copy")}
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value);
            set(true);
            fail(false);
            setTimeout(() => set(false), 1800);
          } catch {
            fail(true);
          }
        }}
      >
        {copied ? <Check /> : <Copy />}
      </button>
      {failed && <small>{t("manualCopy")}</small>}
    </div>
  );
}
function PolicyDetails({
  policy: p,
  cycle,
}: {
  policy: Policy;
  cycle?: number;
}) {
  const format = (n: number, digits: number) =>
    (n / 10 ** digits).toLocaleString(language, {
      maximumFractionDigits: digits,
      useGrouping: false,
    });
  return (
    <>
      <table className="policy" data-testid="policy-details">
        <thead>
          <tr>
            <td />
            <th scope="col">{t("policyNow")}</th>
            <th scope="col">{t("policyAfter")}</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <th scope="row">{t("policyCommission")}</th>
            <td>{format(p.PreviousEdge, 7)}%</td>
            <td>{format(p.Edge, 7)}%</td>
          </tr>
          <tr>
            <th scope="row">{t("policyLimit")}</th>
            <td>{format(p.PreviousLimit, 6)}×</td>
            <td>{format(p.Limit, 6)}×</td>
          </tr>
        </tbody>
      </table>
      {cycle !== undefined && (
        <p>{t("policyTarget", { cycle: cycle + p.Delay + 1 })}</p>
      )}
    </>
  );
}
function PolicyParameters({ policy: p }: { policy: Policy }) {
  return (
    <code>
      Pair {p.Limit} (Pair {p.Edge} Unit)
    </code>
  );
}
function PayoutDetails({ batch: b }: { batch: Payout }) {
  return (
    <>
      <dl className="payout-stats">
        <div>
          <dt>{t("payoutCycle")}</dt>
          <dd>{b.Cycle}</dd>
        </div>
        <div>
          <dt>{t("recipients")}</dt>
          <dd>{b.Lines.length}</dd>
        </div>
        <div>
          <dt>{t("payoutTotal")}</dt>
          <dd>{xtz(b.Total)}</dd>
        </div>
      </dl>
      <ol className="payout-lines" aria-label={t("recipients")}>
        {b.Lines.map(({ Address, Amount }) => (
          <li key={Address}>
            <div>
              <code>{Address}</code>
              <b>{xtz(Amount)}</b>
            </div>
          </li>
        ))}
      </ol>
    </>
  );
}

function ReviewDialog({
  review,
  onBack,
  onSend,
}: {
  review: Review;
  onBack: () => void;
  onSend: (confirmed: boolean) => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);
  const { view: v, amount, kind } = review;
  const isBind = kind === "bind";
  const batch = kind === "payout" ? v.Payout : undefined;
  const policy = kind === "policy" ? v.Policy : undefined;
  const [accepted, accept] = useState(false);
  const mainnet = networkFor(v.Chain, v.RPC).name === "Mainnet";
  const [confirmed, confirm] = useState(false);
  return (
    <dialog
      className={batch ? "batch-dialog" : undefined}
      ref={dialog}
      onCancel={onBack}
      aria-labelledby="review"
    >
      <div className="line">
        <NetworkBadge view={v} />
        <button aria-label={t("close")} className="icon" onClick={onBack}>
          <X />
        </button>
      </div>
      <h2 id="review">
        {batch
          ? t("payoutQuestion")
          : isBind
            ? t("assignQuestion")
            : policy
              ? t("policyQuestion")
              : t("stakeQuestion", { amount: xtz(amount) })}
      </h2>
      {batch ? (
        <>
          <small>{t("delegate")} · source</small>
          <code className="payout-from">{v.Address}</code>
          <PayoutDetails batch={batch} />
        </>
      ) : (
        <>
          {policy ? (
            <PolicyDetails policy={policy} cycle={v.Info.Cycle} />
          ) : (
            <p>{isBind ? t("bindReview") : t("stakeReview")}</p>
          )}
          <dl>
            <dt>{t("opType")}</dt>
            <dd>
              <code>
                {isBind
                  ? "update_consensus_key"
                  : policy
                    ? "transaction · set_delegate_parameters"
                    : "transaction · stake · Unit"}
              </code>
            </dd>
            <dt>{isBind ? t("delegate") + " · source" : t("both")}</dt>
            <dd>
              <code>{v.Address}</code>
            </dd>
            {isBind ? (
              <>
                <dt>{t("pub")} · pk</dt>
                <dd>
                  <code>{v.PublicKey}</code>
                </dd>
                <dt>{t("keyAddress")}</dt>
                <dd>
                  <code>{v.KeyAddress}</code>
                </dd>
                <dt>{t("fee")} · fee</dt>
                <dd>{xtz("2000")} · 2000 mutez</dd>
                <dt>{t("limits")} · gas / storage</dt>
                <dd>15000 / 0</dd>
              </>
            ) : policy ? (
              <>
                <dt>{t("amount")} · amount</dt>
                <dd>0 XTZ · 0 mutez</dd>
                <dt>parameter · value</dt>
                <dd>
                  <PolicyParameters policy={policy} />
                </dd>
              </>
            ) : (
              <>
                <dt>{t("amount")} · amount</dt>
                <dd>
                  {xtz(amount)} · {amount} mutez
                </dd>
                <dt>{t("remain")}</dt>
                <dd>{xtz(String(BigInt(v.Info.Balance) - BigInt(amount)))}</dd>
              </>
            )}
          </dl>
          {isBind && <p>{t("bindInfo")}</p>}
        </>
      )}
      <p className="warning">
        {batch
          ? t("payoutFee")
          : isBind
            ? t("bindRisk")
            : policy
              ? t("policyFee")
              : t("stakeRisk")}{" "}
        {t("decline")}
      </p>
      {(batch || policy) && (
        <label className="check">
          <input
            type="checkbox"
            data-testid={batch ? "payout-confirm" : "policy-confirm"}
            checked={accepted}
            onChange={(e) => accept(e.target.checked)}
          />
          {batch ? t("payoutCheck") : t("policyCheck")}
        </label>
      )}
      {mainnet && (
        <label className="check warning">
          <input
            type="checkbox"
            data-testid="mainnet-confirm"
            checked={confirmed}
            onChange={(e) => confirm(e.target.checked)}
          />
          {t("riskCheck")}
        </label>
      )}
      <div className="line buttons">
        <button className="ghost" data-testid="back" onClick={onBack}>
          {t("back")}
        </button>
        <button
          data-testid="send"
          disabled={
            (mainnet && !confirmed) || (!!(policy || batch) && !accepted)
          }
          onClick={() => {
            if ((!policy && !batch) || accepted) onSend(confirmed);
          }}
        >
          {isBind ? t("signSend") : t("continue")} <ArrowUpRight />
        </button>
      </div>
    </dialog>
  );
}

// В этой вкладке нет доступа к пополнению стейка или выплатам. Для
// изменения голоса нужно вернуться к выбору периода и хеша в приложении.
function VoteReview({
  plan,
  mainnet,
  available,
  used,
  working,
  send,
}: {
  plan: Vote;
  mainnet: boolean;
  available: boolean;
  used: boolean;
  working: boolean;
  send: (confirmed: boolean) => void;
}) {
  const [checked, accept] = useState(false),
    [confirmed, confirm] = useState(false);
  const allowed = available && checked && (!mainnet || confirmed);
  const draft = plan.Status === "draft" && !used;
  const support = plan.Choice === "support";
  const status =
    plan.Status === "submitted"
      ? t("voteSubmitted")
      : plan.Status === "confirmed"
        ? t("voteConfirmed")
        : plan.Status === "unknown"
          ? t("voteUnknown")
          : working
            ? t("keepOpen")
            : t("voteClosed");
  return (
    <section className="result vote-review" data-testid="vote-review">
      <dl className="payout-stats">
        <div>
          <dt>{t("votePeriod")}</dt>
          <dd>{plan.Period}</dd>
        </div>
        <div>
          <dt>{t("votePhase")}</dt>
          <dd>{t(plan.Phase)}</dd>
        </div>
        <div>
          <dt>{t("voteChoice")}</dt>
          <dd data-testid="vote-choice">{t(plan.Choice)}</dd>
        </div>
      </dl>
      <div className="detail">
        <small>
          {t("voteProposal")} · {support ? "proposals[0]" : "proposal"}
        </small>
        <Code value={plan.Proposal} />
        <small>{support ? "proposals" : "ballot · " + plan.Choice}</small>
      </div>
      {draft ? (
        <>
          <div className="notice warning">
            <TriangleAlert />
            {t("voteRisk")}
          </div>
          <label className="check">
            <input
              type="checkbox"
              data-testid="vote-confirm"
              disabled={!available}
              checked={checked}
              onChange={(e) => accept(e.target.checked)}
            />
            {t("voteCheck")}
          </label>
          {mainnet && (
            <label className="check warning">
              <input
                type="checkbox"
                data-testid="mainnet-confirm"
                disabled={!available}
                checked={confirmed}
                onChange={(e) => confirm(e.target.checked)}
              />
              {t("voteReal")}
            </label>
          )}
          <button
            data-testid="send"
            disabled={!allowed}
            onClick={() => {
              if (allowed) send(confirmed);
            }}
          >
            {t("signSend")}
            <ArrowUpRight />
          </button>
        </>
      ) : (
        <div role="status" data-testid="vote-result">
          <div
            className={"notice" + (plan.Status === "unknown" ? " warning" : "")}
          >
            {plan.Status === "confirmed" ? <CheckCircle2 /> : <Clock3 />}
            {status}
          </div>
          {plan.Hash && (
            <>
              <small>{t("hash")}</small>
              <Code value={plan.Hash} />
            </>
          )}
        </div>
      )}
    </section>
  );
}

function App() {
  const [view, setView] = useState<View | null>(null);
  const [amount, change] = useState("");
  const [connected, setConnected] = useState(false);
  const [review, showReview] = useState<Review | null>(null);
  const [busy, working] = useState("");
  const [error, setError] = useState("");
  const [offline, networkError] = useState("");
  const [checked, verify] = useState("");
  const [hash, setHash] = useState("");
  const [voteUsed, closeVote] = useState(false);
  const [payoutUsed, closePayout] = useState(false);
  const lock = useRef(false);
  const reading = useRef(false);
  const generation = useRef(0);

  function update(v: View) {
    if (v.Intent === "governance") {
      if (!v.Connected) setConnected(false);
      if (v.Vote?.Status !== "draft") closeVote(true);
      setView(v);
      networkError("");
      return;
    }
    if (v.Intent === "connect") {
      setView(v);
      networkError("");
      return;
    }
    if (
      v.Info.Level <= 0 ||
      (v.Payout &&
        (!Number.isSafeInteger(v.Info.Level) ||
          !Number.isSafeInteger(v.Info.Cycle) ||
          v.Info.Cycle <= v.Payout.Cycle)) ||
      (v.Policy &&
        (!Number.isSafeInteger(v.Info.Cycle) ||
          v.Info.Cycle < 0 ||
          v.Info.Cycle + v.Policy.Delay + 1 > 2_147_483_647)) ||
      !v.Info.Active ||
      !/^\d+$/.test(v.Info.Balance) ||
      !/^\d+$/.test(v.Info.Staked)
    )
      throw new RequestError(t("nodeFail"));
    if (v.Intent === "policy" && v.Attempt?.Hash) setHash(v.Attempt.Hash);
    if (v.PayoutReadOnly) closePayout(true);
    setView(v);
    showReview((old) => {
      if (!old) return null;
      const w = old.view.Info;
      return v.Connected &&
        !v.Attempt &&
        !v.Busy &&
        !v.PolicyReadOnly &&
        !v.PayoutReadOnly &&
        old.view.PublicKey === v.PublicKey &&
        old.view.KeyAddress === v.KeyAddress &&
        w.Pending === v.Info.Pending &&
        w.Active === v.Info.Active &&
        w.Cycle === v.Info.Cycle &&
        w.Balance === v.Info.Balance &&
        w.Staked === v.Info.Staked
        ? old
        : null;
    });
    networkError("");
    if (!v.Connected) setConnected(false);
  }
  async function refresh() {
    if (lock.current || reading.current || leaving) return;
    reading.current = true;
    const n = generation.current;
    try {
      const v = await call("info");
      if (n === generation.current) update(v);
    } catch (e) {
      if (n === generation.current) {
        showReview(null);
        networkError(message(e));
      }
    } finally {
      reading.current = false;
    }
  }
  useEffect(() => {
    void refresh();
    const timer = setInterval(() => {
      if (!document.hidden) void refresh();
    }, 8000);
    const onVisible = () => {
      if (!document.hidden) void refresh();
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, []);
  async function run(label: string, action: () => Promise<void>) {
    if (lock.current || leaving) return;
    lock.current = true;
    generation.current++;
    working(label);
    setError("");
    verify("");
    try {
      await action();
    } catch (e) {
      setError(message(e));
    } finally {
      try {
        update(await call("info"));
      } catch (e) {
        networkError(message(e));
      }
      lock.current = false;
      working("");
    }
  }
  async function detach() {
    disconnect();
    setConnected(false);
    await call("disconnect", { Manager: current });
  }
  async function attach() {
    setConnected(false);
    try {
      if (!view || blocked) invalidate();
      const manager = await connect(
        view.Intent === "connect" ? null : current,
        view.Chain,
        view.RPC,
      );
      const v = await call("connected", { Manager: manager });
      if (!v.Connected || v.Address !== manager) invalidate();
      update(v);
      setConnected(true);
    } catch (e) {
      if (view?.Intent !== "connect") await detach().catch(() => {});
      throw e;
    }
  }
  // Отправляем только ранее сверенный пакет. На сервер возвращаем его
  // идентификатор, без адресов и сумм. После prepare повторов из вкладки нет.
  async function sendPayout(v: View, mainnet: boolean) {
    const Manager = v.Address,
      b = v.Payout,
      w = v.Info;
    if (
      v.Intent !== "payout" ||
      !validPayout(Manager, b) ||
      v.PayoutReadOnly ||
      payoutUsed ||
      !v.Connected ||
      v.Busy ||
      !connected ||
      !view?.Connected ||
      view.PayoutReadOnly ||
      view.Busy ||
      w.Cycle <= b.Cycle ||
      BigInt(w.Balance) <= BigInt(b.Total)
    )
      invalidate();
    closePayout(true);
    const ID = b.ID;
    const fresh = await call("prepare", {
      ...(mainnet ? { MainnetConfirmed: true } : {}),
      Manager,
      Kind: "payout",
      ID,
      Active: w.Active,
      Balance: w.Balance,
      Staked: w.Staked,
      Cycle: w.Cycle,
    });
    if (
      !fresh.Connected ||
      !fresh.Busy ||
      fresh.PayoutReadOnly ||
      fresh.Address !== Manager ||
      fresh.Info.Level < w.Level ||
      fresh.Info.Cycle !== w.Cycle ||
      fresh.Info.Balance !== w.Balance ||
      fresh.Info.Staked !== w.Staked ||
      fresh.Info.Active !== w.Active ||
      fresh.Info.Pending !== w.Pending ||
      leaving
    )
      throw new RequestError(t("changed"));
    update(fresh);
    working(t("review"));
    let Hash: string;
    try {
      Hash = await payout(Manager, b);
    } catch (error) {
      // NOT_GRANTED после передачи может означать таймаут. Снимем
      // резерв только при доказанном отсутствии запроса к кошельку.
      const cmd =
        error instanceof TempleError && error.cancelled
          ? "rejected"
          : "unknown";
      await call(cmd, { Manager, ID }).catch(() => {});
      throw error;
    }
    setHash(Hash);
    try {
      const sent = await call("submitted", { Manager, ID, Hash });
      if (!sent.PayoutReadOnly || sent.Busy)
        throw new RequestError(t("lostHash"));
    } catch {
      throw new RequestError(t("lostHash"));
    }
  }
  // Согласие на один ранее показанный голос. Параметры, сеть и адрес
  // закреплены первым ответом. После начала инъекции нет отмены и повтора.
  async function submitVote(v: View, confirmed: boolean) {
    const Manager = v.Address,
      plan = v.Vote;
    if (
      v.Intent !== "governance" ||
      !plan ||
      !v.RPC ||
      !view?.Connected ||
      !v.Connected ||
      !connected ||
      v.Busy ||
      voteUsed ||
      plan.Status !== "draft" ||
      confirmed !== (networkFor(v.Chain, v.RPC).name === "Mainnet")
    )
      invalidate();
    closeVote(true);
    const draft = voteDraft(plan);
    const fresh = await call("prepareVote", {
      Manager,
      Vote: draft,
      MainnetConfirmed: confirmed,
    });
    const prepared = fresh.Vote;
    if (
      !prepared ||
      !fresh.Connected ||
      !fresh.Busy ||
      prepared.Status !== "review" ||
      leaving
    )
      throw new RequestError(t("changed"));
    const { ID } = prepared;
    update(fresh);
    working(t("review"));
    let Signature: string;
    try {
      Signature = await vote(
        Manager,
        v.Chain,
        v.RPC,
        draft,
        prepared,
        confirmed,
      );
    } catch (error) {
      await call("cancelVote", { Manager, ID }).catch(() => {});
      throw error;
    }
    if (leaving || blocked) throw new RequestError(t("voteClosed"));
    working(t("inject"));
    try {
      const sent = await call("injectVote", { Manager, ID, Signature });
      const result = sent.Vote;
      if (
        !result ||
        result.ID !== ID ||
        result.Branch !== prepared.Branch ||
        result.Level !== prepared.Level ||
        !result.Hash ||
        sent.Busy ||
        !["submitted", "unknown", "confirmed"].includes(result.Status)
      )
        throw new RequestError(t("voteUnknown"));
      update(sent);
    } catch (error) {
      // 409 даёт точное пояснение от локального узла. При потере ответа
      // нельзя утверждать, что операция не была отправлена.
      if (error instanceof RejectedRequest) throw error;
      throw new RequestError(t("voteUnknown"));
    }
  }

  async function send({ kind, amount, view: v }: Review, confirmed: boolean) {
    const mainnet = networkFor(v.Chain, v.RPC).name === "Mainnet";
    if (
      (v.Intent && v.Intent !== kind) ||
      (mainnet && !confirmed) ||
      (kind === "policy" &&
        (v.Intent !== "policy" ||
          !validPolicy(v.Policy) ||
          v.PolicyReadOnly ||
          amount !== ""))
    )
      invalidate();
    showReview(null);
    setHash("");
    if (kind === "payout") return sendPayout(v, mainnet);
    const Manager = v.Address;
    const fresh = await call("prepare", {
      ...(mainnet ? { MainnetConfirmed: true } : {}),
      Manager,
      Kind: kind,
      ...(kind === "policy" ? { Policy: v.Policy! } : { Amount: amount }),
      Active: v.Info.Active,
      Balance: v.Info.Balance,
      Staked: v.Info.Staked,
      Cycle: v.Info.Cycle,
      KeyAddress: v.KeyAddress,
    });
    const a = fresh.Attempt;
    if (
      !a?.ID ||
      !fresh.Connected ||
      !fresh.Busy ||
      a.Status !== "review" ||
      a.Kind !== kind ||
      a.Amount !== amount ||
      (kind === "policy" &&
        (fresh.PolicyReadOnly ||
          !samePolicy(a.Policy, v.Policy) ||
          a.Hash !== "" ||
          fresh.Info.Cycle !== v.Info.Cycle ||
          fresh.Info.Balance !== v.Info.Balance ||
          fresh.Info.Staked !== v.Info.Staked ||
          fresh.Info.Active !== v.Info.Active)) ||
      a.KeyAddress !== v.KeyAddress ||
      fresh.KeyAddress !== v.KeyAddress ||
      fresh.PublicKey !== v.PublicKey ||
      fresh.Address !== Manager ||
      leaving
    )
      throw new RequestError(t("changed"));
    update(fresh);
    const ID = a.ID;
    working(t("review"));
    let reply: string;
    try {
      if (kind === "bind") {
        if (!fresh.Bind) throw new RequestError(t("noPlan"));
        reply = await bind(Manager, v.PublicKey, fresh.Bind);
      } else if (kind === "policy") {
        reply = await setPolicy(Manager, v.Policy!);
      } else {
        reply = await stake(Manager, amount);
      }
    } catch (e) {
      const cancelled = e instanceof TempleError && e.cancelled;
      await call(cancelled ? "rejected" : "unknown", { Manager, ID }).catch(
        () => {},
      );
      if (cancelled) await detach().catch(() => {});
      throw e;
    }
    if (kind === "bind") {
      working(t("inject"));
      const sent = await call("injectBind", { Manager, ID, Signature: reply });
      if (
        !sent.Attempt?.Hash ||
        sent.Attempt.Status !== "submitted" ||
        sent.Attempt.ID !== ID
      )
        throw new RequestError(t("checkKey"));
      setHash(sent.Attempt.Hash);
      return;
    }
    const Hash = reply;
    setHash(Hash);
    change("");
    try {
      const { Attempt: sent } = await call("submitted", { Manager, ID, Hash });
      if (kind === "policy") {
        if (
          sent?.ID !== ID ||
          sent.Kind !== kind ||
          sent.Hash !== Hash ||
          sent.Status !== "submitted" ||
          !samePolicy(sent.Policy, v.Policy)
        )
          throw new RequestError(t("lostHash"));
      }
    } catch {
      throw new RequestError(t("lostHash"));
    }
  }

  const v = view;
  const w = v?.Info;
  const batch = v?.Intent === "payout" ? v.Payout : undefined;
  const voting = v?.Intent === "governance" ? v.Vote : undefined;
  const readOnly = voting
    ? voteUsed || voting.Status !== "draft"
    : batch
      ? v?.PayoutReadOnly || payoutUsed || !!hash
      : v?.Intent === "policy" && (v.PolicyReadOnly || !!hash);
  const select = v?.Intent === "connect";
  const mainnet = v && networkFor(v.Chain, v.RPC).name === "Mainnet";
  const a = v?.Attempt;
  const n = mutez(amount);
  const issue =
    amount && w
      ? !n
        ? t("amountError")
        : BigInt(n) >= BigInt(w.Balance)
          ? t("leaveFee")
          : ""
      : "";
  const ready = !!v?.Connected && connected;
  const disabled = !ready || !!busy || !!offline || !!a || !!v?.Busy;
  const active = v && w?.Active === v.KeyAddress;
  const pending = v && w?.Pending === v.KeyAddress;
  return (
    <div className={select ? "choose-account" : undefined}>
      <header className="line">
        <div className="brand">
          <img src="/logo.svg" alt="" width="34" height="34" />
          Tezos Baker
        </div>
        {v && <NetworkBadge view={v} />}
      </header>
      {mainnet && (
        <div
          className="notice warning"
          role="note"
          data-testid="mainnet-warning"
        >
          <TriangleAlert />
          {voting ? t("voteMainnet") : t("warning")}
        </div>
      )}
      {((v && !select) || offline) && (
        <div className="intro line">
          <div>
            {v && !select && (
              <>
                <h1>
                  {voting
                    ? t("voteTitle")
                    : batch
                      ? t("payout")
                      : v.Intent === "policy"
                        ? t("policy")
                        : v.Intent === "stake"
                          ? t("staking")
                          : v.Intent === "bind"
                            ? t("assignment")
                            : t("setup")}
                </h1>
                {!readOnly && (
                  <p>
                    {voting
                      ? t("voteIntro")
                      : batch
                        ? t("payoutInfo")
                        : t("separate")}
                  </p>
                )}
              </>
            )}
          </div>
          <button
            className="ghost"
            disabled={!!busy}
            data-testid="refresh"
            onClick={() => void run(t("checkNode"), async () => {})}
          >
            <RefreshCw />
            {t("refresh")}
          </button>
        </div>
      )}
      {busy && (
        <div className="notice" role="status">
          <LoaderCircle className="spin" />
          {busy}…
        </div>
      )}
      {(offline || error) && (
        <div className="notice warning" role="alert">
          <TriangleAlert />
          <div>
            {error}
            {offline && error !== offline && <div>{offline}</div>}
          </div>
        </div>
      )}
      {!v && !offline && !busy && (
        <div className="intro" role="status" aria-busy="true">
          <LoaderCircle className="spin" />
        </div>
      )}
      {v && select && (
        <section className="hero" aria-live="polite">
          <div className="tile">
            {v.Address ? <CheckCircle2 /> : <Wallet />}
          </div>
          {v.Address ? (
            <>
              <h1>{t("saved")}</h1>
              <Code value={v.Address} />
              <p>{t("return")}</p>
            </>
          ) : (
            <>
              <h1>{t("select")}</h1>
              <p>{t("publicOnly")}</p>
              <button
                data-testid="connect"
                disabled={!!busy || !!offline}
                onClick={() => void run(t("connecting"), attach)}
              >
                {t("attach")}
                <ArrowUpRight />
              </button>
            </>
          )}
        </section>
      )}
      {v && w && !select && (
        <>
          <section className="hero">
            <div className="line gap">
              <div>
                <div className="kicker">
                  <Wallet />
                  {t("delegate")}
                </div>
                <Code value={v.Address} />
              </div>
              {(!readOnly || ready) && (
                <button
                  data-testid="connect"
                  title={ready ? t("revoke") : undefined}
                  disabled={!!busy || !!offline}
                  onClick={() =>
                    void run(
                      ready ? t("detaching") : t("connecting"),
                      ready ? detach : attach,
                    )
                  }
                >
                  {ready ? (
                    <>
                      <CheckCircle2 />
                      {t("detach")}
                    </>
                  ) : (
                    <>
                      {t("attach")}
                      <ArrowUpRight />
                    </>
                  )}
                </button>
              )}
            </div>
            {!voting && (
              <div className="metrics">
                <div>
                  {t("available")}
                  <strong>{xtz(w.Balance)}</strong>
                </div>
                <div>
                  {t("staked")}
                  <strong>{xtz(w.Staked)}</strong>
                </div>
                <div>
                  {t("cycle")}
                  <strong>{w.Cycle}</strong>
                </div>
              </div>
            )}
          </section>
          {voting ? (
            <VoteReview
              key={String(ready && !offline)}
              plan={voting}
              mainnet={!!mainnet}
              available={!disabled}
              used={voteUsed}
              working={!!busy}
              send={(confirmed) =>
                void run(t("checkData"), () => submitVote(v, confirmed))
              }
            />
          ) : a ? (
            <section className="result" aria-live="polite">
              <h3>
                <Clock3 />
                {a.Kind === "policy"
                  ? t("policy")
                  : a.Kind === "stake"
                    ? t("staking") + " · " + xtz(a.Amount)
                    : t("assignment")}
              </h3>
              <p>
                {a.Status === "submitted"
                  ? t("submitted")
                  : v.Busy
                    ? t("keepOpen")
                    : t(a.Kind === "policy" ? "policyUncertain" : "uncertain")}
              </p>
              {a.Kind === "policy" && a.Policy && (
                <div className="detail">
                  <PolicyDetails policy={a.Policy} />
                  <small>0 XTZ · set_delegate_parameters</small>
                  <PolicyParameters policy={a.Policy} />
                </div>
              )}
              {a.Kind === "bind" && a.Status === "review" && v.Busy && (
                <div className="detail">
                  <small>
                    Transaction → contents → 0 · update_consensus_key
                  </small>
                  <small>source · {t("delegate")}</small>
                  <Code value={v.Address} />
                  <small>pk · {t("expand")}</small>
                  <Code value={v.PublicKey} />
                  <small>fee 2000 · gas_limit 15000 · storage_limit 0</small>
                  {v.Bind && (
                    <>
                      <small>counter {v.Bind.Counter} · branch</small>
                      <Code value={v.Bind.Branch} />
                    </>
                  )}
                  <p>{t("cancel")}</p>
                </div>
              )}
              {(a.Hash || hash) && <Code value={a.Hash || hash} />}
              {v.CanReset && !busy && (
                <>
                  <label className="check">
                    <input
                      type="checkbox"
                      checked={checked === a.ID}
                      onChange={(e) => verify(e.target.checked ? a.ID : "")}
                    />
                    {t("prior")}
                  </label>
                  <button
                    className="ghost"
                    disabled={checked !== a.ID}
                    onClick={() =>
                      void run(t("checkNode"), async () => {
                        update(
                          await call("reset", { Manager: v.Address, ID: a.ID }),
                        );
                        setHash("");
                      })
                    }
                  >
                    {t("clear")}
                  </button>
                </>
              )}
            </section>
          ) : readOnly ? (
            <section
              className="result"
              data-testid={batch ? "payout-return" : "policy-return"}
              aria-live="polite"
            >
              <h3>
                <ShieldCheck />
                {batch ? t("payout") : t("policy")}
              </h3>
              <p>
                {batch
                  ? busy
                    ? t("keepOpen")
                    : t("payoutReturn")
                  : t("policyReturn")}
              </p>
              {hash && <Code value={hash} />}
            </section>
          ) : hash ? (
            <section className="result">
              <h3>
                <CheckCircle2 />
                {t("hash")}
              </h3>
              <p>{backend(v.Message, language)}</p>
              <p>{t("return")}</p>
              <Code value={hash} />
            </section>
          ) : null}
          {!readOnly && !(v.Intent && hash && !a) && (
            <div className="cards">
              {batch && (
                <section>
                  <PayoutDetails batch={batch} />
                  <p className="warning">{t("payoutFee")}</p>
                  {BigInt(w.Balance) <= BigInt(batch.Total) && (
                    <p role="alert" className="invalid">
                      {t("payoutBalance")}
                    </p>
                  )}
                  <button
                    data-testid="payout"
                    disabled={
                      disabled || BigInt(w.Balance) <= BigInt(batch.Total)
                    }
                    onClick={() =>
                      showReview({ kind: "payout", amount: "", view: v })
                    }
                  >
                    {t("payoutReview")}
                    <ChevronRight />
                  </button>
                </section>
              )}
              {v.Intent === "policy" && v.Policy && !a && (
                <section>
                  <h2>{t("policyTitle")}</h2>
                  <p>{t("policyInfo")}</p>
                  <PolicyDetails policy={v.Policy} cycle={w.Cycle} />
                  <p>{t("policyFee")}</p>
                  {BigInt(w.Balance) === 0n && (
                    <p className="invalid">{t("leaveFee")}</p>
                  )}
                  <button
                    data-testid="policy"
                    disabled={disabled || BigInt(w.Balance) === 0n}
                    onClick={() =>
                      showReview({ kind: "policy", amount: "", view: v })
                    }
                  >
                    {t("policyReview")}
                    <ChevronRight />
                  </button>
                </section>
              )}
              {(!v.Intent || v.Intent === "bind") && (
                <section>
                  <div className="line">
                    <span className="tile">
                      <KeyRound />
                    </span>
                    {(active || w.Pending) && (
                      <span className="tag">
                        {active
                          ? t("active")
                          : pending
                            ? t("assigned")
                            : t("changing")}
                      </span>
                    )}
                  </div>
                  <h2>{t("consensus")}</h2>
                  <p>
                    {w.Pending
                      ? t(pending ? "localPending" : "foreignPending", {
                          cycle: w.PendingCycle,
                        })
                      : active
                        ? t("localReady")
                        : t("target", { cycle: w.Cycle + w.Delay + 1 })}
                  </p>
                  <div className="detail">
                    <small>{t("activeAddress")}</small>
                    <Code value={w.Active} />
                    {w.Pending && !pending && (
                      <>
                        <small>{t("pendingAddress")}</small>
                        <Code value={w.Pending} />
                      </>
                    )}
                    <small>{t("localPublic")}</small>
                    <Code value={v.PublicKey} />
                    <Code value={v.KeyAddress} />
                  </div>
                  {!active &&
                    !w.Pending &&
                    (!v.Address.startsWith("tz1") ? (
                      <p>{t("tz1")}</p>
                    ) : (
                      BigInt(w.Balance) <= 2000n && (
                        <p>{t("feeMin", { amount: xtz("2000") })}</p>
                      )
                    ))}
                  <button
                    data-testid="bind"
                    disabled={
                      disabled ||
                      !!w.Pending ||
                      !!active ||
                      BigInt(w.Balance) <= 2000n ||
                      !v.Address.startsWith("tz1")
                    }
                    onClick={() =>
                      showReview({ kind: "bind", amount: "", view: v })
                    }
                  >
                    {active
                      ? t("already")
                      : w.Pending
                        ? t("waiting")
                        : t("assign")}
                    {!active && !w.Pending && <ChevronRight />}
                  </button>
                </section>
              )}
              {(!v.Intent || v.Intent === "stake") && (
                <section>
                  <span className="tile">
                    <Coins />
                  </span>
                  <h2>{t("staked")}</h2>
                  <p>{t("stakeInfo")}</p>
                  <div className="detail">
                    <div className="line">
                      <small>{t("minStake")}</small>
                      <b>{xtz(w.MinStake)}</b>
                    </div>
                    <div className="line">
                      <small>{t("minPower")}</small>
                      <b>{xtz(w.MinPower)}</b>
                    </div>
                    <label htmlFor="amount">{t("add")}</label>
                    <div className="input">
                      <input
                        id="amount"
                        data-testid="amount"
                        inputMode="decimal"
                        autoComplete="off"
                        placeholder={(0).toLocaleString(language, {
                          minimumFractionDigits: 2,
                        })}
                        maxLength={18}
                        disabled={disabled}
                        value={amount}
                        onChange={(e) => change(e.target.value)}
                      />
                      <b>XTZ</b>
                    </div>
                    <small className={issue ? "invalid" : ""}>
                      {issue ||
                        (n
                          ? t("remain") +
                            " · " +
                            xtz(String(BigInt(w.Balance) - BigInt(n)))
                          : t(mainnet ? "realAmount" : "testAmount"))}
                    </small>
                  </div>
                  <button
                    data-testid="stake"
                    disabled={disabled || !n || !!issue}
                    onClick={() =>
                      showReview({ kind: "stake", amount: n, view: v })
                    }
                  >
                    {t("add")}
                    <ChevronRight />
                  </button>
                </section>
              )}
            </div>
          )}
        </>
      )}
      {v && (
        <footer>
          <span>
            <ShieldCheck />
            {voting || select
              ? t("network")
              : t("block") + " " + v.Info.Level.toLocaleString(language)}{" "}
            · {v.Chain}
          </span>
          <span>
            <LockKeyhole />
            {t("security")}
          </span>
        </footer>
      )}
      {review && (
        <ReviewDialog
          review={review}
          onBack={() => showReview(null)}
          onSend={(confirmed) =>
            void run(t("checkData"), () => send(review, confirmed))
          }
        />
      )}
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
