import { SubagentState } from "../gen/coagent/v1/coagent_pb";
import { subagentsOf } from "../Subagents";
import { discovery, handleApiError, sessions } from "./client";
import { sendLocal } from "./send";
import { S, emit, loadAll, openHelper, openHome, openProject, openThread, stateOf, tsDate, type Back, type Root } from "./store";

/* Navigation state the store does not own: the start view, the search panel and row order. */

export const TEMP = "temp";

export type StartDraft = { proj: string; model: string; text: string; busy: boolean; err: string | null };
export type PNode = { name: string; at: number; temp: boolean; coordOnly: boolean };

export const N = {
  start: null as StartDraft | null,
  search: false,
  /** What the zone placeholders are doing right now, and the last failure. */
  busy: "" as "" | "temp" | "coord",
  err: null as string | null,
  /** How many rows each capped list shows, past its default. */
  more: {} as Record<string, number>,
};

/* ---------- order: computed when the lists load, frozen while the pointer is over a list ---------- */

const rank = new Map<string, number>();
let seenProjects: unknown = null;
let seenRoots: unknown = null;

const rootAt = (r: Root) => r.at;

function rawNodes(): PNode[] {
  const m = new Map<string, PNode>();
  S.projects.forEach((p) =>
    m.set(p.name, { name: p.name, at: tsDate(p.lastActivity)?.getTime() ?? 0, temp: p.temporary, coordOnly: false }),
  );
  const seen = new Map<string, { any: boolean; plain: boolean }>();
  S.roots.forEach((r) => {
    // A root whose project the list does not know still needs a home in the tree.
    if (!m.has(r.project)) m.set(r.project, { name: r.project, at: 0, temp: r.temp, coordOnly: false });
    const n = m.get(r.project)!;
    n.at = Math.max(n.at, rootAt(r));
    const s = seen.get(r.project) ?? { any: false, plain: false };
    s.any = true;
    s.plain ||= !r.orch;
    seen.set(r.project, s);
  });
  m.forEach((n) => {
    const s = seen.get(n.name);
    n.coordOnly = !!s && s.any && !s.plain;
  });
  return [...m.values()];
}

function recompute() {
  rank.clear();
  const nodes = rawNodes();
  [...nodes.keys()]
    .sort((a, b) => nodes[b].at - nodes[a].at || a - b)
    .forEach((i, k) => rank.set("p:" + nodes[i].name, k));
  const roots = [...S.roots.values()];
  [...roots.keys()]
    .sort((a, b) => rootAt(roots[b]) - rootAt(roots[a]) || a - b)
    .forEach((i, k) => rank.set("r:" + roots[i].key, k));
}

function syncOrder() {
  if (document.querySelector("." + HOLD + ":hover")) return;
  if (S.projects === seenProjects && S.roots === seenRoots) return;
  seenProjects = S.projects;
  seenRoots = S.roots;
  recompute();
}

/** Put on a list container: its rows must not move under the pointer; the new order lands when it leaves. */
export const hold = { onMouseLeave: () => emit() };
export const HOLD = "hold";

function byRank<T>(xs: T[], id: (x: T) => string): T[] {
  // Unranked means new since the snapshot: it goes on top.
  const k = (x: T) => rank.get(id(x)) ?? -1;
  return [...xs].sort((a, b) => k(a) - k(b));
}

export function projectNodes(): PNode[] {
  syncOrder();
  return byRank(rawNodes(), (n) => "p:" + n.name);
}
export function projectNode(name: string): PNode | undefined {
  return rawNodes().find((n) => n.name === name);
}
export function orderedRoots(project: string): Root[] {
  syncOrder();
  return byRank([...S.roots.values()].filter((r) => r.project === project && !r.orch), (r) => "r:" + r.key);
}
export function orderedCoords(): Root[] {
  syncOrder();
  return byRank([...S.roots.values()].filter((r) => r.orch), (r) => "r:" + r.key);
}
export function recentRoots(n: number): Root[] {
  syncOrder();
  return byRank([...S.roots.values()], (r) => "r:" + r.key).slice(0, n);
}

/* ---------- caps: a list shows its first rows, a "Show N more" row, and every lit row past the cap ---------- */

