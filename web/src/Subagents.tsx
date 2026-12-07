import { memo, useEffect, useMemo, type Dispatch, type SetStateAction } from "react";
import { SubagentState, type Subagent } from "./gen/coagent/v1/coagent_pb";
import { handleApiError, sessions } from "./lib/client";
import { S, closeHelper, displayTitle, emit, openHelper, tsDate, useSlice } from "./lib/store";
import { OUT_WORD, START_WORD, outOf, span } from "./thread/rounds";
import { SubThread } from "./thread/SubThread";
import { ToolLine } from "./thread/Fold";

/** Per root: the flat descendant list, once read. */
const SUBS = new Map<string, Subagent[]>();

const NONE: Subagent[] = [];

export function subagentsOf(rootKey: string): Subagent[] {
  return SUBS.get(rootKey) ?? NONE;
}

export const active = (x: Subagent) => x.state === SubagentState.RUNNING || x.state === SubagentState.QUEUED;

const WORD: Record<number, string> = {
  [SubagentState.QUEUED]: "Queued",
  [SubagentState.RUNNING]: "Working",
  [SubagentState.COMPLETED]: "Returned",
  [SubagentState.FAILED]: "Failed",
  [SubagentState.STOPPED]: "Stopped",
  [SubagentState.KILLED]: "Killed",
};
const HS: Record<number, string> = {
  [SubagentState.QUEUED]: "hs-queued",
  [SubagentState.RUNNING]: "hs-run",
  [SubagentState.COMPLETED]: "hs-done",
  [SubagentState.FAILED]: "hs-fail",
  [SubagentState.STOPPED]: "hs-done",
  [SubagentState.KILLED]: "hs-fail",
};
const SX: Record<number, string> = {
  [SubagentState.QUEUED]: "sx-queued",
  [SubagentState.RUNNING]: "sx-running",
  [SubagentState.COMPLETED]: "sx-completed",
  [SubagentState.FAILED]: "sx-failed",
  [SubagentState.STOPPED]: "sx-stopped",
  [SubagentState.KILLED]: "sx-killed",
};
const word = (x: Subagent) => WORD[x.state] ?? "Unknown";
const cls = (x: Subagent) => `${HS[x.state] ?? ""} ${SX[x.state] ?? ""}`;
const nameOf = (x: Subagent) => x.description || x.agentType || "subagent";

