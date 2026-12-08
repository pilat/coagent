import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { useEffect, useRef, useState } from "react";
import {
  InputSender,
  OutputType,
  RuntimeState,
  SessionEventType,
  type Model,
  type OutputPreview,
  type Project,
  type SessionSummary,
} from "../gen/coagent/v1/coagent_pb";
import { discovery, handleApiError, isAbort, output, sessions } from "./client";

/** One live root as the tree knows it: the ListSessions summary plus what the open thread adds. */
export type Root = {
  id: bigint;
  key: string;
  name: string;
  project: string;
  projectDir: string;
  title: string;
  scheduled: boolean;
  workDir: string;
  model: string;
  effort: string;
  status: string;
  over: boolean;
  orch: boolean;
  /** The root runs in a temporary project, as the daemon says. */
  temp: boolean;
  /** The coagent-created worktree the root runs in; `project` is then the repository's project. Empty otherwise. */
  worktree: string;
  latest?: OutputPreview;
  /** Last activity in ms: newest output row or input. */
  at: number;
  state: RuntimeState;
  /** The last measured request and the model's window, in tokens; 0 when unknown. */
  ctx: number;
  win: number;
  /** Who sent the root's last ask, the input its answer belongs to; `askFrom` is the coordinator for SESSION. */
  ask: InputSender;
  askFrom: bigint;
  /** The open thread's tail: fresher than the list's state while it lasts. */
  runtime?: RuntimeState;
  heartbeatAt?: number;
};

export type StateKind = "working" | "replied" | "blocked" | "later" | "quiet";
export type RootState = { k: StateKind; word: string };

type View = "home" | "project" | "thread";
export type Back = "" | "home";

export const S = {
  loaded: false,
  error: null as string | null,
  conn: "connecting" as "connecting" | "live" | "retry",
  projects: [] as Project[],
  roots: new Map<string, Root>(),
  models: [] as Model[],
  view: "home" as View,
  proj: "",
  open: "",
  helper: "",
  process: "",
  call: "",
  phone: "nav" as "nav" | "main" | "helper",
  /** Where the phone thread's back button goes: set by a Home row, cleared by any other jump. */
  back: "" as Back,
  filter: null as null | "needs" | "working",
  shut: {} as Record<string, boolean>,
  statusOpen: lsGet("coagent.status.column") !== "0",
  /** Thread subscriptions, so a hint for the open root reaches it. */
  hint: new Map<string, Set<(type: SessionEventType) => void>>(),
};

const subs = new Set<() => void>();
export function emit() {
  subs.forEach((f) => f());
}
export function useStore() {
  const [, set] = useState(0);
  useEffect(() => {
    const f = () => set((x) => x + 1);
    subs.add(f);
    return () => {
      subs.delete(f);
    };
  }, []);
}

/**
 * Re-renders only when what `read` returns changes under `same`. `read` must return a primitive or a
 * fresh value comparable by `same`: roots are mutated in place, so a Root reference never changes.
 */
export function useSlice<T>(read: () => T, same: (a: T, b: T) => boolean = Object.is): T {
  const [, set] = useState(0);
  const value = read();
  const ref = useRef({ read, same, value });
  ref.current = { read, same, value };
  useEffect(() => {
    const f = () => {
      const c = ref.current;
      if (!c.same(c.read(), c.value)) set((x) => x + 1);
    };
    subs.add(f);
    return () => {
      subs.delete(f);
    };
  }, []);
  return value;
}

/** Element-wise Object.is, for a slice that is a list or tuple. */
export const sameList = <T,>(a: readonly T[], b: readonly T[]) => a.length === b.length && a.every((x, i) => Object.is(x, b[i]));

/* ---------- local storage: what this browser has seen and sent ---------- */

function lsGet(k: string): string | null {
  try {
    return localStorage.getItem(k);
  } catch {
    return null;
  }
}
function lsSet(k: string, v: string) {
  try {
    localStorage.setItem(k, v);
  } catch {
    // per-browser convenience only
  }
}

export function setStatusOpen(open: boolean) {
  S.statusOpen = open;
  lsSet("coagent.status.column", open ? "1" : "0");
  emit();
}