export const CAP = { roots: 5, projects: 12, temp: 5, coords: 6, view: 30 };
export const STEP = { roots: 10, projects: 12, temp: 10, coords: 10, view: 30 };

export function capped<T>(xs: T[], key: string, base: number, keep: (x: T) => boolean): { shown: T[]; rest: number } {
  const n = N.more[key] ?? base;
  const shown = xs.filter((x, i) => i < n || keep(x));
  return { shown, rest: xs.length - shown.length };
}
export function showMore(key: string, base: number, step: number) {
  N.more[key] = (N.more[key] ?? base) + step;
  emit();
}

/* ---------- labels ---------- */

export const rowName = (r: Root) => r.title || `Untitled #${r.key}`;

export function ago(ms: number): string {
  const m = Math.floor(Math.max(0, Date.now() - ms) / 60_000);
  if (m < 1) return "now";
  if (m < 60) return m + "m";
  if (m < 1440) return Math.floor(m / 60) + "h";
  if (m < 10080) return Math.floor(m / 1440) + "d";
  return Math.floor(m / 10080) + "w";
}

/** The state word, with how long ago the last output was for a quiet session. */
export function rowWord(r: Root): string {
  const st = stateOf(r);
  const at = rootAt(r);
  return st.k === "quiet" && st.word === "Idle" && at ? `Idle ${ago(at)}` : st.word;
}

/* ---------- going somewhere: every jump closes the start view and the search ---------- */

export function goHome() {
  N.start = null;
  N.search = false;
  openHome();
}
export function goProject(name: string) {
  N.start = null;
  N.search = false;
  openProject(name);
}
export function goThread(key: string, helper = "", back: Back = "") {
  N.start = null;
  N.search = false;
  openThread(key, back);
  if (helper) openHelper(helper);
}
export function openStart(proj: string = TEMP) {
  N.start = { proj, model: "", text: "", busy: false, err: null };
  N.search = false;
  S.phone = "main";
  emit();
}
export function closeStart() {
  N.start = null;
  emit();
}
export function openSearch() {
  N.search = true;
  emit();
}
export function closeSearch() {
  N.search = false;
  emit();
}

/* ---------- creating ---------- */

/**
 * The project's folder. A listed project sits directly under the projects root or the temporary directory, so
 * CreateProject opens it. Any other project is known by its roots' work dirs, then a favorite named like it.
 */
export async function projectDir(name: string, temporary = false): Promise<string> {
  // A root elsewhere can carry a listed project's name; only CreateProject resolves the listed one.
  const listed = S.projects.find((p) => p.name === name);
  if (listed) return (await discovery.createProject({ name, temporary: listed.temporary })).path;
  // A worktree root's work dir is its worktree, not the project it is listed under.
  const rs = [...S.roots.values()].filter((r) => r.project === name && r.workDir && !r.worktree);
  const exact = rs.find((r) => r.workDir.split("/").filter(Boolean).pop() === name);
  if (exact) return exact.workDir;
  if (rs.length) return [...rs].sort((a, b) => a.workDir.length - b.workDir.length)[0].workDir;
  if (temporary) return (await discovery.createProject({ name, temporary })).path;
  const fav = await discovery.listSpawnFavorites({});
  const f = fav.paths.find((p) => p.split("/").filter(Boolean).pop() === name);
  if (f) return f;
  return (await discovery.createProject({ name })).path;
}

// The daemon hides a temporary project until it has a live root: create the session right after.
async function tempDir(): Promise<string> {
  return (await discovery.createProject({ temporary: true })).path;
}

async function titled(id: bigint, title: string) {
  try {
    await sessions.setSessionTitle({ sessionId: id, title });
  } catch {
    // a title is a nicety; the session works without it
  }
}

async function guarded(kind: "temp" | "coord", f: () => Promise<string | null>) {
  if (N.busy) return;
  N.busy = kind;
  N.err = null;
  emit();
  let key: string | null = null;
  try {
    key = await f();
  } catch (e) {
    N.err = handleApiError(e);
  }
  await loadAll();
  N.busy = "";
  if (key) goThread(key);
  else emit();
}

export const newTemporaryChat = () =>
  guarded("temp", async () => {
    const res = await sessions.createSession({ workDir: await tempDir() });
    return String(res.sessionId);
  });

