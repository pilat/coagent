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
import { discovery, handleApiError, sessions } from "./client";
import { readPipelines } from "./pipelines";
import { STOP_HEAD } from "./preview";
import { admitRun, lsGet, lsSet, rememberList, seenOf } from "./readMarks";
import { getToken } from "./token";

/** One live root as the tree knows it: the ListSessions summary plus what the open run adds. */
export type Root = {
  id: bigint;
  key: string;
  runId?: string;
  chat?: boolean;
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
  answer?: OutputPreview;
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
const delegated = (ask: InputSender) => ask === InputSender.SESSION || ask === InputSender.APP;
const sendFailed = (r: Root) => localMsgs(r.key).some((m) => m.status === "failed");

const isStopNotice = (row?: OutputPreview) => row?.kind === OutputKind.NOTICE && row.preview.startsWith(STOP_HEAD);

/** A stop notice does not hide the answer this browser already knows. */
function unread({ key, latest, answer, ask }: Root): boolean {
  const stopped = isStopNotice(latest);
  if (!stopped && delegated(ask)) return false;
  const row = stopped ? answer : latest;
  if (row?.type !== OutputType.MESSAGE) return false;
  const seen = seenOf(key);
  return seen != null && row.id > seen;
}

export function stateOf(r: Root): RootState {
  const rt = r.runtime ?? r.state;
  if (r.status === "stopping") return { k: "working", word: "Stopping" };
  if ((r.heartbeatAt && Date.now() - r.heartbeatAt < HEARTBEAT_MS) || rt === RuntimeState.RUNNING || !r.over)
    return { k: "working", word: "Working" };
  if (sendFailed(r)) return { k: "blocked", word: "Not sent" };
  if (rt === RuntimeState.ERROR) return { k: delegated(r.ask) ? "quiet" : "blocked", word: "Error" };
  if (r.status === "terminating") return { k: "quiet", word: "Ending" };
  if (unread(r)) return { k: "replied", word: "Replied" };
  if (r.scheduled) return { k: "later", word: "Scheduled" };
  return { k: "quiet", word: "Idle" };
}
/** Unread replies, errors and unsent messages need the operator; delegated answers belong to their sender. */
export const needs = (r: Root) => {
  const k = stateOf(r).k;
  return k === "replied" || k === "blocked" || sendFailed(r);
};
export const blockNeeds = (root: Root) => !!root.runId && root.ask === InputSender.HUMAN &&
  (isStopNotice(root.latest) ? root.answer : root.latest)?.kind === OutputKind.ANSWER && unread(root);
export const sessionsThatNeed = () => [...S.roots.values()].filter((root) => !root.runId && !root.chat && needs(root)).length;

/* ---------- loading: one ListSessions call feeds the tree ---------- */

function toRoot(x: SessionSummary, old?: Root): Root {
  const key = String(x.id);
  admitRun(key, x.latestOutput?.id ?? 0n);
  let answer: OutputPreview | undefined;
  if (x.latestOutput?.kind === OutputKind.ANSWER) {
    if (x.latestOutput.id === old?.latest?.id) answer = old?.answer;
    else if (!delegated(x.lastAskSender)) answer = x.latestOutput;
  }
  if (isStopNotice(x.latestOutput)) answer = old?.answer;
  return {
    id: x.id,
    key,
    runId: x.runId ? String(x.runId) : undefined,
    chat: x.projectChat,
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
    answer,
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
let listSignal: AbortSignal | undefined;

/** List requests and their timers belong to the same mounted client as its live stream. */
export function bindListReads(signal: AbortSignal) {
  listSignal = signal;
  signal.addEventListener("abort", () => {
    window.clearTimeout(retry);
    window.clearTimeout(timer);
    timer = 0;
  }, { once: true });
}

async function readList(withProjects: boolean) {
  const token = getToken();
  const signal = listSignal;
  if (!token || signal?.aborted) return;
  window.clearTimeout(retry);
  try {
    const options = signal ? { signal } : undefined;
    const [p, s] = await Promise.all([
      withProjects ? discovery.listProjects({}, options) : null,
      sessions.listSessions({}, options),
    ]);
    if (signal?.aborted || getToken() !== token) return;
    if (p) S.projects = p.projects;
    S.roots = new Map(s.sessions.map((x) => [String(x.id), toRoot(x, S.roots.get(String(x.id)))]));
    rememberList();
    S.loaded = true;
    S.error = null;
  } catch (err) {
    if (signal?.aborted || getToken() !== token) return;
    const error = handleApiError(err);
    if (!getToken()) return;
    S.error = error;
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

/** Resolves after projects and sessions; pipeline reads continue independently. */
export const loadAll = async () => {
  const signal = listSignal;
  await run(true);
  void readPipelines(S.error ? [] : S.projects, signal).then(emit).catch(handleApiError);
};

/** Live runs without reading projects. */
export const loadRuns = () => run(false);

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
