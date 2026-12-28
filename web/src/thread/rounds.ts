import { SubagentRoundEnd as End, SubagentRoundStart as Start, type Subagent, type SubagentRound } from "../gen/coagent/v1/coagent_pb";
import { hhmm, tsDate } from "../lib/store";
import { rowDate, type Item } from "../run/items";

/** What a round came to, as the gutter colours it. */
export type Out = "running" | "completed" | "failed" | "stopped" | "killed" | "unknown";

/** The live end of the thread: an open round's dock, or the end row. */
export const END = Number.MAX_SAFE_INTEGER;

/**
 * One round placed on the root's row order. `s` and `e` are output row ids of the root (the order the spine
 * is drawn in), END for the live end; `placed` is false when the record gives no anchor to draw from.
 */
export type Rd = {
  key: string;
  i: number;
  x: Subagent;
  r: SubagentRound;
  seq: number;
  n: number;
  out: Out;
  t0: number | null;
  t1: number | null;
  s: number;
  e: number;
  /** Starts above the loaded history: the loop enters at the top. */
  top: boolean;
  placed: boolean;
  p: Rd | null;
  lane: number;
};

/** Drawn rows of the root in id order: output ids, their times and the timeline item holding each. */
export type Clock = { ids: number[]; ts: number[]; keys: string[]; more: boolean };

export const nameOf = (x: Subagent) => x.description || x.agentType || "subagent";
const ms = (t?: Parameters<typeof tsDate>[0]) => tsDate(t)?.getTime() ?? null;

export function outOf(r: SubagentRound): Out {
  switch (r.end) {
    case End.OPEN:
      return "running";
    case End.COMPLETED:
      return "completed";
    case End.FAILED:
      return "failed";
    case End.STOPPED:
      return "stopped";
    case End.KILLED:
      return "killed";
    default:
      return "unknown";
  }
}

export const OUT_WORD: Record<Out, string> = {
  running: "running",
  completed: "completed",
  failed: "failed",
  stopped: "stopped",
  killed: "killed",
  unknown: "end not recorded",
};

export const START_WORD: Record<number, string> = {
  [Start.SPAWN]: "spawned",
  [Start.FOLLOW_UP]: "follow-up",
  [Start.WAKE]: "woke on its own work",
  [Start.UNRECORDED]: "start not recorded",
};