/** A session in a fresh temporary project with orchestrator mode on. The session stays as a plain one if the mode call fails. */
export const newCoordinator = () =>
  guarded("coord", async () => {
    const res = await sessions.createSession({ workDir: await tempDir() });
    await titled(res.sessionId, "Coordinator");
    try {
      await sessions.setOrchestratorMode({ sessionId: res.sessionId, on: true });
    } catch (e) {
      N.err = "Orchestrator mode is off: " + handleApiError(e);
    }
    return String(res.sessionId);
  });

export async function startTask() {
  const st = N.start;
  const text = st?.text.trim();
  if (!st || !text || st.busy) return;
  st.busy = true;
  st.err = null;
  emit();
  try {
    const workDir = st.proj === TEMP ? await tempDir() : await projectDir(st.proj, !!projectNode(st.proj)?.temp);
    const res = await sessions.createSession({ workDir, model: st.model });
    const key = String(res.sessionId);
    await titled(res.sessionId, firstText(text));
    await loadAll();
    N.start = null;
    goThread(key);
    void sendLocal(key, res.sessionId, text, 0n);
  } catch (e) {
    st.err = handleApiError(e);
    st.busy = false;
    emit();
  }
}

const firstText = (t: string) => (t.split("\n")[0].trim().slice(0, 60) || "Task").trim();

/* ---------- search: names only ---------- */

export type Hit = {
  key: string;
  sec: "Recent" | "Sessions" | "Subagents" | "Projects";
  name: string;
  ctx: string;
  right: string;
  cls?: string;
  proj?: "perm" | "temp";
  run: () => void;
};

const SUB_WORD: Record<number, [string, string]> = {
  [SubagentState.QUEUED]: ["Queued", "hs-queued"],
  [SubagentState.RUNNING]: ["Working", "hs-run"],
  [SubagentState.COMPLETED]: ["Returned", "hs-done"],
  [SubagentState.FAILED]: ["Failed", "hs-fail"],
  [SubagentState.STOPPED]: ["Stopped", "hs-done"],
  [SubagentState.KILLED]: ["Killed", "hs-fail"],
};

export function searchHits(q: string): Hit[] {
  const ql = q.toLowerCase();
  const sess = (r: Root, sec: Hit["sec"]): Hit => ({
    key: sec + r.key,
    sec,
    name: rowName(r),
    ctx: r.orch ? "coordinator" : r.project,
    right: rowWord(r),
    cls: "st-" + stateOf(r).k,
    run: () => goThread(r.key),
  });
  if (!ql) return recentRoots(8).map((r) => sess(r, "Recent"));
  const out: Hit[] = [];
  const pre = (t: string) => (t.toLowerCase().startsWith(ql) ? 0 : 1);
  const match = <T>(xs: T[], name: (x: T) => string) =>
    xs.filter((x) => name(x).toLowerCase().includes(ql)).sort((a, b) => pre(name(a)) - pre(name(b)));
  match(recentRoots(S.roots.size), rowName).forEach((r) => out.push(sess(r, "Sessions")));
  const subs: { root: Root; id: string; name: string; state: number }[] = [];
  S.roots.forEach((r) =>
    subagentsOf(r.key).forEach((x) =>
      subs.push({ root: r, id: String(x.sessionId), name: x.description || x.agentType || "subagent", state: x.state }),
    ),
  );
  match(subs, (x) => x.name).forEach((x) => {
    const [right, cls] = SUB_WORD[x.state] ?? ["", ""];
    out.push({
      key: "Subagents" + x.id,
      sec: "Subagents",
      name: x.name,
      ctx: `in ${rowName(x.root)}`,
      right,
      cls,
      run: () => goThread(x.root.key, x.id),
    });
  });
  match(projectNodes().filter((n) => !n.coordOnly), (n) => n.name).forEach((n) => {
    const rs = orderedRoots(n.name);
    out.push({
      key: "Projects" + n.name,
      sec: "Projects",
      name: n.name,
      ctx: n.temp ? "temporary" : "",
      right: `${rs.length} session${rs.length === 1 ? "" : "s"}`,
      proj: n.temp ? "temp" : "perm",
      run: () => goProject(n.name),
    });
  });
  return out.slice(0, 60);
}
