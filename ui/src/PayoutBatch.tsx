import { useEffect, useState } from "react";
import {
  ArrowUpRight,
  CircleAlert,
  ClipboardCheck,
  LockKeyhole,
  ShieldCheck,
} from "lucide-react";
import type { Batch } from "./payoutTypes";
import { payoutFormat, type PayoutProps } from "./payoutFormat";
import { validBatch } from "./payoutMath";
import { syncedNetwork, PROTOCOL_026 } from "./QuickLaunch";
import { fresh } from "./wizardFlow";

export function BatchLines({
  batch,
  lang,
}: {
  batch: Batch;
  lang: PayoutProps["s"]["Language"];
}) {
  const { xtz, l } = payoutFormat(lang);
  return (
    <div className="po-transfers" role="group" aria-label={l("recipients")}>
      {batch.Lines.map((line) => (
        <div key={line.Address}>
          <code>{line.Address}</code>
          <b>{xtz(line.Amount)}</b>
        </div>
      ))}
    </div>
  );
}

function Resolution({
  batch,
  s,
  p,
  busy,
  send,
}: PayoutProps & { batch: Batch }) {
  const { l, t } = payoutFormat(s.Language);
  const [hash, setHash] = useState("");
  const [unlock, ask] = useState(false);
  const [checked, check] = useState(false);
  const [typed, type] = useState("");
  const [now, tick] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => tick(Date.now()), 5000);
    return () => clearInterval(timer);
  }, []);
  const blocked = busy || p.Busy || s.Wallet?.Busy;
  const operation = batch.Hash || hash.trim();
  const canDismiss =
    !batch.Hash && ["review", "unknown"].includes(batch.Status);
  const mature = now / 1000 - batch.Created >= 600;
  return (
    <>
      <p>{batch.Hash ? l("verifying") : l("lost")}</p>
      <div className="po-controls">
        {batch.Hash ? (
          <code>{batch.Hash}</code>
        ) : (
          <input
            type="text"
            data-testid="payout-hash"
            aria-label={l("hash")}
            placeholder={l("hash")}
            autoComplete="off"
            spellCheck={false}
            value={hash}
            onChange={(e) => setHash(e.target.value)}
          />
        )}
        <button
          data-testid="payout-verify"
          disabled={
            blocked ||
            !p.Ready ||
            !p.Enabled ||
            !/^o[1-9A-HJ-NP-Za-km-z]{50}$/.test(operation)
          }
          onClick={() => send("payoutVerify", batch.ID + ":" + operation)}
        >
          <ShieldCheck />
          {t("check")}
        </button>
      </div>
      {canDismiss && (
        <>
          <small>{l("unlockInfo")}</small>
          <button
            className="text"
            data-testid="payout-dismiss-start"
            disabled={blocked || !mature}
            aria-expanded={unlock}
            onClick={() => {
              ask(!unlock);
              check(false);
              type("");
            }}
          >
            {unlock ? t("cancel") : l("dismiss")}
          </button>
          {unlock && mature && (
            <div className="po-risk">
              <div className="po-warning">
                <CircleAlert />
                {l("danger")}
              </div>
              <label className="po-check">
                <input
                  type="checkbox"
                  data-testid="payout-dismiss-check"
                  checked={checked}
                  onChange={(e) => check(e.target.checked)}
                />
                {l("noPayment")}
              </label>
              <div className="po-controls">
                <label>
                  {l("type")}
                  <input
                    type="text"
                    data-testid="payout-dismiss-text"
                    value={typed}
                    autoComplete="off"
                    spellCheck={false}
                    onChange={(e) => type(e.target.value)}
                  />
                </label>
                <button
                  data-testid="payout-dismiss"
                  disabled={blocked || !checked || typed !== "NOT_PAID"}
                  onClick={() => send("payoutDismiss", batch.ID + ":NOT_PAID")}
                >
                  {l("dismiss")}
                </button>
              </div>
            </div>
          )}
        </>
      )}
    </>
  );
}

