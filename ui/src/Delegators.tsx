import { useEffect, useMemo, useState } from "react";
import {
  ArrowRight,
  Check,
  Clock3,
  RefreshCw,
  Users,
  TriangleAlert,
} from "lucide-react";
import { Layers } from "./Layers";
import { desktopFormat } from "./ru";
import { requestDelegators, type State } from "./wire";
import { fresh } from "./wizardFlow";
import { syncedNetwork } from "./QuickLaunch";
import { delegatorLabels } from "./delegatorLocales";
import { participantView } from "./delegatorMath";
import { DelegatorCharts } from "./delegatorCharts";
import { DelegatorTable } from "./delegatorTable";
import type { Directory, Period } from "./delegatorTypes";
import "./delegatorPage.css";

type Props = {
  s: State;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
  go: (page: number) => void;
  editPolicy: () => void;
};

export function Delegators({ s, busy, send, go, editPolicy }: Props) {
  const { Config: c, Delegators: status, Language: lang } = s;
  const t = delegatorLabels(lang),
    { locale, titles, count } = desktopFormat(lang);
  const network = c.Network,
    net = network === "mainnet" ? "Mainnet" : "Shadownet";
  const address = c.Address,
    profile = network + ":" + address;
  const enabled = !!(address && status?.Enabled && network === s.NetworkName);
  const revision = enabled ? (status?.Revision ?? "") : "";
  const [snapshot, receive] = useState<Directory | null>(null);
  const [failed, fail] = useState(false),
    [attempt, retry] = useState(0);
  const [days, setDays] = useState<Period>(30);
  const [exported, markExport] = useState(false);
  useEffect(() => {
    if (!exported) return;
    const id = window.setTimeout(() => markExport(false), 4500);
    return () => window.clearTimeout(id);
  }, [exported]);

  // История загружается только на открытой вкладке, при изменении ревизии.
  useEffect(() => {
    fail(false);
    if (!revision) {
      receive(null);
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    requestDelegators(signal)
      .then((data) => {
        if (signal.aborted) return;
        if (
          data?.Network === network &&
          data.Baker === address &&
          data.Revision === revision
        )
          receive(data);
        else fail(true);
      })
      .catch(() => {
        if (!signal.aborted) fail(true);
      });
    return () => controller.abort();
  }, [address, network, revision, attempt]);

  const source =
    revision && snapshot?.Network === network && snapshot.Baker === address
      ? snapshot
      : null;
  const view = useMemo(
    () => (source ? participantView(source, days) : null),
    [source, days],
  );
  const now = Date.now();
  const report =
    syncedNetwork(s) &&
    fresh(s.Node.HeadTime, now) &&
    s.Report?.address === address &&
    s.Report.delegate === "active" &&
    fresh(s.Report.headTime, now)
      ? s.Report
      : null;
  const command = (action: string) =>
    send("delegators", action + ":" + profile);
  if (!enabled)
    return (
      <div className="dg-intro" data-testid="delegators">
        <section className="hero">
          <Layers active={false} />
          <div className="heroBody">
            <div className="eyebrow">
              <Users />
              {net} · TzKT
            </div>
            <h2>{t.intro}</h2>
            <p>{address ? t.consent : t.noAddress}</p>
            {address ? (
              <>
                <div className="dg-address">{address}</div>
                <button
                  data-testid="delegators-enable"
                  className="primary white"
                  disabled={busy || network !== s.NetworkName}
                  onClick={() => command("on")}
                >
                  {t.enable}
                  <ArrowRight />
                </button>
              </>
            ) : (
              <button className="primary white" onClick={() => go(2)}>
                {titles[2]}
                <ArrowRight />
              </button>
            )}
          </div>
        </section>
        <p>
          {t.sourceNote} {t.historyNote}
        </p>
      </div>
    );

  const localFailure = failed || !!(source && !view);
  const loading =
    !localFailure &&
    (status?.Busy || (!!revision && source?.Revision !== revision));
  const problem = localFailure
    ? "error"
    : loading
      ? "loading"
      : (status?.Status ?? "waiting");
  const canExport =
    !busy && problem === "ready" && !!source && source.Revision === revision;
  const openPayout = () => go(5);
  const save = async () => {
    if (!canExport) return;
    markExport(false);
    if (await send("delegatorsCSV", [profile, revision, days].join(":")))
      markExport(true);
  };
  const last = view?.data[view.data.length - 1];
  const stamp = last
    ? new Date(last.time * 1000).toLocaleString(locale, {
        day: "numeric",
        month: "short",
        hour: "2-digit",
        minute: "2-digit",
      })
    : "";
  const controls = (
    <div className="dg-source">
      <small title={address + " · " + t.sourceNote}>
        TzKT · {net} · {address.slice(0, 7)}…{address.slice(-5)}
        {last && source && (
          <>
            {" "}
            · {t.asOf} {stamp} · {t.block} {count(source.Level)}
          </>
        )}
      </small>
      <button
        data-testid="delegators-refresh"
        disabled={busy || (!localFailure && !status?.CanRefresh)}
        onClick={() =>
          localFailure ? retry((n) => n + 1) : command("refresh")
        }
      >
        <RefreshCw />
        {t.refresh}
      </button>
      <button
        className="dg-disable"
        data-testid="delegators-disable"
        disabled={busy}
        onClick={() => command("off")}
      >
        {t.disable}
      </button>
    </div>
  );
  const notice =
    problem !== "off" && problem !== "ready" ? (
      <div
        role="status"
        className={
          "dg-state " +
          (problem === "waiting" || problem === "loading" ? "" : "dg-warning")
        }
      >
        {problem === "waiting" || problem === "loading" ? (
          <Clock3 />
        ) : (
          <TriangleAlert />
        )}
        {problem === "stale" && !source ? t.error : t[problem]}
      </div>
    ) : null;
  return (
    <div className="delegators" data-testid="delegators">
      {notice}
      {exported && (
        <div className="dg-state dg-saved" role="status">
          <Check />
          {t.csvDone}
        </div>
      )}
      {view && source ? (
        <>
          <DelegatorCharts
            lang={lang}
            data={view.data}
            days={days}
            setDays={setDays}
            report={report}
            due={view.due}
            openPayout={openPayout}
            edit={editPolicy}
            showTable={() =>
              document
                .getElementById("participants")
                ?.scrollIntoView({ block: "start" })
            }
          />
          <DelegatorTable
            lang={lang}
            days={days}
            net={net}
            rows={view.rows}
            payouts={source.Payouts}
            canExport={canExport}
            onExport={save}
            onPayouts={openPayout}
          />
        </>
      ) : null}
      {controls}
    </div>
  );
}
