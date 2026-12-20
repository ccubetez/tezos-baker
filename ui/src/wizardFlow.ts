import type { Report, State } from "./wire";

export const MAINNET = "NetXdQprcVkpaWU";
export const SHADOWNET = "NetXsqzbfFenSTS";

// Источником переходов служат проверенные данные узла. Таймер не включает подпись.
export function fresh(time: string, now: number) {
  const age = now - Date.parse(time);
  return age >= -15000 && age <= 60000;
}

export function estimateActivation(r: Report, now: number) {
  if (
    !fresh(r.headTime, now) ||
    r.pendingCycle <= r.cycle ||
    r.activationLevel <= r.level ||
    r.blockDelay <= 0
  )
    return null;
  const time =
    Date.parse(r.headTime) +
    (r.activationLevel - r.level) * r.blockDelay * 1000;
  if (!Number.isSafeInteger(time) || time <= now || time > 8.64e15) return null;
  const seconds = Math.ceil((time - now) / 1000);
  return {
    time,
    clock: [
      Math.floor(seconds / 3600),
      Math.floor(seconds / 60) % 60,
      seconds % 60,
    ]
      .map((n) => String(n).padStart(2, "0"))
      .join(":"),
  };
}
export function deriveStep(s: State, now: number) {
  const cfg = s.Config,
    watch = cfg.WatchOnly,
    key = s.LocalKey,
    r = s.Report;
  if (cfg.Wizard === "welcome") return "welcome";
  if (s.Phase === "planning" || (s.Task && s.Task !== "node"))
    return s.Task === "planSnapshot" ||
      (s.Version && (s.LocalServices || watch))
      ? "download"
      : "preparing";
  if (!s.Task) {
    if (!s.Version || (!watch && !s.LocalNode)) return "install";
    if (!watch && !s.LocalServices) return "servicesInstall";
    return s.Fresh ? "snapshot" : "start";
  }
  if (
    s.Phase !== "ready" ||
    !s.NetworkID ||
    s.Node.ChainID !== s.NetworkID ||
    !s.Node.Synced ||
    !fresh(s.Node.HeadTime, now)
  )
    return "sync";
  if (!cfg.Address) return "address";
  if (!r || r.address !== cfg.Address || !fresh(r.headTime, now))
    return "checking";
  if (watch) return "observe";
  if (s.Baker !== "off") return "baking";
  if (s.PendingAction === "error") return "journal";
  if (
    s.PendingAction === "stake" ||
    s.PendingAction === "bind" ||
    s.PendingAction === "policy"
  )
    return "previous";
  if (r.delegate !== "active")
    return !r.balance || r.balance === "0" ? "fund" : "register";
  if (r.forbidden) return "restricted";
  const local =
    key.State === "ready" && !!key.Address && key.Address !== cfg.Address;
  if (r.pending || r.pendingCount) {
    if (
      local &&
      r.pendingCount === 1 &&
      r.pending === key.Address &&
      r.pendingCycle > 0
    )
      return "countdown";
    return "foreign";
  }
  if (!r.ready || !r.consensus) return "stake";
  if (!s.LocalServices || !s.LocalNode) return "missing";
  if (key.State === "blocked" || (key.State === "ready" && !local))
    return "blocked";
  if (!local) return "create";
  if (r.consensus !== key.Address) return "bind";
  if (s.DAL !== "ready") return "dal";
  if (s.ManagedSigner !== "ready" || s.Signer !== "ready") return "signer";
  return "launch";
}

export const steps = {
  welcome: 0,
  preparing: 1,
  install: 1,
  servicesInstall: 1,
  download: 2,
  snapshot: 2,
  start: 2,
  sync: 2,
  address: 3,
  checking: 3,
  observe: 3,
  fund: 3,
  register: 3,
  restricted: 3,
  journal: 3,
  previous: 4,
  stake: 4,
  missing: 5,
  foreign: 5,
  countdown: 5,
  blocked: 5,
  create: 5,
  bind: 5,
  dal: 6,
  signer: 6,
  launch: 7,
  baking: 7,
} as const;
