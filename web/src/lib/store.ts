import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { useEffect, useState } from "react";
import {
  InputSender,
  OutputKind,
  OutputType,
  RuntimeState,
  SessionEventType,
  type Model,
  type OutputPreview,
  type Project,
  type SessionSummary,
} from "../gen/coagent/v1/coagent_pb";
import { discovery, handleApiError, isAbort, output, sessions } from "./client";
import { STOP_HEAD } from "./preview";
import { admitRun, lsGet, lsSet, rememberList, seenOf } from "./readMarks";

/** One live root as the tree knows it: the ListSessions summary plus what the open run adds. */
export type Root = {
  id: bigint;
  key: string;
  project: string;
  projectDir: string;
  title: string;
  scheduled: boolean;
  model: string;
  effort: string;
  status: string;
  over: boolean;
  orch: boolean;
  temp: boolean;
  latest?: OutputPreview;
  /** Last activity in ms: newest output row or input. */
  at: number;
  state: RuntimeState;
  /** Who owns the answer: replies to another agent are not the operator's unread output. */
  ask: InputSender;
  /** The open run's tail: fresher than the list's state while it lasts. */
  runtime?: RuntimeState;
  heartbeatAt?: number;
};

export type StateKind = "working" | "replied" | "blocked" | "later" | "quiet";
export type RootState = { k: StateKind; word: string };

export const S = {
  loaded: false,
  error: null as string | null,
  conn: "connecting" as "connecting" | "live" | "retry",
  projects: [] as Project[],
  roots: new Map<string, Root>(),
  models: [] as Model[],
  /** Run subscriptions, so a hint for the open root reaches it. */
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

/* ---------- local storage: what this browser has sent ---------- */

export type LocalMsg = {
  ikey: string;
  text: string;
  at: number;
  /** The newest output id the run's page had when this was sent; the message is drawn after it. */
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

/** The root's answer belongs to an orchestrator or an app: its replies and errors are theirs, not the operator's. */
const delegated = (r: Root) => r.ask === InputSender.SESSION || r.ask === InputSender.APP;
const sendFailed = (r: Root) => localMsgs(r.key).some((m) => m.status === "failed");

/** Only messages count: that a run started, ended or was stopped by somebody is no news to read. */
function unread({ key, latest }: Root): boolean {
  if (latest?.type !== OutputType.MESSAGE) return false;
  if (latest.kind === OutputKind.NOTICE && latest.preview.startsWith(STOP_HEAD)) return false;
  const seen = seenOf(key);
  return seen != null && latest.id > seen;
}

export function stateOf(r: Root): RootState {
  const rt = r.runtime ?? r.state;
  if (r.status === "stopping") return { k: "working", word: "Stopping" };
  if ((r.heartbeatAt && Date.now() - r.heartbeatAt < HEARTBEAT_MS) || rt === RuntimeState.RUNNING || !r.over)
    return { k: "working", word: "Working" };
  if (sendFailed(r)) return { k: "blocked", word: "Not sent" };
  if (rt === RuntimeState.ERROR) return { k: delegated(r) ? "quiet" : "blocked", word: "Error" };
  if (r.status === "terminating") return { k: "quiet", word: "Ending" };
  if (unread(r) && !delegated(r)) return { k: "replied", word: "Replied" };
  if (r.scheduled) return { k: "later", word: "Scheduled" };
  return { k: "quiet", word: "Idle" };
}
/** Unread replies, errors and unsent messages need the operator; delegated answers belong to their sender. */
export const needs = (r: Root) => {
  const k = stateOf(r).k;
  return k === "replied" || k === "blocked" || sendFailed(r);
};
export const runsThatNeed = () => [...S.roots.values()].filter(needs).length;

/** A root's title as the tree holds it; `fallback`, then its id, when the tree does not hold it. */
export function rootLabel(id: bigint, fallback = ""): string {
  const r = S.roots.get(String(id));
  return r?.title || fallback || `#${id}`;
}
/* ---------- loading: one ListSessions call feeds the tree ---------- */

function toRoot(x: SessionSummary, old?: Root): Root {
  const key = String(x.id);
  admitRun(key, x.latestOutput?.id ?? 0n);
  return {
    id: x.id,
    key,
    project: x.projectName,
    projectDir: x.projectWorkDir,
    title: x.title,
    scheduled: x.scheduled,
    model: x.model,
    effort: x.effort,
    status: x.status,
    over: x.turnOver,
    orch: x.orchestrator,
    temp: x.temporary,
    latest: x.latestOutput,
    at: tsDate(x.lastActivity)?.getTime() ?? 0,
    state: x.state,
    ask: x.lastAskSender,
    runtime: old?.runtime,
    heartbeatAt: old?.heartbeatAt,
  };
}

let inflight: Promise<void> | null = null;
let queued: Promise<void> | null = null;
let queuedProjects = false;
export const RETRY_MS = 5000;
let retry = 0;

async function readList(withProjects: boolean) {
  window.clearTimeout(retry);
  try {
    const [p, s] = await Promise.all([withProjects ? discovery.listProjects({}) : null, sessions.listSessions({})]);
    if (p) S.projects = p.projects;
    S.roots = new Map(s.sessions.map((x) => [String(x.id), toRoot(x, S.roots.get(String(x.id)))]));
    rememberList();
    S.loaded = true;
    S.error = null;
  } catch (err) {
    S.error = handleApiError(err);
    window.clearTimeout(retry);
    retry = window.setTimeout(() => void loadAll(), RETRY_MS);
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
            void (S.loaded && !retry ? run(false) : loadAll());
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
