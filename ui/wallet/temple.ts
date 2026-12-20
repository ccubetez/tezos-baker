// Native postMessage protocol in @temple-wallet/dapp 12 (client.ts, types.ts).
// The Go service checks this exact RPC's chain ID on connect and prepare.
// Pin it in Temple too, instead of inheriting the wallet's active network.
import {
  type Vote,
  type VoteDraft,
  validDraft,
  validVote,
  voteDraft,
} from "./governance";
import { type Payout, validPayout } from "./payout";
import { validPolicy, type Policy } from "./policy";
import { setNetworkName, t } from "./language";

const shadow = Object.freeze({
  name: "Shadownet",
  rpc: "https://rpc.shadownet.teztnets.com",
});
const main = Object.freeze({
  name: "Mainnet",
  rpc: "https://rpc.tzkt.io/mainnet",
});
type Network = typeof main | typeof shadow;
export function networkFor(chain: string, rpc?: string): Network {
  if (chain === "NetXsqzbfFenSTS" && (rpc === undefined || rpc === shadow.rpc))
    return shadow;
  if (chain === "NetXdQprcVkpaWU" && rpc === main.rpc) return main;
  throw new TempleError(t("sessionChanged"), true);
}
const BASE58 = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz";

export class TempleError extends Error {
  constructor(
    message: string,
    // True only before requesting a signature or sending an operation.
    readonly cancelled = false,
  ) {
    super(message);
    this.name = "TempleError";
  }
}

// Все форматы используют ненулевой префикс. Избыточные нули недопустимы.
async function decode58(value: string, prefix: number[], size: number) {
  if (!value || value[0] === "1") return null;
  let n = 0n;
  for (const char of value) {
    const digit = BASE58.indexOf(char);
    if (digit < 0) return null;
    n = 58n * n + BigInt(digit);
  }
  const bytes = new Uint8Array(prefix.length + size + 4);
  for (let i = bytes.length - 1; i >= 0; --i) {
    bytes[i] = Number(n & 255n);
    n >>= 8n;
  }
  if (n !== 0n || prefix.some((byte, i) => byte !== bytes[i])) return null;
  const hash = await crypto.subtle.digest("SHA-256", bytes.slice(0, -4));
  const checksum = new Uint8Array(await crypto.subtle.digest("SHA-256", hash));
  return bytes.slice(-4).every((byte, i) => byte === checksum[i])
    ? bytes.slice(prefix.length, -4)
    : null;
}

let connected: { manager: string; network: Network } | null = null;
let pending: AbortController | null = null;

// Disconnect aborts our wait. It cannot revoke a site permission in Temple
// or withdraw a request already displayed in a separate confirmation window.
export function disconnect() {
  connected = null;
  pending?.abort();
}

type Attempt = { signal: AbortSignal; dispatched: boolean };

async function exclusive<T>(action: (attempt: Attempt) => Promise<T>) {
  if (pending) throw new TempleError(t("waitPrevious"));
  const { protocol, hostname, port } = window.location;
  if (
    window.top !== window ||
    protocol !== "http:" ||
    hostname !== "127.0.0.1" ||
    !port
  ) {
    throw new TempleError(t("openLocal"), true);
  }
  pending = new AbortController();
  const attempt = { signal: pending.signal, dispatched: false };
  try {
    return await action(attempt);
  } catch (error) {
    const message =
      error instanceof TempleError
        ? error.message
        : attempt.dispatched
          ? t("unknown")
          : t("prepareFailed");
    throw new TempleError(message, !attempt.dispatched);
  } finally {
    pending = null;
  }
}

type StakeOperation = {
  kind: "transaction";
  to: string;
  amount: number;
  mutez: true;
  parameter: { entrypoint: "stake"; value: { prim: "Unit" } };
};

