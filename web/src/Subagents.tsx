import { useEffect } from "react";
import { SubagentState, type Subagent } from "./gen/coagent/v1/coagent_pb";
import { handleApiError, sessions } from "./lib/client";
import { S, closeHelper, displayTitle, emit, openHelper, tsDate } from "./lib/store";
import { OUT_WORD, START_WORD, outOf, span } from "./thread/rounds";
import { SubThread } from "./thread/SubThread";
import { CallPane } from "./thread/CallPane";

/** Per root: the flat descendant list, once read. */
const SUBS = new Map<string, Subagent[]>();

const NONE: Subagent[] = [];

export function subagentsOf(rootKey: string): Subagent[] {
  return SUBS.get(rootKey) ?? NONE;
}

export const active = (x: Subagent) => x.state === SubagentState.RUNNING || x.state === SubagentState.QUEUED;

export function spawnedBy(list: Subagent[], owner: string, callId: string): string {
  const sub = list.find((x) => String(x.parentId) === owner && x.taskCallId === callId);
  return sub ? String(sub.sessionId) : "";
}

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
      {S.call ? <CallPane key={S.call} phone={phone} /> : null}
    </aside>
  );
}
