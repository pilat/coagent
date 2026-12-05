import { create } from "@bufbuild/protobuf";
import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  OutputKind,
  OutputRowSchema,
  OutputType,
  SubagentMessageRole as Role,
  type Subagent,
  type SubagentMessage,
} from "../gen/coagent/v1/coagent_pb";
import { MOCK, handleApiError, sessions } from "../lib/client";
import { S, hhmm, tsDate } from "../lib/store";
import { Md } from "../Md";
import { FoldView, type FoldStep } from "./Fold";
import type { Tool } from "./items";
import { OUT_WORD, START_WORD, outOf } from "./rounds";
import { DayRow, OutRow } from "./Rows";

const PAGE = 60;
// `?mock&top` opens the conversation at its top too, for screenshots.
const TOP = MOCK && new URLSearchParams(window.location.search).has("top");

type Conv = { msgs: SubagentMessage[]; more: boolean; loading: boolean; earlier: boolean; error: string | null };

/** Newest page over what is loaded: older pages stay unless the new page leaves a gap below it. */
function merge(old: SubagentMessage[], page: SubagentMessage[], more: boolean, oldMore: boolean): [SubagentMessage[], boolean] {
  if (!page.length) return [old, oldMore];
  const first = page[0].id;
  const newest = old.length ? old[old.length - 1].id : 0n;
  if (more && newest < first) return [page, true];
  return [[...old.filter((m) => m.id < first), ...page], old.some((m) => m.id < first) ? oldMore : more];
}

/** A subagent's conversation: the newest page, re-read on its root's hints and every few seconds while it runs. */
function useConv(subId: bigint, rootKey: string, running: boolean) {
  const [c, setC] = useState<Conv>({ msgs: [], more: false, loading: true, earlier: false, error: null });
  const cur = useRef(c);
  cur.current = c;
  useEffect(() => {
    let dead = false;
    let inflight = false;
    const load = async () => {
      if (dead || inflight) return;
      inflight = true;
      try {
        const res = await sessions.listSubagentMessages({ subagentId: subId, limit: PAGE });
        if (dead) return;
        setC((p) => {
          const [msgs, more] = merge(p.msgs, res.messages, res.hasMore, p.more);
          return { ...p, msgs, more, loading: false, error: null };
        });
      } catch (e) {
        if (!dead) setC((p) => ({ ...p, loading: false, error: handleApiError(e) }));
      } finally {
        inflight = false;
      }
    };
    void load();
    let timer = 0;
    const onHint = () => {
      if (!timer) timer = window.setTimeout(() => ((timer = 0), void load()), 1200);
    };
    const set = S.hint.get(rootKey) ?? new Set();
    set.add(onHint);
    S.hint.set(rootKey, set);
    const iv = running ? window.setInterval(load, 4000) : 0;
    return () => {
      dead = true;
      set.delete(onHint);
      window.clearInterval(iv);
      window.clearTimeout(timer);
    };
  }, [subId, rootKey, running]);
  const earlier = async () => {
    const p = cur.current;
    if (p.earlier || !p.msgs.length) return;
    setC({ ...p, earlier: true });
    try {
      const res = await sessions.listSubagentMessages({ subagentId: subId, limit: PAGE, beforeId: p.msgs[0].id });
      setC((q) => ({ ...q, msgs: [...res.messages, ...q.msgs.filter((m) => m.id >= p.msgs[0].id)], more: res.hasMore, earlier: false }));
    } catch (e) {
      setC((q) => ({ ...q, earlier: false, error: handleApiError(e) }));
    }
  };
  return { c, earlier };
}

type It =
  | { k: "round"; key: string; seq: bigint; label: string }
  | { k: "cmp"; key: string }
  | { k: "day"; key: string; label: string }
  | { k: "in"; key: string; m: SubagentMessage; label: string; at: string; cmp: boolean }
  | { k: "ans"; key: string; m: SubagentMessage; at: string; cmp: boolean }
  | { k: "sum"; key: string; m: SubagentMessage; at: string }
  | { k: "fold"; key: string; steps: FoldStep[]; cmp: boolean };

const mDate = (m: SubagentMessage) => tsDate(m.createdAt) ?? new Date(0);

function dayLabel(d: Date): string {
  const t = new Date();
  if (d.toDateString() === t.toDateString()) return "Today";
  if (d.toDateString() === new Date(t.getTime() - 86400_000).toDateString()) return "Yesterday";
  return d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short" });
}