type PolicyOperation = {
  kind: "transaction";
  to: string;
  amount: 0;
  mutez: true;
  parameter: {
    entrypoint: "set_delegate_parameters";
    value: {
      prim: "Pair";
      args: [
        { int: string },
        { prim: "Pair"; args: [{ int: string }, { prim: "Unit" }] },
      ];
    };
  };
};

type PayoutOperation = {
  kind: "transaction";
  to: string;
  amount: number;
  mutez: true;
};
type Request =
  | "PING"
  | {
      type: "PERMISSION_REQUEST";
      network: { name: string; rpc: string };
      appMeta: { name: string };
      force: true;
    }
  | { type: "GET_CURRENT_PERMISSION_REQUEST" }
  | { type: "SIGN_REQUEST"; sourcePkh: string; payload: string }
  | {
      type: "OPERATION_REQUEST";
      sourcePkh: string;
      opParams: [StakeOperation | PolicyOperation] | PayoutOperation[];
    };

function request(attempt: Attempt, payload: Request): Promise<unknown> {
  const { signal } = attempt;
  const { origin } = window.location;
  const reqId = crypto.randomUUID();
  const ping = payload === "PING";
  const read = !ping && payload.type === "GET_CURRENT_PERMISSION_REQUEST";
  const sign = !ping && payload.type === "SIGN_REQUEST";
  const operation = sign || (!ping && payload.type === "OPERATION_REQUEST");
  const unavailable = t("unavailable");
  return new Promise((resolve, reject) => {
    const timer = setTimeout(
      () => {
        cleanup();
        reject(
          new TempleError(
            operation
              ? t("unknown")
              : ping || read
                ? unavailable
                : t("timeout"),
          ),
        );
      },
      ping ? 3000 : read ? 15000 : 180000,
    );
    function cleanup() {
      clearTimeout(timer);
      window.removeEventListener("message", receive);
      signal.removeEventListener("abort", stop);
    }
    function stop() {
      cleanup();
      reject(new TempleError(operation ? t("unknown") : t("interrupted")));
    }
    function receive(event: MessageEvent) {
      if (
        event.source !== window ||
        event.origin !== origin ||
        event.data?.reqId !== reqId
      )
        return;
      const { type, payload: answer } = event.data;
      if (
        type !== "TEMPLE_PAGE_RESPONSE" &&
        type !== "TEMPLE_PAGE_ERROR_RESPONSE"
      )
        return;
      cleanup();
      if (type === "TEMPLE_PAGE_RESPONSE") {
        resolve(answer);
      } else if (answer === "NOT_GRANTED") {
        // Temple also sends NOT_GRANTED on automatic timeout or window close,
        // possibly while the wallet is still sending the operation. Do not
        // release the duplicate guard in these cases.
        reject(
          operation
            ? new TempleError(t("declined"))
            : new TempleError(t("permission")),
        );
      } else if (answer === "INVALID_PARAMS") {
        reject(new TempleError(t("params")));
      } else if (answer === "NOT_FOUND") {
        reject(new TempleError(t("notFound")));
      } else {
        // Never show arbitrary extension messages, RPC traces or operation data.
        reject(new TempleError(operation ? t("unknown") : t("noAccess")));
      }
    }
    if (signal.aborted) return stop();
    window.addEventListener("message", receive);
    signal.addEventListener("abort", stop);
    try {
      if (operation) attempt.dispatched = true;
      window.postMessage(
        { type: "TEMPLE_PAGE_REQUEST", reqId, payload },
        origin,
      );
    } catch {
      stop();
    }
  });
}

