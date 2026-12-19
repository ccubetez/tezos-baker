import { useState } from "react";
import {
  ArrowRight,
  BadgePercent,
  CalendarRange,
  CircleAlert,
  Coins,
  Globe2,
  Pause,
  RefreshCw,
  Settings2,
  Users,
} from "lucide-react";
import { PayoutFee } from "./BakerFees";
import { PayoutBatch } from "./PayoutBatch";
import { PayoutTables } from "./PayoutTables";
import { payoutFormat, type PayoutProps } from "./payoutFormat";
import { payoutLabels } from "./payoutLocales";
import { displayMinimum, parseMinimum, validFirst } from "./payoutMath";
import type { Language } from "./ru";
import type { State } from "./wire";
import type { PayoutState } from "./payoutTypes";
import "./payouts.css";

export const payoutTitle = (lang: Language) => payoutLabels(lang)("title");
type Props = Omit<PayoutProps, "p"> & { go: (page: number) => void };

function PayoutSetup({
  s,
  p,
  busy,
  send,
  close,
}: PayoutProps & { close: () => void }) {
  const { l, t, locale } = payoutFormat(s.Language);
  const c = s.Config;
  const current = s.Report?.cycle || 0;
  const first = p.Cycles?.[0]?.Cycle;
  const [start, changeStart] = useState<string | null>(null);
  const [minimum, changeMinimum] = useState(() =>
    displayMinimum(p.Minimum, locale),
  );
  const [consent, agree] = useState(false);
  const chosen =
    first !== undefined
      ? String(first)
      : (start ??
        (p.Enabled ? String(p.Start) : current > 0 ? String(current - 1) : ""));
  const startOK = first !== undefined || validFirst(chosen, current);
  const min = parseMinimum(minimum);
  const edit = p.Enabled;
  const blocked = busy || p.Busy || s.Wallet?.Busy || (edit && !!p.Pending);
  const disabled =
    blocked ||
    !p.Ready ||
    !startOK ||
    min === null ||
    c.PayoutFee === "" ||
    (!edit && !consent) ||
    (edit && p.Minimum === min && String(p.Start) === chosen);
  const submit = async (on: boolean) => {
    const value = [
      c.Network,
      c.Address,
      on ? "on" : "off",
      on ? chosen : p.Start,
      on ? min : p.Minimum,
      c.PayoutFee,
    ].join(":");
    if (await send("payoutSetup", value)) close();
  };
  return (
    <div data-testid="payout-setup" className="po-settings">
      <PayoutFee
        key={[c.Address, c.Network, s.Language, c.PayoutFee].join(":")}
        s={s}
        busy={busy || p.Busy || s.Wallet?.Busy}
        send={send}
      />
      <section className="panel">
        <h3 className="flex">
          <Settings2 />
          {l("automatic")}
        </h3>
        <div className="po-fields">
          <label>
            {l("start")}
            <input
              type="text"
              data-testid="payout-start"
              inputMode="numeric"
              autoComplete="off"
              disabled={blocked || first !== undefined}
              value={chosen}
              onChange={(e) => changeStart(e.target.value)}
              aria-invalid={!startOK}
            />
            {first === undefined && current > 0 && (
              <small className={!startOK ? "po-error" : ""}>
                {l("range")} · {Math.max(0, current - 60)}–{current - 1}.{" "}
                {l("firstHint")}
              </small>
            )}
          </label>
          <label>
            {l("minimum")} · XTZ
            <input
              type="text"
              data-testid="payout-min"
              inputMode="decimal"
              autoComplete="off"
              disabled={blocked || !!p.Pending}
              value={minimum}
              onChange={(e) => changeMinimum(e.target.value)}
              aria-invalid={min === null}
            />
            <small className={min === null ? "po-error" : ""}>
              {min === null ? l("minError") : l("minHint")}
            </small>
          </label>
        </div>
        <div className="po-rate">
          <BadgePercent />
          <div>
            {c.PayoutFee === ""
              ? l("saveRate")
              : l("commission") +
                " · " +
                Number(c.PayoutFee).toLocaleString(locale) +
                "%"}
            <small>{l("lockRate")}</small>
          </div>
        </div>
        {!edit && (
          <label className="po-check">
            <input
              type="checkbox"
              data-testid="payout-consent"
              disabled={blocked}
              checked={consent}
              onChange={(e) => {
                if (e.target.checked && startOK) changeStart(chosen);
                agree(e.target.checked);
              }}
            />
            {l("consent")}
          </label>
        )}
        <div className="po-controls">
          <button
            className="primary"
            data-testid="payout-enable"
            disabled={disabled}
            onClick={() => submit(true)}
          >
            {edit ? t("save") : p.Cycles?.length ? l("resume") : l("enable")}{" "}
            <ArrowRight />
          </button>
          {edit && (
            <button
              data-testid="payout-pause"
              disabled={busy || s.Wallet?.Busy}
              onClick={() => submit(false)}
            >
              <Pause />
              {l("pause")}
            </button>
          )}
        </div>
      </section>
    </div>
  );
}

