import { InputSender, type SessionInput } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, sessions } from "./client";
import { S, emit, localMsgs, refreshList, saveLocalMsgs, tsDate, type LocalMsg } from "./store";

// randomUUID needs a secure context; the dev server is often reached over plain http on the LAN.
function newKey(): string {
  const b = crypto.getRandomValues(new Uint8Array(16));
  return "web-" + Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
}

function update(key: string, ikey: string, patch: Partial<LocalMsg>) {
  const list = localMsgs(key).map((m) => (m.ikey === ikey ? { ...m, ...patch } : m));
  saveLocalMsgs(key, list);
  emit();
}

async function deliver(key: string, sessionId: bigint, m: LocalMsg) {
  try {
    await sessions.sendInput({ sessionId, text: m.text, idempotencyKey: m.ikey });
    const r = S.roots.get(key);
    if (r) r.over = false;
    update(key, m.ikey, { status: "sent", error: undefined });
    refreshList(300);
  } catch (e) {
    update(key, m.ikey, { status: "failed", error: handleApiError(e) });
  }
}

/** Keeps the operator's text in this browser until the daemon's input list shows it, and sends it once. */
export async function sendLocal(key: string, sessionId: bigint, text: string, after: bigint) {
  const m: LocalMsg = { ikey: newKey(), text, at: Date.now(), after: String(after), status: "sending" };
  saveLocalMsgs(key, [...localMsgs(key), m]);
  emit();
  await deliver(key, sessionId, m);
}

/** Retries under the same idempotency key, so a send that did land is not doubled. */
export function retryLocal(key: string, sessionId: bigint, m: LocalMsg) {
  update(key, m.ikey, { status: "sending" });
  void deliver(key, sessionId, m);
}

export function dropLocal(key: string, ikey: string) {
  saveLocalMsgs(key, localMsgs(key).filter((m) => m.ikey !== ikey));
  emit();
}

/* ---------- reconciling local sends with the daemon's inputs ---------- */

const SELF_KEY = "coagent.self";
// Browser and daemon clocks differ; an input received this long before the send still matches it.
const SKEW_MS = 5 * 60_000;

/** This client's API client id, learned from the first send matched to a daemon input; "" until then. */
export function selfId(): string {
  try {
    return localStorage.getItem(SELF_KEY) ?? "";
  } catch {
    return "";
  }
}

/**
 * Pairs local sends with the daemon's human inputs: same text, received no earlier than the send minus the
 * clock skew, oldest first, one input per send. Inputs carry no idempotency key, so text and time are all there is.
 */
export function matchLocal(inputs: SessionInput[], mine: LocalMsg[]): Map<string, SessionInput> {
  const self = selfId();
  const used = new Set<bigint>();
  const out = new Map<string, SessionInput>();
  for (const m of [...mine].sort((a, b) => a.at - b.at)) {
    const x = inputs.find(
      (y) =>
        !used.has(y.id) &&
        y.sender === InputSender.HUMAN &&
        (!self || y.senderId === self) &&
        y.text === m.text &&
        (tsDate(y.receivedAt)?.getTime() ?? 0) >= m.at - SKEW_MS,
    );
    if (!x) continue;
    used.add(x.id);
    out.set(m.ikey, x);
  }
  return out;
}

/** Drops the local copies the daemon now shows, and remembers whose client id they came back under. */
export function settleLocal(key: string, matched: Map<string, SessionInput>) {
  if (!matched.size) return;
  const ids = new Set([...matched.values()].map((x) => x.senderId).filter(Boolean));
  if (ids.size === 1 && !selfId()) {
    try {
      localStorage.setItem(SELF_KEY, [...ids][0]);
    } catch {
      // without it, older inputs from this client are labelled by their client id
    }
  }
  saveLocalMsgs(key, localMsgs(key).filter((m) => !matched.has(m.ikey)));
  emit();
}