function dur(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  const m = Math.floor(s / 60);
  if (m >= 60) return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, "0")} m`;
  return m ? `${m} m ${String(s % 60).padStart(2, "0")} s` : `${s} s`;
}

/** Loads a root's subagents, then re-reads on that root's hints and every few seconds while any of them runs. */
export function useSubagents(rootKey: string, rootId: bigint, rootWorking: boolean) {
  useEffect(() => {
    let dead = false;
    let inflight = false;
    let last = 0;
    const load = async () => {
      if (dead || inflight) return;
      inflight = true;
      last = Date.now();
      try {
        const res = await sessions.listSubagents({ sessionId: rootId });
        if (!dead) SUBS.set(rootKey, res.subagents);
      } catch (e) {
        handleApiError(e);
      } finally {
        inflight = false;
        if (!dead) emit();
      }
    };
    void load();
    let timer = 0;
    const onHint = () => {
      if (timer) return;
      timer = window.setTimeout(() => {
        timer = 0;
        void load();
      }, Math.max(0, 3000 - (Date.now() - last)));
    };
    const set = S.hint.get(rootKey) ?? new Set();
    set.add(onHint);
    S.hint.set(rootKey, set);
    const iv = window.setInterval(() => {
      if (rootWorking || subagentsOf(rootKey).some(active)) void load();
    }, 5000);
    return () => {
      dead = true;
      set.delete(onHint);
      window.clearInterval(iv);
      window.clearTimeout(timer);
    };
  }, [rootKey, rootId, rootWorking]);
}

type Node = { x: Subagent; kids: Node[]; busy: boolean };

/** The spawn tree under the root, children in spawn order; orphans hang off the root. */
function tree(list: Subagent[], rootId: bigint): Node[] {
  const nodes = new Map(list.map((x) => [x.sessionId, { x, kids: [] as Node[], busy: false }]));
  const top: Node[] = [];
  const born = (x: Subagent) => x.createdAt?.seconds ?? 0n;
  const sorted = [...nodes.values()].sort((a, b) => Number(born(a.x) - born(b.x)) || Number(a.x.sessionId - b.x.sessionId));
  for (const n of sorted) {
    const p = n.x.parentId === rootId ? undefined : nodes.get(n.x.parentId);
    (p ? p.kids : top).push(n);
  }
  const mark = (n: Node): boolean => (n.busy = n.kids.map(mark).some(Boolean) || active(n.x));
  top.forEach(mark);
  return top;
}

const RECENT = 4;

/** Ids shown before "Show all": the working ones, the few newest, and every ancestor of those. */
function fewIds(list: Subagent[]): Set<bigint> {
  const byId = new Map(list.map((x) => [x.sessionId, x]));
  const newest = [...list].sort((a, b) => Number((b.createdAt?.seconds ?? 0n) - (a.createdAt?.seconds ?? 0n)) || Number(b.sessionId - a.sessionId));
  const pick = [...list.filter(active), ...newest.filter((x) => !active(x)).slice(0, RECENT)];
  const out = new Set<bigint>();
  for (const x of pick) for (let p: Subagent | undefined = x; p && !out.has(p.sessionId); p = byId.get(p.parentId)) out.add(p.sessionId);
  return out;
}

/** One tile; finished ones are a single compact line. Reads only whether it is the open split. */
const Tile = memo(function Tile({ x }: { x: Subagent }) {
  const id = String(x.sessionId);
  const on = useSlice(() => S.helper === id);
  const run = active(x);
  const n = x.rounds.length;
  return (
    <button
      className={`hp ${cls(x)}${on ? " on" : ""}${run ? "" : " cmp"}`}
      data-sid={id}
      onClick={() => openHelper(id)}
      title={x.resultPreview || nameOf(x)}
    >
      <span className="hp-n">{nameOf(x)}</span>
      <span className="hp-t">{x.agentType}</span>
      <span className="hp-m">
        <b className="hp-w">{word(x).toLowerCase()}</b>
        {run ? " · " + [x.model, x.background ? "background" : ""].filter(Boolean).join(", ") : ""}
        {n > 1 ? ` · ${n} rounds` : ""}
      </span>
      {run && x.latestToolCall ? (
        <span className="hp-l">
          <ToolLine t={{ name: x.latestToolCall.name, arg: x.latestToolCall.argument }} />
        </span>
      ) : null}
    </button>
  );
});

type Show = { few: Set<bigint> | null; open: Map<bigint, boolean>; toggle: (id: bigint, open: boolean) => void };

/** Children a node shows: none when folded, all when opened or in "all", otherwise those in the few. */
function shownKids(n: Node, s: Show): Node[] {
  const o = s.open.get(n.x.sessionId);
  if (o === false) return [];
  if (o === true || !s.few) return n.kids;
  return n.kids.filter((k) => s.few!.has(k.x.sessionId));
}

function Branch({ n, s, lit }: { n: Node; s: Show; lit: boolean }) {
  const kids = shownKids(n, s);
  const all = kids.length === n.kids.length;
  return (
    <div className={`sa-n${n.busy ? " busy" : ""}${lit ? " lit" : ""}`}>
      <div className="sa-r">
        <Tile x={n.x} />
        {n.kids.length ? (
          <button
            className="sa-f"
            type="button"
            aria-expanded={kids.length > 0}
            aria-label={`${all && kids.length ? "Fold" : "Show"} ${n.kids.length} subagents of ${nameOf(n.x)}`}
            onClick={() => s.toggle(n.x.sessionId, !(all && kids.length > 0))}
          >
            {kids.length && !all ? `${kids.length}/${n.kids.length}` : n.kids.length}
            <i>{all && kids.length ? "▾" : "▸"}</i>
          </button>
        ) : null}
      </div>
      {kids.length ? <Level nodes={kids} s={s} /> : null}
    </div>
  );
}

function Level({ nodes, s }: { nodes: Node[]; s: Show }) {
  return (
    <div className="sa-k">
      {nodes.map((k, i) => (
        // The trunk past this child stays lit while a later sibling still works.
        <Branch key={String(k.x.sessionId)} n={k} s={s} lit={nodes.slice(i + 1).some((y) => y.busy)} />
      ))}
    </div>
  );
}

const EMPTY: Subagent[] = [];

export type RailState = { all: boolean; open: Map<bigint, boolean> };

/** Tiles beside the thread (a horizontal strip on the phone); nothing when the root has none. */
export const SubagentRail = memo(function SubagentRail({ rootKey, rootId, phone, state, setState }: { rootKey: string; rootId: bigint; phone: boolean; state: RailState; setState: Dispatch<SetStateAction<RailState>> }) {
  const v = useSlice(() => SUBS.get(rootKey));
  const { all, open } = state;
  const list = v ?? EMPTY;
  const top = useMemo(() => tree(list, rootId), [list, rootId]);
  const few = useMemo(() => fewIds(list), [list]);
  if (!list.length) return null;
  const run = list.filter(active).length;
  const hidden = list.length - few.size;
  const s: Show = {
    few: all ? null : few,
    open,
    toggle: (id, o) => setState((s) => ({ ...s, open: new Map(s.open).set(id, o) })),
  };
  const more =
    hidden > 0 || all ? (
      <button className="sa-all" type="button" onClick={() => setState((s) => ({ ...s, all: !s.all }))}>
        {all ? "Show fewer" : `Show all ${list.length}`}
      </button>
    ) : null;
  const summary = run ? `${run} working · ${list.length} in all` : `${list.length} in all`;
  if (phone) {
    const flat = (all ? list : list.filter((x) => few.has(x.sessionId))).toSorted((a, b) => Number(active(b)) - Number(active(a)));
    return (
      <aside className="sar sar-ph" aria-label="Subagents">
        <div className="sar-h">Subagents</div>
        <div className="sar-l">
          {flat.map((x) => (
            <Tile key={String(x.sessionId)} x={x} />
          ))}
        </div>
        {more}
      </aside>
    );
  }
  return (
    <aside className="sar" aria-label="Subagents">
      <div className="sar-h">
        Subagents <span>{summary}</span>
      </div>
      <div className="sar-l sa-root">
        {top
          .filter((n) => all || few.has(n.x.sessionId))
          .map((n) => (
            <Branch key={String(n.x.sessionId)} n={n} s={s} lit={false} />
          ))}
      </div>
      {more}
    </aside>
  );
});

/** The split: one subagent's header, then its own conversation. */
export function HelperPane({ phone }: { phone: boolean }) {
  const root = S.roots.get(S.open);
  const list = subagentsOf(S.open);
  const x = list.find((s) => String(s.sessionId) === S.helper);
  if (!x) return null;
  const chain: Subagent[] = [];
  for (let p = list.find((s) => s.sessionId === x.parentId); p; p = list.find((s) => s.sessionId === p!.parentId)) chain.unshift(p);
  const kids = list.filter((s) => s.parentId === x.sessionId);
  const cur = x.rounds[x.rounds.length - 1];
  const t0 = tsDate(cur?.startedAt);
  const running = active(x);
  const rootName = root ? displayTitle(root) : "Session";
  const parent = chain.length ? nameOf(chain[chain.length - 1]) : rootName;
  const meta = [x.agentType, x.model, x.background ? "background" : "foreground", running && t0 ? dur(Date.now() - t0.getTime()) : ""]
    .filter(Boolean)
    .join(", ");
  const toRound = (seq: bigint) =>
    document.querySelector(`.sc-tl [data-round="${seq}"]`)?.scrollIntoView({ block: "start", behavior: "smooth" });
  return (
    <aside className={`hpn ${cls(x)}`} aria-label={`Subagent: ${nameOf(x)}`}>
      <div className="hpn-h">
        <button className="back" onClick={closeHelper} aria-label="Close the subagent split">
          {phone ? "‹" : "×"}
        </button>
        <div className="crumb">
          <button onClick={closeHelper}>{rootName}</button>
          {chain.map((c) => (
            <span key={String(c.sessionId)}>
              <span>› </span>
              <button onClick={() => openHelper(String(c.sessionId))}>{nameOf(c)}</button>
            </span>
          ))}
        </div>
        <h2>{nameOf(x)}</h2>
        <div className="hpn-s">
          <i className="lamp" />
          <b>{word(x)}</b>
          <span>{meta}</span>
        </div>
        {x.rounds.length > 1 ? (
          <div className="sc-rds" aria-label="Rounds">
            {x.rounds.map((r) => {
              const o = outOf(r);
              return (
                <button
                  key={String(r.seq)}
                  type="button"
                  className={`sc-rd s-${o}${r.reconstructed ? " recon" : ""}`}
                  title={`${START_WORD[r.start] ?? "start unknown"}, ${r.background ? "background" : "foreground"}: ${span(r)}`}
                  onClick={() => toRound(r.seq)}
                >
                  <i className="rb">r{String(r.seq)}</i>
                  {OUT_WORD[o]}
                  {r.incomplete ? ", incomplete" : ""}
                </button>
              );
            })}
          </div>
        ) : null}
        {kids.length ? (
          <div className="sc-kids">
            {kids.map((c) => (
              <button key={String(c.sessionId)} className={`hp cmp ${cls(c)}`} onClick={() => openHelper(String(c.sessionId))}>
                <span className="hp-n">{nameOf(c)}</span>
                <span className="hp-m">
                  <b className="hp-w">{word(c).toLowerCase()}</b>
                </span>
              </button>
            ))}
          </div>
        ) : null}
      </div>
      <SubThread key={String(x.sessionId)} x={x} rootKey={S.open} parent={parent} running={running} />
      <div className="hpn-f">Only its parent can message a subagent.</div>
    </aside>
  );
}