function PayoutSummary({
  s,
  p,
  busy,
  send,
  expanded,
  toggle,
}: PayoutProps & { expanded: boolean; toggle: () => void }) {
  const { t, l, xtz, count } = payoutFormat(s.Language),
    c = s.Config;
  const network = c.Network === "mainnet" ? "Mainnet" : "Shadownet";
  const first = !p.Enabled && !p.Cycles?.length && !p.Pending;
  const item = p.Pending || p.Next;
  const last = p.Cycles?.[p.Cycles.length - 1];
  return (
    <section className="po-banner hero">
      <div className="po-banner-top">
        <span className="po-chip">
          <Globe2 />
          {network}
        </span>
        <code>{c.Address}</code>
        {!first && (
          <span className="po-chip">
            {p.Busy
              ? l("computing")
              : p.Enabled
                ? l("automatic") + " · " + l("on")
                : l("paused")}
          </span>
        )}
      </div>
      {first ? (
        <>
          <h2>{l("setup")}</h2>
          <p>{l("intro")}</p>
        </>
      ) : (
        <>
          <div className="po-kpis">
            <div>
              <span>
                <Coins />
                {p.Pending ? l("pending") : l("ready")}
              </span>
              <b>{xtz(item?.Total ?? 0)}</b>
            </div>
            <div>
              <span>
                <Users />
                {l("recipients")}
              </span>
              <b>{count(item?.Lines.length ?? 0)}</b>
            </div>
            <div>
              <span>
                <CalendarRange />
                {l("cycle")}
              </span>
              <b>{last ? count(last.Cycle) : "—"}</b>
            </div>
          </div>
          <div className="po-banner-end">
            <p>
              {l("minimum")} · {xtz(p.Minimum)}
            </p>
            {!c.WatchOnly && (
              <div className="po-controls">
                {p.Enabled && (
                  <button
                    data-testid="payout-refresh"
                    disabled={busy || p.Busy || !p.Ready || !!p.Pending}
                    onClick={() =>
                      send("payoutRefresh", [c.Network, c.Address].join(":"))
                    }
                  >
                    <RefreshCw />
                    {t("check")}
                  </button>
                )}
                <button
                  data-testid="payout-settings"
                  aria-expanded={expanded}
                  disabled={busy}
                  onClick={toggle}
                >
                  <Settings2 />
                  {t("settings")}
                </button>
              </div>
            )}
          </div>
        </>
      )}
    </section>
  );
}

function issue(p: PayoutState, lang: Language) {
  const l = payoutLabels(lang);
  switch (p.Problem) {
    case "ledger":
    case "invalid":
    case "unavailable":
    case "notFinal":
    case "verify":
    case "balance":
    case "locked":
    case "settings":
      return l(p.Problem);
    case "offline":
    case "stale":
      return l("blocked");
    case "":
      return p.Ready ? "" : l("blocked");
    default:
      return l("unavailable");
  }
}

function PayoutPage(props: PayoutProps) {
  const { s, p } = props,
    c = s.Config;
  const [showSettings, show] = useState<boolean | null>(null);
  const { l } = payoutFormat(s.Language);
  const expanded = showSettings ?? (!p.Enabled || c.PayoutFee === "");
  const problem = c.WatchOnly && !p.Problem ? "" : issue(p, s.Language);
  const fatal = p.Problem === "ledger";
  return (
    <div className="payouts" data-testid="payouts">
      {!fatal && (
        <PayoutSummary
          {...props}
          expanded={expanded}
          toggle={() => show(!expanded)}
        />
      )}
      {problem && (
        <div className="po-warning" role="status">
          <CircleAlert />
          {problem}
        </div>
      )}
      {!fatal && (
        <>
          {!c.WatchOnly && (p.Pending || (p.Enabled && p.Next)) && (
            <PayoutBatch
              key={JSON.stringify([
                p.Pending?.ID,
                p.Next?.ID,
                p.Next?.Lines,
                p.Minimum,
                p.Enabled,
              ])}
              {...props}
            />
          )}
          {!c.WatchOnly && expanded && (
            <PayoutSetup
              key={[p.Enabled, p.Start, p.Minimum, s.Language].join(":")}
              {...props}
              close={() => show(null)}
            />
          )}
          {!!(p.Cycles?.length || p.Due?.length || p.Batches?.length) && (
            <PayoutTables {...props} />
          )}
        </>
      )}
      <small>{l("scope")}</small>
    </div>
  );
}

export function Payouts({ s, busy, send, go }: Props) {
  const { t, l } = payoutFormat(s.Language),
    c = s.Config;
  if (!c.Address)
    return (
      <section className="panel">
        <h3>{l("setup")}</h3>
        <p>{l("intro")}</p>
        <button className="primary" onClick={() => go(2)}>
          {t("addAnAddress")}
          <ArrowRight />
        </button>
      </section>
    );
  if (!s.Payouts || c.Network !== s.NetworkName)
    return (
      <section className="panel" role="status">
        {t("waiting")}
      </section>
    );
  return (
    <PayoutPage
      key={[s.NetworkID, c.Address, c.WatchOnly, s.Payouts.Enabled].join(":")}
      s={s}
      p={s.Payouts}
      busy={busy}
      send={send}
    />
  );
}