export function seenOf(key: string): bigint | null {
  const v = lsGet("coagent.seen." + key);
  return v ? BigInt(v) : null;
}
export function markSeen(key: string, id: bigint) {
  const cur = seenOf(key);
  if (cur == null || id > cur) lsSet("coagent.seen." + key, String(id));
}

export type LocalMsg = {
  ikey: string;
  text: string;
  at: number;
  /** The newest output id the thread had when this was sent; the message is drawn after it. */
  after: string;
  status: "sending" | "sent" | "failed";
  error?: string;
  files?: { name: string; size: number; path?: string }[];
};
export function localMsgs(key: string): LocalMsg[] {
  try {
    return JSON.parse(lsGet("coagent.sent." + key) ?? "[]") as LocalMsg[];
  } catch {
    return [];
  }
}
export function saveLocalMsgs(key: string, list: LocalMsg[]) {
  lsSet("coagent.sent." + key, JSON.stringify(list.slice(-200)));
}

/* ---------- derived ---------- */

export const tsDate = (t?: Timestamp) => (t ? timestampDate(t) : null);
const pad = (n: number) => String(n).padStart(2, "0");
export const hhmm = (d: Date) => pad(d.getHours()) + ":" + pad(d.getMinutes());

const HEARTBEAT_MS = 3500;

/** The root's answer belongs to a coordinator or an app: its replies and errors are theirs, not the operator's. */
const delegated = (r: Root) => r.ask === InputSender.SESSION || r.ask === InputSender.APP;
const sendFailed = (r: Root) => localMsgs(r.key).some((m) => m.status === "failed");

export function stateOf(r: Root): RootState {
  const rt = r.runtime ?? r.state;
  if ((r.heartbeatAt && Date.now() - r.heartbeatAt < HEARTBEAT_MS) || rt === RuntimeState.RUNNING || !r.over)
    return { k: "working", word: "Working" };
  if (sendFailed(r)) return { k: "blocked", word: "Not sent" };
  const seen = seenOf(r.key);
  const unread = !!r.latest && seen != null && r.latest.id > seen && !delegated(r);
  if (rt === RuntimeState.ERROR) return { k: unread ? "blocked" : "quiet", word: "Error" };
  if (r.status === "terminating") return { k: "quiet", word: "Ending" };
  if (unread) return { k: "replied", word: "Replied" };
  if (r.scheduled) return { k: "later", word: "Scheduled" };
  return { k: "quiet", word: "Idle" };
}
export const needs = (r: Root) => {
  const k = stateOf(r).k;
  return k === "replied" || k === "blocked" || sendFailed(r);
};

export const displayTitle = (r: Root) => r.title || "Untitled session";
/** A root's title as the tree holds it; `fallback`, then its id, when the tree does not hold it. */
export function rootLabel(id: bigint, fallback = ""): string {
  const r = S.roots.get(String(id));
  return r ? displayTitle(r) : fallback || `#${id}`;
}
export const mono = (r: Root) =>
  displayTitle(r)
    .split(/\s+/)
    .map((w) => w[0] ?? "")
    .join("")
    .slice(0, 2)
    .toUpperCase();

const LIFE_LINE: Partial<Record<OutputType, string>> = {
  [OutputType.SESSION_OPENED]: "Session opened",
  [OutputType.SESSION_CLOSED]: "Session closed",
  [OutputType.SESSION_REPLACED]: "Replaced by a new session",
};

