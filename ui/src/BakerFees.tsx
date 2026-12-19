import { useId, useState } from "react";
import { ChevronRight, Percent } from "lucide-react";
import { desktopFormat } from "./ru";
import { PROTOCOL_026, syncedNetwork } from "./QuickLaunch";
import { fresh } from "./wizardFlow";
import { policyLabels } from "./policyLocales";
import { feeLabels } from "./feeLocales";
import {
  capacity,
  fieldText,
  formatXTZ,
  localRate,
  weeklyParts,
} from "./policyMath";
import type { State } from "./wire";
import "./bakerFees.css";

type Props = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
};
export function PayoutFee({ s, busy, send }: Props) {
  const c = s.Config,
    { locale, t } = desktopFormat(s.Language),
    l = feeLabels(s.Language);
  const id = useId(),
    saved = c.PayoutFee || "";
  const [input, edit] = useState(() =>
    saved.replace(".", (1.1).toLocaleString(locale)[1]),
  );
  const rate = localRate(input),
    invalid = !!input.trim() && rate === null;
  const disabled =
    busy || c.WatchOnly || !!s.LaunchStage || c.Network !== s.NetworkName;
  const save = (value: string) =>
    send("payoutFee", [c.Network, c.Address, value].join(":"));
  return (
    <section className="panel payout" aria-labelledby={id}>
      <div className="line">
        <h3 id={id}>
          <Percent aria-hidden="true" />
          {l("payout")}
        </h3>
        <small role="status">
          {l("local")} ·{" "}
          {saved
            ? l("saved") + " " + Number(saved).toLocaleString(locale) + "%"
            : l("none")}
        </small>
      </div>
      <p id={id + "help"}>{l("detail")}</p>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (!disabled && rate !== null && saved !== rate) void save(rate);
        }}
      >
        <label>
          <input
            className="payout-fee"
            type="text"
            inputMode="decimal"
            autoComplete="off"
            disabled={disabled}
            placeholder="0–100"
            value={input}
            onChange={(e) => edit(e.target.value)}
            aria-label={l("payout") + " (%)"}
            aria-invalid={invalid}
            aria-describedby={id + (invalid ? "error" : "help")}
          />
          <span>%</span>
        </label>
        <button
          className="payout-save"
          type="submit"
          disabled={disabled || rate === null || rate === saved}
        >
          {t("save")}
        </button>
        {saved && (
          <button
            className="text"
            type="button"
            disabled={disabled}
            onClick={() => void save("")}
          >
            {l("clear")}
          </button>
        )}
      </form>
      {invalid && (
        <small className="payout-error" id={id + "error"} role="alert">
          {l("range")}
        </small>
      )}
    </section>
  );
}

export function PolicyOverview({
  s,
  go,
  week,
}: {
  s: State;
  go: (n: number) => void;
  week: number | null;
}) {
  const r = s.Report,
    p = r?.policy,
    d = s.Dashboard,
    c = s.Config,
    now = Date.now();
  if (
    !r ||
    r.delegate !== "active" ||
    !p ||
    !syncedNetwork(s) ||
    !fresh(r.headTime, now) ||
    !fresh(s.Node.HeadTime, now) ||
    r.address !== c.Address ||
    !c.Address ||
    c.Network !== s.NetworkName ||
    s.Node.Protocol !== PROTOCOL_026
  )
    return null;
  const { locale, count } = desktopFormat(s.Language),
    l = feeLabels(s.Language),
    k = policyLabels(s.Language);
  const { max, used, free } = capacity(
    r.staked,
    p.External,
    Math.min(p.Limit, p.MaxLimit),
  );
  const value = (n: bigint | null) => formatXTZ(n, locale);
  const num = (n: number) => (Number.isInteger(n) && n >= 0 ? count(n) : "—");
  const delegated = /^\d{1,19}$/.test(p.Delegated) ? BigInt(p.Delegated) : null;
  const next = p.Pending?.[0],
    parts = week === null ? null : weeklyParts(d.Rewards, d.RewardTime);
  const metric = (label: string, content: string) => (
    <div>
      <dt>{label}</dt>
      <dd>{content}</dd>
    </div>
  );
  return (
    <section className="db-panel policy-overview">
      <div className="line">
        <h3>{l("title")}</h3>
        <button className="text" onClick={() => go(2)}>
          {l("manage")}
          <ChevronRight />
        </button>
      </div>
      <dl>
        {metric(k("used"), value(used))}
        {metric(l("stakers"), num(p.Stakers))}
        {metric(l("deleg"), value(delegated))}
        {metric(l("delegates"), num(p.Delegators))}
        {metric(k("limit"), value(max))}
        {metric(k("available"), value(free))}
        {metric(k("fee"), fieldText(p.Edge, 7, locale) + "%")}
        {!c.WatchOnly &&
          metric(
            l("payout"),
            c.PayoutFee
              ? Number(c.PayoutFee).toLocaleString(locale) + "% · " + l("local")
              : l("none"),
          )}
      </dl>
      <small>{l("note")}</small>
      {next && (
        <div className="policy-next">
          {l("next")} {num(next.Cycle)} · {fieldText(next.Edge, 7, locale)}% · ×
          {fieldText(next.Limit, 6, locale)}
        </div>
      )}
      {parts && Number(parts.own + parts.edge + parts.gross) / 1e6 === week && (
        <div className="policy-rewards">
          <h3>{l("income")} · TzKT</h3>
          <dl>
            {metric(l("own"), value(parts.own))}
            {metric(l("cut"), value(parts.edge))}
            {metric(l("gross"), value(parts.gross))}
          </dl>
          <small>{l("grossHint")}</small>
        </div>
      )}
    </section>
  );
}
