import { InputSender, type SessionInput } from "../gen/coagent/v1/coagent_pb";
import { files, handleApiError, sessions } from "./client";
import { S, emit, localMsgs, refreshList, saveLocalMsgs, tsDate, type LocalMsg } from "./store";

const pendingFiles = new Map<string, File[]>();
const LOST_FILE = "The file is no longer in this page. Discard this message and add it again.";
let recovered = false;

export function recoverInterruptedUploads() {
  if (recovered) return;
  recovered = true;
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const storageKey = localStorage.key(i);
      if (!storageKey?.startsWith("coagent.sent.")) continue;
      const key = storageKey.slice("coagent.sent.".length);
      const list = localMsgs(key);
      if (!list.some((m) => m.status === "sending" && m.files?.some((f) => !f.path))) continue;
      saveLocalMsgs(key, list.map((m) =>
        m.status === "sending" && m.files?.some((f) => !f.path) ? { ...m, status: "failed", error: LOST_FILE } : m,
      ));
    }
  } catch {
    // Storage may be unavailable; the live page still keeps file bytes in memory.
  }
}

// randomUUID needs a secure context; the dev server is often reached over plain http on the LAN.
export function newKey(): string {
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
    for (const [i, file] of (m.files ?? []).entries()) {
      if (file.path) continue;
      const body = pendingFiles.get(m.ikey)?.[i];
      if (!body) throw new Error(LOST_FILE);
      const uploaded = await files.uploadFile({
        sessionId, name: file.name, content: new Uint8Array(await body.arrayBuffer()),
      });
      file.path = uploaded.path;
      update(key, m.ikey, { files: m.files });
    }
    await sessions.sendInput({
      sessionId, text: m.text, idempotencyKey: m.ikey, filePaths: m.files?.map((f) => f.path!) ?? [],
    });
    pendingFiles.delete(m.ikey);
    const r = S.roots.get(key);
    if (r) r.over = false;
    update(key, m.ikey, { status: "sent", error: undefined });
    refreshList(300);
  } catch (e) {
    update(key, m.ikey, { status: "failed", error: handleApiError(e) });
  }
}

/** Keeps the operator's text in this browser until the daemon's input list shows it, and sends it once. */
export async function sendLocal(key: string, sessionId: bigint, text: string, after: bigint, added: File[] = []) {
  const m: LocalMsg = {
    ikey: newKey(), text, at: Date.now(), after: String(after), status: "sending",
  };
  if (added.length) {
    m.files = added.map((f) => ({ name: f.name, size: f.size }));
    pendingFiles.set(m.ikey, added);
  }
  saveLocalMsgs(key, [...localMsgs(key), m]);
  emit();
  await deliver(key, sessionId, m);
}

/** Retries under the same idempotency key, so a send that did land is not doubled. */
export function retryLocal(key: string, sessionId: bigint, ikey: string) {
  const m = localMsgs(key).find((x) => x.ikey === ikey);
  if (!m) return;
  update(key, ikey, { status: "sending" });
  return deliver(key, sessionId, m);
}

export function dropLocal(key: string, ikey: string) {
  pendingFiles.delete(ikey);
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

/** Inputs carry no idempotency key, so text, file paths and receipt time pair each send with one human input.
 * The oldest send matches first; the skew allows for differing browser and daemon clocks. */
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
        y.files.length === (m.files?.length ?? 0) &&
        y.files.every((file, i) => !!m.files?.[i].path && file.path === m.files[i].path) &&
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
  matched.forEach((_, ikey) => pendingFiles.delete(ikey));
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