export function PayoutBatch(props: PayoutProps) {
  const { p, s, busy, send } = props;
  const { t, l, xtz, count } = payoutFormat(s.Language);
  const [expanded, review] = useState(false);
  const [checked, check] = useState(false);
  const [opened, mark] = useState(false);
  const batch = p.Pending || p.Next;
  if (!batch) return null;
  if (p.Pending)
    return (
      <section className="panel po-batch">
        <div className="line">
          <h3 className="flex">
            <LockKeyhole />
            {l("pending")}
          </h3>
          <span className="tag waiting">
            {batch.Status === "review"
              ? l("paying")
              : batch.Status === "submitted"
                ? l("submitted")
                : l("unknown")}
          </span>
        </div>
        <details>
          <summary>
            {l("recipients")} · {count(batch.Lines.length)} · {xtz(batch.Total)}
          </summary>
          <BatchLines batch={batch} lang={s.Language} />
        </details>
        <Resolution {...props} batch={batch} />
      </section>
    );
  if (
    batch.Status !== "draft" ||
    !validBatch(batch, s.Config.Address, p.Due || [], p.Minimum)
  )
    return (
      <div role="alert" className="po-warning">
        <CircleAlert />
        {l("invalid")}
      </div>
    );
  const r = s.Report;
  const ready =
    !!r &&
    r.address === s.Config.Address &&
    r.delegate === "active" &&
    !r.forbidden &&
    fresh(r.headTime, Date.now()) &&
    syncedNetwork(s) &&
    fresh(s.Node.HeadTime, Date.now()) &&
    s.Node.Protocol === PROTOCOL_026;
  const blocked =
    busy ||
    p.Busy ||
    !p.Ready ||
    !ready ||
    !p.Enabled ||
    !s.Config.PayoutFee ||
    !!s.LaunchStage ||
    !!s.PendingAction ||
    s.Wallet?.Busy ||
    !!p.Problem;
  const launch = async () => {
    if (!checked || blocked || opened) return;
    if (await send("openTemple", "payout:" + batch.ID)) mark(true);
    check(false);
  };
  return (
    <section className="panel po-batch">
      <div className="line">
        <h3 className="flex">
          <ClipboardCheck />
          {l("batch")} · {xtz(batch.Total)}
        </h3>
        <button
          className={expanded ? "text" : "primary"}
          data-testid="payout-review"
          aria-expanded={expanded}
          disabled={busy}
          onClick={() => {
            review(!expanded);
            check(false);
            mark(false);
          }}
        >
          {expanded ? t("close") : l("review")}
        </button>
      </div>
      <small>{l("batchHint")}</small>
      {expanded && (
        <>
          <div className="po-account">
            <span>{s.NetworkName === "mainnet" ? "Mainnet" : "Shadownet"}</span>
            <code>{s.Config.Address}</code>
          </div>
          <BatchLines batch={batch} lang={s.Language} />
          <div className="line">
            <b>
              {l("recipients")} · {count(batch.Lines.length)}
            </b>
            <b>{xtz(batch.Total)}</b>
          </div>
          <div className="po-warning">
            <CircleAlert />
            <div>
              {s.NetworkName === "mainnet" && <strong>{l("real")} </strong>}
              {l("checkFees")}
            </div>
          </div>
          {opened ? (
            <p role="status">{l("opened")}</p>
          ) : (
            <>
              <label className="po-check">
                <input
                  type="checkbox"
                  disabled={blocked}
                  data-testid="payout-confirm"
                  checked={checked}
                  onChange={(e) => check(e.target.checked)}
                />
                {l("checked")}
              </label>
              <button
                className="primary"
                data-testid="payout-temple"
                disabled={!checked || blocked}
                onClick={launch}
              >
                {l("open")}
                <ArrowUpRight />
              </button>
            </>
          )}
        </>
      )}
    </section>
  );
}