/** How the daemon's /status reply starts. */
export const STATUS_HEAD = /^(## Session progress|📊 \*\*Session Status\*\*)/;

/** First readable line of a message, markdown marks stripped. */
export function firstLine(x?: { type: OutputType; content: string }): string {
  if (!x) return "";
  const life = LIFE_LINE[x.type];
  if (life) return life;
  if (STATUS_HEAD.test(x.content.trimStart())) return "Status report";
  const line =
    x.content
      .split("\n")
      .map((l) => l.trim())
      .find((l) => l && !l.startsWith("```") && !/^\|?[-:| ]+\|?$/.test(l)) ?? "";
  return line.replace(/^#+\s*|^[-*>]\s+|^\[.\]\s*/g, "").replace(/[`*_]/g, "");
}
export const previewLine = (p?: OutputPreview) => (p ? firstLine({ type: p.type, content: p.preview }) : "");

/* ---------- loading: one ListSessions call feeds the tree ---------- */

function toRoot(x: SessionSummary, old?: Root): Root {
  const key = String(x.id);
  // A root this browser has never seen counts as read up to now.
  if (seenOf(key) == null) markSeen(key, x.latestOutput?.id ?? 0n);
  return {
    id: x.id,
    key,
    name: x.name,
    project: x.projectName,
    projectDir: x.projectWorkDir,
    title: x.title,
    scheduled: x.scheduled,
    workDir: x.workDir,
    model: x.model,
    effort: x.effort,
    status: x.status,
    over: x.turnOver,
    orch: x.orchestrator,
    temp: x.temporary,
    worktree: x.worktreeName,
    latest: x.latestOutput,
    at: tsDate(x.lastActivity)?.getTime() ?? 0,
    state: x.state,
    ctx: Number(x.contextTokens),
    win: Number(x.contextWindow),
    ask: x.lastAskSender,
    askFrom: x.lastAskSenderSessionId,
    runtime: old?.runtime,
    heartbeatAt: old?.heartbeatAt,
  };
}

let inflight: Promise<void> | null = null;
let queued: Promise<void> | null = null;
let queuedProjects = false;

async function readList(withProjects: boolean) {
  try {
    const [p, s] = await Promise.all([withProjects ? discovery.listProjects({}) : null, sessions.listSessions({})]);
    if (p) S.projects = p.projects;
    S.roots = new Map(s.sessions.map((x) => [String(x.id), toRoot(x, S.roots.get(String(x.id)))]));
    S.loaded = true;
    S.error = null;
  } catch (err) {
    S.error = handleApiError(err);
  }
  emit();
}

/** One read at a time; calls made during a read share one more read after it, so they see their own changes. */
function run(withProjects: boolean): Promise<void> {
  if (!inflight) {
    inflight = readList(withProjects).finally(() => (inflight = null));
    return inflight;
  }
  queuedProjects ||= withProjects;
  queued ??= inflight.then(() => {
    queued = null;
    const p = queuedProjects;
    queuedProjects = false;
    return run(p);
  });
  return queued;
}

/** Projects and sessions; after creating something, so a new project is known. */
export const loadAll = () => run(true);

let timer = 0;
let due = 0;
/** Re-reads the session list once after `ms`; a burst of calls costs one request. */
export function refreshList(ms = 500) {
  const at = Date.now() + ms;
  if (timer && due <= at) return;
  window.clearTimeout(timer);
  due = at;
  timer = window.setTimeout(() => {
    timer = 0;
    void run(false);
  }, ms);
}

function hintRoot(key: string, type: SessionEventType) {
  S.hint.get(key)?.forEach((f) => f(type));
  const r = S.roots.get(key);
  if (type === SessionEventType.HEARTBEAT) {
    // A heartbeat from a root the list lacks is no news; its first activity hint is.
    if (!r) return;
    const was = stateOf(r).k;
    r.heartbeatAt = Date.now();
    // Heartbeats only matter to the list when they start a run it has not seen.
    if (was !== "working") {
      emit();
      refreshList(4000);
    }
    return;
  }
  refreshList(r ? 500 : 400);
}

let started = false;
/** Starts the event stream, the list load, and the periodic re-reads; idempotent. */
export function startLive() {
  if (started) return;
  started = true;
  // The stream's first event loads the list; this covers a stream that never comes up.
  window.setTimeout(() => {
    if (!S.loaded && !inflight) void loadAll();
  }, 2000);
  void (async () => {
    let delay = 1000;
    for (;;) {
      try {
        for await (const ev of output.streamSessionEvents({})) {
          if (ev.sessionId === 0n) {
            const retry = S.conn === "retry";
            delay = 1000;
            S.conn = "live";
            // Hints raised while the stream was down were lost.
            if (retry) S.hint.forEach((set) => set.forEach((f) => f(SessionEventType.ACTIVITY)));
            void (S.loaded ? run(false) : loadAll());
            continue;
          }
          hintRoot(String(ev.sessionId), ev.type);
        }
      } catch (err) {
        if (!isAbort(err)) handleApiError(err);
        if (!S.loaded && !inflight) void loadAll();
      }
      S.conn = "retry";
      emit();
      await new Promise((r) => setTimeout(r, delay));
      delay = Math.min(delay * 2, 15000);
    }
  })();
  loadModels();
  // No hint announces a project: re-read projects with sessions, and expire heartbeats.
  window.setInterval(() => void loadAll(), 30000);
  window.setInterval(emit, 1000);
}

// The model picker exists only once this succeeds; a daemon restart at page load must not lose it for good.
function loadModels(delay = 2000) {
  void discovery
    .listModels({})
    .then((m) => {
      S.models = m.models;
      emit();
    })
    .catch((e) => {
      handleApiError(e);
      window.setTimeout(() => loadModels(Math.min(delay * 2, 15000)), delay);
    });
}

/* ---------- navigation: kept in the hash, so a reload or a link lands on the same screen ---------- */

function writeHash() {
  const pane = S.helper ? "/sub/" + S.helper : S.process ? "/process/" + S.process : "";
  const call = S.call ? "/call/" + encodeURIComponent(S.call) : "";
  const h =
    S.view === "home"
      ? "#/home"
      : S.view === "thread" && S.open
        ? `#/s/${S.open}${pane}${call}`
        : S.proj
          ? `#/p/${encodeURIComponent(S.proj)}`
          : "";
  try {
    history.replaceState(null, "", h || window.location.pathname + window.location.search);
  } catch {
    // sandboxed frames may refuse
  }
}

// A bare URL stays on Home: the phone shows the tree over it until a tap.
(function readHash() {
  const h = window.location.hash;
  if (h === "#/home") {
    S.phone = "main";
    return;
  }
  let m = h.match(/^#\/s\/(\d+)(?:\/sub\/(\d+)(?:\/call\/([^/]+))?|\/call\/([^/]+)|\/process\/([^/]+))?$/);
  if (m) {
    S.view = "thread";
    S.open = m[1];
    S.helper = m[2] ?? "";
    S.process = m[5] ?? "";
    try {
      S.call = decodeURIComponent(m[3] ?? m[4] ?? "");
    } catch {
      S.call = "";
    }
    S.phone = S.helper || S.process ? "helper" : "main";
    return;
  }
  m = h.match(/^#\/p\/(.+)$/);
  if (!m) return;
  try {
    S.proj = decodeURIComponent(m[1]);
  } catch {
    return; // a malformed escape such as #/p/% stays on Home
  }
  S.view = "project";
  S.phone = "main";
})();

export function openHome() {
  S.view = "home";
  S.helper = "";
  S.process = "";
  S.call = "";
  S.back = "";
  S.phone = "main";
  writeHash();
  emit();
}
export function openProject(dir: string) {
  S.view = "project";
  S.proj = dir;
  S.helper = "";
  S.process = "";
  S.call = "";
  S.back = "";
  S.phone = "main";
  writeHash();
  emit();
}
export function openThread(key: string, back: Back = "") {
  const r = S.roots.get(key);
  S.view = "thread";
  S.open = key;
  if (r) S.proj = r.projectDir;
  S.helper = "";
  S.process = "";
  S.call = "";
  S.back = back;
  S.phone = "main";
  writeHash();
  emit();
}
export function openHelper(key: string) {
  S.helper = key;
  S.process = "";
  S.call = "";
  S.phone = "helper";
  writeHash();
  emit();
}
export function openProcess(id: string) {
  S.helper = "";
  S.process = id;
  S.call = "";
  S.phone = "helper";
  writeHash();
  emit();
}
export function openCall(owner: string, id: string) {
  S.helper = owner === S.open ? "" : owner;
  S.process = "";
  S.call = id;
  writeHash();
  emit();
}
export function closeCall() {
  S.call = "";
  writeHash();
  emit();
}
export function closeHelper() {
  S.helper = "";
  S.process = "";
  S.call = "";
  S.phone = "main";
  writeHash();
  emit();
}
export function toNav() {
  S.phone = "nav";
  S.back = "";
  writeHash();
  emit();
}