export function dur(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  const m = Math.floor(s / 60);
  if (m >= 60) return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, "0")} m`;
  return m ? `${m} m` : `${s} s`;
}

/** "21:23 → 21:33 · 10 m", with what was never recorded said so. */
export function span(r: SubagentRound): string {
  const a = tsDate(r.startedAt);
  const b = tsDate(r.endedAt);
  const open = r.end === End.OPEN;
  const from = a ? hhmm(a) : "start time not recorded";
  const to = open ? "now" : b ? hhmm(b) : "end time not recorded";
  const len = a && (b || open) ? " · " + dur((b ? b.getTime() : Date.now()) - a.getTime()) : "";
  return `${from} → ${to}${len}`;
}

export function clockOf(list: Item[], more: boolean): Clock {
  const c: Clock = { ids: [], ts: [], keys: [], more };
  for (const it of list) {
    if (it.k === "row") push(c, Number(it.row.id), rowDate(it.row).getTime(), it.key);
    else if (it.k === "fold") for (const st of it.steps) push(c, Number(st.id), rowDate(st).getTime(), it.key);
  }
  return c;
}
function push(c: Clock, id: number, t: number, key: string) {
  c.ids.push(id);
  c.ts.push(t);
  c.keys.push(key);
}

/** Index of the first drawn row with an id at or after `id`, or -1 past the end. */
export function atId(c: Clock, id: number): number {
  let lo = 0,
    hi = c.ids.length;
  while (lo < hi) {
    const m = (lo + hi) >> 1;
    if (c.ids[m] < id) lo = m + 1;
    else hi = m;
  }
  return lo < c.ids.length ? lo : -1;
}

/** The first drawn row written at or after `t`, as a row id; END past the newest row. */
function atTime(c: Clock, t: number): number {
  if (!c.ids.length) return END;
  if (c.more && t < c.ts[0]) return c.ids[0] - 1;
  const i = c.ts.findIndex((x) => x >= t);
  return i < 0 ? END : c.ids[i];
}

const clamp = (v: number, a: number, b: number) => Math.min(Math.max(v, a), b);

/** Every round of every subagent; only depths 1 and 2 can be placed, a child by its times inside its parent's round. */
export function placeRounds(subs: Subagent[], c: Clock): Rd[] {
  const out: Rd[] = [];
  const byKey = new Map<string, Rd>();
  const first = c.ids.length ? c.ids[0] : END;
  const order = [...subs].sort((a, b) => a.depth - b.depth);
  for (const x of order)
    for (const r of x.rounds) {
      const d: Rd = {
        key: `${x.sessionId}:${r.seq}`,
        i: out.length,
        x,
        r,
        seq: Number(r.seq),
        n: x.rounds.length,
        out: outOf(r),
        t0: ms(r.startedAt),
        t1: ms(r.endedAt),
        s: NaN,
        e: NaN,
        top: false,
        placed: false,
        p: null,
        lane: 0,
      };
      out.push(d);
      byKey.set(d.key, d);
      if (!c.ids.length) continue;
      if (x.depth === 1) {
        const from = Number(r.fromOutputId);
        if (from) d.s = from;
        else if (r.start === Start.WAKE && d.t0 != null && !r.reconstructed) d.s = atTime(c, d.t0);
        if (d.out === "running") d.e = END;
        else if (d.out === "completed" || d.out === "failed") {
          const to = Number(r.toOutputId);
          // A foreground result is its call's tool result: it came back inside the step that made the call.
          d.e = to ? to : !r.background && from ? d.s : r.reconstructed ? NaN : END;
        } else if ((d.out === "stopped" || d.out === "killed") && d.t1 != null) d.e = atTime(c, d.t1);
      } else if (x.depth === 2 && d.t0 != null) {
        const pr = parentRound(byKey, out, x, r, d.t0);
        if (pr?.placed) {
          d.p = pr;
          d.s = clamp(atTime(c, d.t0), pr.s, pr.e);
          if (d.out === "running") d.e = pr.e;
          else if (d.t1 != null) d.e = clamp(atTime(c, d.t1), d.s, pr.e);
        }
      }
      d.top = d.s < first;
      d.placed = Number.isFinite(d.s) && Number.isFinite(d.e) && d.e >= d.s && d.e >= first;
    }
  return out;
}

function parentRound(byKey: Map<string, Rd>, all: Rd[], x: Subagent, r: SubagentRound, t0: number): Rd | null {
  if (r.fromRound) return byKey.get(`${x.parentId}:${r.fromRound}`) ?? null;
  return all.find((q) => q.x.sessionId === x.parentId && q.t0 != null && q.t0 <= t0 && (q.t1 == null || q.t1 >= t0)) ?? null;
}

/**
 * Lanes 1..B on row order as if every fold were open; B is the bundle. A round keeps the lane it was given
 * (`memo`) while that lane stays free, and a later round asks for its subagent's previous lane first.
 */
export function assignLanes(rds: Rd[], B: number, memo: Map<string, number>) {
  // A child is packed right after its parent, so it can take the lane next to its parent's.
  const head = (r: Rd) => (r.p ? r.p : r);
  const placed = rds.filter((r) => r.placed).sort((a, b) => head(a).s - head(b).s || head(a).i - head(b).i || a.x.depth - b.x.depth || a.s - b.s || a.i - b.i);
  const done: Rd[] = [];
  const last = new Map<bigint, number>();
  for (const r of placed) {
    const min = r.p ? r.p.lane + 1 : 1;
    const free = (l: number) => !done.some((q) => q.lane === l && q.s <= r.e && r.s <= q.e);
    let lane = memo.get(r.key) ?? 0;
    if (lane && (lane < Math.min(min, B) || (lane < B && !free(lane)))) lane = 0;
    if (!lane) {
      const pf = last.get(r.x.sessionId);
      if (pf && pf < B && pf >= min && free(pf)) lane = pf;
      else for (let l = min; l < B; l++) if (free(l)) {
        lane = l;
        break;
      }
      if (!lane) lane = B;
    }
    r.lane = lane;
    memo.set(r.key, lane);
    last.set(r.x.sessionId, lane);
    done.push(r);
  }
}

/** Rounds that a fold's steps handed out, for its chips. */
export function handedOut(subs: Subagent[], ids: Set<bigint>): { x: Subagent; r: SubagentRound }[] {
  const out: { x: Subagent; r: SubagentRound }[] = [];
  for (const x of subs) if (x.depth === 1) for (const r of x.rounds) if (r.fromOutputId && ids.has(r.fromOutputId)) out.push({ x, r });
  return out;
}