function roundLabel(x: Subagent, seq: bigint): string {
  const r = x.rounds.find((q) => q.seq === seq);
  if (!r) return `round ${seq}`;
  const t = tsDate(r.startedAt);
  const o = outOf(r);
  return [`round ${seq}`, START_WORD[r.start] ?? "", t ? hhmm(t) : "", o === "running" ? "" : OUT_WORD[o]].filter(Boolean).join(" · ");
}

function inLabel(x: Subagent, seq: bigint, opening: boolean, parent: string): string {
  if (!opening) return "Input";
  const r = x.rounds.find((q) => q.seq === seq);
  if (seq === 1n) return `Task from ${parent}`;
  return r && START_WORD[r.start] === "follow-up" ? `Follow-up from ${parent}` : "Input";
}

/**
 * Entries become blocks the way the root's log does: answers as text, runs of tool steps behind one fold
 * (each call carrying its result), a quiet line where a round starts and where compaction left its mark.
 */
function build(msgs: SubagentMessage[], x: Subagent, parent: string, atStart: boolean): It[] {
  const out: It[] = [];
  const results = new Map<string, SubagentMessage>();
  for (const m of msgs) if (m.role === Role.TOOL && m.toolCallId) results.set(m.toolCallId, m);
  const called = new Set(msgs.flatMap((m) => m.toolCalls.map((t) => t.id)));
  let round = atStart ? 0n : (msgs[0]?.round ?? 0n);
  let opened = false;
  let cmp = false;
  let day = "";
  let time = "";
  const stamp = (d: Date) => {
    const ds = d.toDateString();
    if (ds !== day) {
      if (day) out.push({ k: "day", key: "d" + ds, label: dayLabel(d) });
      day = ds;
      time = "";
    }
    const t = hhmm(d);
    if (t === time) return "";
    return (time = t);
  };
  const fold = (step: FoldStep, m: SubagentMessage) => {
    const last = out[out.length - 1];
    if (last?.k === "fold" && last.cmp === m.compacted) last.steps.push(step);
    else out.push({ k: "fold", key: "f" + m.id, steps: [step], cmp: m.compacted });
  };
  for (const m of msgs) {
    if (m.round && m.round !== round) {
      if (round || (atStart && x.rounds.length > 1)) out.push({ k: "round", key: "r" + m.round + ":" + m.id, seq: m.round, label: roundLabel(x, m.round) });
      round = m.round;
      opened = false;
    }
    if (m.compacted && !cmp) out.push({ k: "cmp", key: "c" + m.id });
    cmp = m.compacted;
    const d = mDate(m);
    switch (m.role) {
      case Role.USER:
        out.push({ k: "in", key: "i" + m.id, m, label: inLabel(x, round || 1n, !opened, parent), at: stamp(d), cmp });
        opened = true;
        break;
      case Role.SUMMARY:
        out.push({ k: "sum", key: "s" + m.id, m, at: stamp(d) });
        break;
      case Role.TOOL:
        if (!called.has(m.toolCallId)) {
          stamp(d);
          fold({ key: "t" + m.id, at: d, text: "", tools: [{ name: m.toolName || "tool", arg: "", err: m.toolError, res: m.text }] }, m);
        }
        break;
      case Role.ASSISTANT: {
        if (!m.toolCalls.length) {
          if (m.text.trim()) out.push({ k: "ans", key: "a" + m.id, m, at: stamp(d), cmp });
          break;
        }
        stamp(d);
        const tools: Tool[] = m.toolCalls.map((t, i) => {
          const r = results.get(t.id);
          const last = i === m.toolCalls.length - 1 || m.toolCalls[i + 1].id !== t.id;
          return { name: t.name, arg: t.argument, err: r?.toolError, res: last ? r?.text : undefined };
        });
        fold({ key: "m" + m.id, at: d, text: m.text.trim(), tools }, m);
        break;
      }
    }
  }
  return out;
}