function record(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

async function validAddress(manager: unknown) {
  return (
    typeof manager === "string" &&
    manager.length === 36 &&
    /^tz[1-4]/.test(manager) &&
    !!(await decode58(
      manager,
      [6, 161, [159, 161, 164, 166][Number(manager[2]) - 1]],
      20,
    ))
  );
}
function checkPermission(
  permission: unknown,
  manager: string,
  network: Network,
) {
  if (!record(permission) || permission.rpc !== network.rpc) {
    connected = null;
    throw new TempleError(t("wrongRpc"));
  }
  if (permission.pkh !== manager) {
    connected = null;
    throw new TempleError(t("wrongAccount"));
  }
}

// Подключение только для чтения адреса не даёт разрешения локальному адаптеру
// запрашивать подписи. Для любой операции нужен отдельный сеанс с известным адресом.
export function connect(
  manager: string | null,
  chain = "NetXsqzbfFenSTS",
  rpc?: string,
): Promise<string> {
  return exclusive(async (attempt) => {
    connected = null;
    const network = networkFor(chain, rpc);
    setNetworkName(network.name);
    if (manager !== null && !(await validAddress(manager)))
      throw new TempleError(t("badAddress"));
    if ((await request(attempt, "PING")) !== "PONG")
      throw new TempleError(t("noPong"));
    const res = await request(attempt, {
      type: "PERMISSION_REQUEST",
      network,
      appMeta: { name: "Tezos Baker · " + network.name },
      force: true,
    });
    if (
      attempt.signal.aborted ||
      !record(res) ||
      res.type !== "PERMISSION_RESPONSE"
    )
      throw new TempleError(t("connectFailed"));
    if (
      typeof res.pkh !== "string" ||
      !(await validAddress(res.pkh)) ||
      attempt.signal.aborted
    )
      throw new TempleError(t("badAddress"));
    checkPermission(res, manager ?? res.pkh, network);
    if (manager !== null) connected = { manager, network };
    return res.pkh;
  });
}

async function checkSession(attempt: Attempt, manager: string) {
  const current = connected;
  if (!current || manager !== current.manager)
    throw new TempleError(t("connectFirst"));
  const res = await request(attempt, {
    type: "GET_CURRENT_PERMISSION_REQUEST",
  });
  if (attempt.signal.aborted || current !== connected)
    throw new TempleError(t("sessionChanged"));
  checkPermission(
    record(res) && res.type === "GET_CURRENT_PERMISSION_RESPONSE"
      ? res.permission
      : null,
    manager,
    current.network,
  );
}

async function submitOperation(
  attempt: Attempt,
  manager: string,
  op: StakeOperation | PolicyOperation | PayoutOperation[],
) {
  await checkSession(attempt, manager);
  const sent = await request(attempt, {
    type: "OPERATION_REQUEST",
    sourcePkh: manager,
    opParams: Array.isArray(op) ? op : [op],
  });
  if (
    !record(sent) ||
    sent.type !== "OPERATION_RESPONSE" ||
    typeof sent.opHash !== "string" ||
    sent.opHash.length !== 51 ||
    !sent.opHash.startsWith("o") ||
    !(await decode58(sent.opHash, [5, 116], 32)) ||
    attempt.signal.aborted ||
    manager !== connected?.manager
  ) {
    throw new TempleError(t("unknown"));
  }
  return sent.opHash;
}

export type BindPlan = {
  Payload: string;
  Branch: string;
  Counter: string;
  Gas: string;
  Fee: string;
  Level: number;
};

// Неотрицательные целые в операциях Tezos записываются в формате Zarith.
function nat(value: string) {
  let n = BigInt(value);
  const bytes: number[] = [];
  do {
    const next = Number(n & 127n);
    n >>= 7n;
    bytes.push(n ? next | 128 : next);
  } while (n);
  return bytes;
}

// Собираем ровно одну смену ключа. Произвольные байты от страницы,
// контроллера или RPC в запрос подписи не передаём.
async function bindPayload(manager: string, pk: string, plan: BindPlan) {
  const invalid = new TempleError(t("invalidBind"));
  if (
    typeof manager !== "string" ||
    manager.length !== 36 ||
    !manager.startsWith("tz1") ||
    typeof pk !== "string" ||
    pk.length !== 54 ||
    !pk.startsWith("edpk") ||
    !record(plan)
  )
    throw invalid;
  const { Branch, Payload, Counter, Fee, Gas, Level } = plan;
  if (
    typeof Branch !== "string" ||
    Branch.length !== 51 ||
    !Branch.startsWith("B") ||
    typeof Payload !== "string" ||
    !Number.isSafeInteger(Level) ||
    Level < 1 ||
    Level > 2147483647 ||
    Fee !== "2000" ||
    Gas !== "15000" ||
    typeof Counter !== "string" ||
    !/^[1-9][0-9]{0,18}$/.test(Counter) ||
    BigInt(Counter) > 9223372036854775807n
  )
    throw invalid;
  const [branch, address, publicKey] = await Promise.all([
    decode58(Branch, [1, 52], 32),
    decode58(manager, [6, 161, 159], 20),
    decode58(pk, [13, 15, 37, 217], 32),
  ]);
  if (!branch || !address || !publicKey) throw invalid;

  // 03 — watermark операции менеджера. 72 — update_consensus_key.
  // Источник tz1, лимит хранилища 0, ключ edpk без BLS-доказательства.
  const canonical = [
    0x03,
    ...branch,
    0x72,
    0x00,
    ...address,
    ...nat(Fee),
    ...nat(Counter),
    ...nat(Gas),
    0x00,
    0x00,
    ...publicKey,
    0x00,
  ]
    .map((byte) => byte.toString(16).padStart(2, "0"))
    .join("");
  if (Payload !== canonical) throw invalid;
  return canonical;
}

// Temple разбирает запрос с префиксом 03 и показывает Transaction.
// Проверка самой подписи, состояния сети и отправка выполняются в контроллере.
export function bind(
  manager: string,
  pk: string,
  plan: BindPlan,
): Promise<string> {
  return exclusive(async (attempt) => {
    const payload = await bindPayload(manager, pk, plan);
    return signChecked(attempt, manager, payload);
  });
}

// Внутренний вызов только после независимой сборки одной допустимой операции.
async function signChecked(attempt: Attempt, manager: string, payload: string) {
  await checkSession(attempt, manager);
  const result = await request(attempt, {
    type: "SIGN_REQUEST",
    sourcePkh: manager,
    payload,
  });
  if (
    !record(result) ||
    result.type !== "SIGN_RESPONSE" ||
    typeof result.signature !== "string"
  )
    throw new TempleError(t("noSignature"));
  const { signature } = result;
  const valid =
    (signature.length === 99 &&
      signature.startsWith("edsig") &&
      (await decode58(signature, [9, 245, 205, 134, 18], 64))) ||
    (signature.length === 96 &&
      signature.startsWith("sig") &&
      (await decode58(signature, [4, 130, 43], 64)));
  if (!valid || attempt.signal.aborted || manager !== connected?.manager)
    throw new TempleError(t("badSignature"));
  return signature;
}

// Проверяем контрольные суммы до показа данных пользователю и ещё раз
// при сборке операции. Отклоняем сессии другого адреса или другой сети.
export async function voteEnvelope(manager: string, plan: Vote) {
  return (
    typeof manager === "string" &&
    manager.startsWith("tz1") &&
    (await validAddress(manager)) &&
    !!(await decode58(plan.Proposal, [2, 170], 32)) &&
    (!plan.Branch || !!(await decode58(plan.Branch, [1, 52], 32))) &&
    (!plan.Hash || !!(await decode58(plan.Hash, [5, 116], 32)))
  );
}

// https://octez.tezos.com/docs/shell/p2p_api.html
// 03 — префикс подписи. 05 — поддержка одного хеша. 06 — один бюллетень.
async function votePayload(manager: string, expected: VoteDraft, plan: Vote) {
  const invalid = new TempleError(t("changed"));
  if (
    !validDraft(expected) ||
    !validVote(plan, true) ||
    JSON.stringify(voteDraft(plan)) !== JSON.stringify(voteDraft(expected)) ||
    typeof manager !== "string" ||
    manager.length !== 36 ||
    !manager.startsWith("tz1")
  )
    throw invalid;
  const { Branch, Payload, Period, Proposal, Choice } = plan;
  const [branch, address, proposal] = await Promise.all([
    decode58(Branch, [1, 52], 32),
    decode58(manager, [6, 161, 159], 20),
    decode58(Proposal, [2, 170], 32),
  ]);
  if (!branch || !address || !proposal) throw invalid;
  const period = new Uint8Array(4);
  new DataView(period.buffer).setInt32(0, Period, false);
  const bytes = [
    0x03,
    ...branch,
    Choice === "support" ? 0x05 : 0x06,
    0x00,
    ...address,
    ...period,
  ];
  if (Choice === "support") bytes.push(0, 0, 0, 32, ...proposal);
  else bytes.push(...proposal, { yay: 0, nay: 1, pass: 2 }[Choice]);
  const canonical = bytes
    .map((byte) => byte.toString(16).padStart(2, "0"))
    .join("");
  if (Payload !== canonical) throw invalid;
  return canonical;
}

export function vote(
  manager: string,
  chain: string,
  rpc: string,
  expected: VoteDraft,
  plan: Vote,
  mainnetConfirmed: boolean,
): Promise<string> {
  return exclusive(async (attempt) => {
    const network = networkFor(chain, rpc);
    if (
      !rpc ||
      connected?.network !== network ||
      mainnetConfirmed !== (network.name === "Mainnet")
    )
      throw new TempleError(t("sessionChanged"));
    const payload = await votePayload(manager, expected, plan);
    const signature = await signChecked(attempt, manager, payload);
    // Если во время подтверждения сменился аккаунт, подпись не уходит узлу.
    await checkSession(attempt, manager);
    return signature;
  });
}

export function stake(manager: string, mutez: string): Promise<string> {
  return exclusive(async (attempt) => {
    if (
      typeof mutez !== "string" ||
      !/^[1-9][0-9]{0,15}$/.test(mutez) ||
      !Number.isSafeInteger(Number(mutez))
    ) {
      throw new TempleError(t("invalidStake"));
    }
    return submitOperation(attempt, manager, {
      kind: "transaction",
      to: manager,
      amount: Number(mutez),
      mutez: true,
      parameter: { entrypoint: "stake", value: { prim: "Unit" } },
    });
  });
}

// https://octez.tezos.com/docs/ushuaia2/staking.html#staking-policy-configuration
// Только перевод 0 XTZ самому делегату. Параметры собираем из проверенных целых.
export function setPolicy(manager: string, draft: Policy): Promise<string> {
  return exclusive(async (attempt) => {
    if (!validPolicy(draft)) throw new TempleError(t("changed"));
    return submitOperation(attempt, manager, {
      kind: "transaction",
      to: manager,
      amount: 0,
      mutez: true,
      parameter: {
        entrypoint: "set_delegate_parameters",
        value: {
          prim: "Pair",
          args: [
            { int: String(draft.Limit) },
            {
              prim: "Pair",
              args: [{ int: String(draft.Edge) }, { prim: "Unit" }],
            },
          ],
        },
      },
    });
  });
}

// Проверяем Base58Check каждого адреса до обращения к Temple. В память
// запроса копируем только адрес и количество микротезов до первого await.
export function payout(manager: string, batch: Payout): Promise<string> {
  return exclusive(async (attempt) => {
    if (!validPayout(manager, batch)) throw new TempleError(t("changed"));
    const transfers: PayoutOperation[] = batch.Lines.map(
      ({ Address, Amount }) => ({
        kind: "transaction",
        to: Address,
        amount: Number(Amount),
        mutez: true,
      }),
    );
    if (
      !(await Promise.all(transfers.map((op) => validAddress(op.to)))).every(
        Boolean,
      )
    )
      throw new TempleError(t("badRecipient"));
    return submitOperation(attempt, manager, transfers);
  });
}