function SubIn({ it }: { it: Extract<It, { k: "in" }> }) {
  const [all, setAll] = useState(false);
  const long = it.m.text.length > 600 || it.m.text.split("\n").length > 8;
  return (
    <div className={`row k-in sc-in${it.cmp ? " sc-cmpd" : ""}`} data-from="parent">
      <div className="bd">
        <div className="meta">
          <b>{it.label}</b>
          {it.at ? <time>{it.at}</time> : null}
        </div>
        <div className={`you-x${long && !all ? " clamp" : ""}`}>{it.m.text}</div>
        {long ? (
          <button className="lnk sc-more" type="button" onClick={() => setAll(!all)}>
            {all ? "Show less" : it.m.clipped ? "Show more (clipped by the daemon)" : "Show more"}
          </button>
        ) : null}
      </div>
    </div>
  );
}

function SubSummary({ it }: { it: Extract<It, { k: "sum" }> }) {
  const [open, setOpen] = useState(false);
  return (
    <div className={`row k-life k-status${open ? " open" : ""}`}>
      <div className="bd">
        <button className="lbl st-rep" type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          Context summary {open ? "▾" : "▸"}
          {it.at ? <time> {it.at}</time> : null}
        </button>
        {open ? (
          <div className="ans st-rep-b">
            <Md text={it.m.text} />
          </div>
        ) : null}
      </div>
    </div>
  );
}

function answerRow(m: SubagentMessage) {
  return create(OutputRowSchema, {
    id: m.id,
    type: OutputType.MESSAGE,
    kind: OutputKind.ANSWER,
    content: m.clipped ? m.text + "…" : m.text,
    createdAt: m.createdAt,
  });
}

const ItemView = memo(function ItemView({ it, live }: { it: It; live: boolean }) {
  switch (it.k) {
    case "round":
      return (
        <div className="row k-life sc-rnd" data-round={String(it.seq)}>
          <div className="bd">
            <span className="lbl">{it.label}</span>
          </div>
        </div>
      );
    case "cmp":
      return (
        <div className="row k-life sc-cmp">
          <div className="bd">
            <span className="lbl">compacted · the model no longer sees what follows</span>
          </div>
        </div>
      );
    case "day":
      return <DayRow label={it.label} />;
    case "in":
      return <SubIn it={it} />;
    case "sum":
      return <SubSummary it={it} />;
    case "ans":
      return (
        <div className={it.cmp ? "sc-cmpd" : undefined}>
          <OutRow row={answerRow(it.m)} at={it.at} />
        </div>
      );
    case "fold":
      return <FoldView steps={it.steps} live={live} cls={it.cmp ? "sc-cmpd" : undefined} />;
  }
});

/** The subagent's conversation, opened at its end, with "Earlier" above. */
export function SubThread({ x, rootKey, parent, running }: { x: Subagent; rootKey: string; parent: string; running: boolean }) {
  const { c, earlier } = useConv(x.sessionId, rootKey, running);
  const list = useMemo(() => build(c.msgs, x, parent, !c.more), [c.msgs, c.more, x, parent]);
  const tl = useRef<HTMLDivElement>(null);
  const pin = useRef(!TOP);
  const prev = useRef({ first: "", h: 0 });
  useLayoutEffect(() => {
    const el = tl.current;
    if (!el) return;
    const first = list[0]?.key ?? "";
    if (prev.current.first && first !== prev.current.first && !pin.current) el.scrollTop += el.scrollHeight - prev.current.h;
    else if (pin.current) el.scrollTop = el.scrollHeight;
    prev.current = { first, h: el.scrollHeight };
  });
  const tail = list.length && list[list.length - 1].k === "fold" ? list[list.length - 1].key : "";
  return (
    <div
      className="tl sc-tl"
      ref={tl}
      tabIndex={0}
      onScroll={(e) => {
        const el = e.currentTarget;
        pin.current = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
        prev.current.h = el.scrollHeight;
      }}
    >
      <div className="tl-in sc-tl-in">
        {c.more ? (
          <button className="tl-early" type="button" disabled={c.earlier} onClick={() => void earlier()}>
            {c.earlier ? "Loading earlier…" : "Earlier"}
          </button>
        ) : null}
        {c.loading && !c.msgs.length ? <p className="none">Loading the conversation…</p> : null}
        {!c.loading && !c.msgs.length && !c.error ? <p className="none">Nothing in its conversation yet.</p> : null}
        {c.error ? <p className="none err">{c.error}</p> : null}
        {list.map((it) => (
          <ItemView key={it.key} it={it} live={running && it.key === tail} />
        ))}
      </div>
    </div>
  );
}
