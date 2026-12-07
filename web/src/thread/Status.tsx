import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import {
  BudgetState,
  ContextPartKind,
  ContextPartSource,
  SessionEventType,
  type BackgroundProcess,
  type GetSessionStatusResponse,
} from "../gen/coagent/v1/coagent_pb";
import { handleApiError, sessions } from "../lib/client";
import { S, emit, setStatusOpen, tsDate, useSlice, type Root } from "../lib/store";

/* The session Status panel: the root's meters from GetSessionStatus, read while its thread or Home shows it. */

type Got = { res: GetSessionStatusResponse | null };
const STATUS = new Map<string, Got>();
const READ_AT = new Map<string, number>();
const reading = new Set<string>();
const GAP = 4000;

/** Reads the root's status into the cache its thread and Home share; one read per root at a time. */
export async function loadStatus(rootKey: string, rootId: bigint) {
  if (reading.has(rootKey)) return;
  reading.add(rootKey);
  READ_AT.set(rootKey, Date.now());
  try {
    STATUS.set(rootKey, { res: await sessions.getSessionStatus({ sessionId: rootId }) });
  } catch (e) {
    handleApiError(e);
    if (!STATUS.has(rootKey)) STATUS.set(rootKey, { res: null });
  } finally {
    reading.delete(rootKey);
    emit();
  }
}
/** When the root's last status read started; 0 before any. */
export const statusReadAt = (rootKey: string) => READ_AT.get(rootKey) ?? 0;
export const statusOf = (rootKey: string) => STATUS.get(rootKey)?.res ?? null;

/** Reads the root's status when its thread opens, then on its activity hints, at most once per GAP. */
export function useStatus(rootKey: string, rootId: bigint) {
  useEffect(() => {
    let timer = 0;
    void loadStatus(rootKey, rootId);
    const onHint = (type: SessionEventType) => {
      if (type !== SessionEventType.ACTIVITY || timer) return;
      timer = window.setTimeout(() => {
        timer = 0;
        void loadStatus(rootKey, rootId);
      }, Math.max(250, GAP - (Date.now() - statusReadAt(rootKey))));
    };
    const set = S.hint.get(rootKey) ?? new Set();
    set.add(onHint);
    S.hint.set(rootKey, set);
    return () => {
      set.delete(onHint);
      window.clearTimeout(timer);
    };
  }, [rootKey, rootId]);
}

/* ---------- the figures ---------- */

type Seg = "ins" | "tool" | "ovh" | "sum" | "msg" | "res";
type Ctx = {
  used: number;
  win: number;
  reserve: number;
  live: boolean;
  approx: boolean;
  parts: { k: Seg; tokens: number }[];
  /** When instructions and tools were last measured by the runner; null when live or never. */
  remembered: Date | null;
  /** Instructions and tools are the remainder of the last measured total. */
  remainder: boolean;
  /** Read from the session list row, before the first status reply. */
  fromList: boolean;
};
type Lv = "calm" | "near" | "full";
type Glance = { got: boolean; ctx: Ctx | null; cost: number; bg: BackgroundProcess[]; res: GetSessionStatusResponse | null };

const SEG: Record<number, Seg> = {
  [ContextPartKind.SYSTEM_PROMPT]: "ins",
  [ContextPartKind.TOOL_DEFINITIONS]: "tool",
  [ContextPartKind.UNMEASURED_OVERHEAD]: "ovh",
  [ContextPartKind.SUMMARY]: "sum",
  [ContextPartKind.USER_MESSAGES]: "msg",
  [ContextPartKind.ASSISTANT_MESSAGES]: "msg",
  [ContextPartKind.TOOL_CALLS]: "msg",
  [ContextPartKind.IMAGES]: "msg",
  [ContextPartKind.TOOL_RESULTS]: "res",
};
const ORDER: Seg[] = ["ins", "tool", "ovh", "sum", "msg", "res"];
const NAME: Record<Seg | "free" | "rsv", string> = {
  ins: "Instructions",
  tool: "Tool definitions",
  ovh: "Instructions, tools",
  sum: "Compaction summary",
  msg: "Messages",
  res: "Tool results",
  free: "Free",
  rsv: "Reserve",
};

function glanceOf(r: Root, got?: Got): Glance {
  const res = got?.res ?? null;
  if (res) {
    const c = res.context;
    const sums = new Map<Seg, number>();
    let remembered: Date | null = null;
    let remainder = false;
    c?.parts.forEach((p) => {
      const k = SEG[p.kind];
      if (k && p.tokens > 0n) sums.set(k, (sums.get(k) ?? 0) + Number(p.tokens));
      if (p.source === ContextPartSource.REMEMBERED) remembered = tsDate(p.rememberedAt) ?? remembered;
      if (p.source === ContextPartSource.REMAINDER) remainder = true;
    });
    const ctx: Ctx | null = c
      ? {
          used: Number(c.usedTokens),
          win: Number(c.windowTokens),
          reserve: Number(c.outputReserveTokens),
          live: c.live,
          approx: c.approximate,
          parts: ORDER.filter((k) => sums.has(k)).map((k) => ({ k, tokens: sums.get(k)! })),
          remembered,
          remainder,
          fromList: false,
        }
      : null;
    return { got: true, ctx, cost: res.costUsd, bg: res.backgroundProcesses, res };
  }
  const ctx = r.ctx > 0 ? { used: r.ctx, win: r.win, reserve: 0, live: false, approx: false, parts: [], remembered: null, remainder: false, fromList: true } : null;
  return { got: !!got, ctx, cost: 0, bg: [], res: null };
}

/** How much is left before the reserve, or before the window when no reserve is known. */
const leftOf = (c: Ctx) => c.win - c.reserve - c.used;

function levelOf(c: Ctx | null): Lv {
  if (!c || !c.win) return "calm";
  const left = leftOf(c);
  if (left <= 0) return "full";
  if (c.reserve ? left < 0.15 * c.win : c.used >= 0.8 * c.win) return "near";
  return "calm";
}

function tok(n: number): string {
  if (n >= 1e6) return (n / 1e6).toFixed(n >= 1e7 ? 0 : 1).replace(/\.0$/, "") + "M";
  if (n >= 1e5) return Math.round(n / 1e3) + "k";
  if (n >= 1e3) return (n / 1e3).toFixed(1).replace(/\.0$/, "") + "k";
  return String(n);
}
const usd = (x: number) => "$" + x.toFixed(2);
const pct = (a: number, b: number) => (b ? Math.round((a / b) * 100) : 0);

function age(ms: number): string {
  const m = Math.max(0, Math.round(ms / 60000));
  if (m < 1) return "now";
  if (m < 60) return `${m} m`;
  return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, "0")} m`;
}
function secs(s: number): string {
  if (s < 3600) return `${Math.round(s / 60)} m`;
  return `${Math.floor(s / 3600)} h${s % 3600 ? ` ${Math.round((s % 3600) / 60)} m` : ""}`;
}

const bgClass = (st: string) => (/fail|kill|error|timeout/i.test(st) ? "hs-fail" : /exit|done|complet|finish/i.test(st) ? "hs-done" : "hs-run");
const running = (g: Glance) => g.bg.filter((p) => bgClass(p.state) === "hs-run").length;

/* ---------- sections ---------- */

function ContextSection({ c }: { c: Ctx | null }) {
  if (!c)
    return (
      <div className="stt-s stt-cx">
        <h3>Context</h3>
        <p className="stt-n">Nothing measured yet.</p>
      </div>
    );
  const fig = (c.approx ? "~" : "") + (c.win ? pct(c.used, c.win) + "%" : tok(c.used));
  const lv = levelOf(c);
  // The parts are a len/4 estimate: they are scaled to the measured total so the bar stays the window.
  const est = c.parts.reduce((n, p) => n + p.tokens, 0);
  const scale = est ? c.used / est : 0;
  const rsv = c.win ? Math.min(c.reserve, Math.max(0, c.win - c.used)) : 0;
  const free = c.win ? Math.max(0, c.win - c.used - rsv) : 0;
  const rows: { k: Seg | "free" | "rsv"; v: number; t: string }[] = c.parts.map((p) => ({ k: p.k, v: p.tokens * scale, t: "~" + tok(p.tokens) }));
  if (c.win) {
    rows.push({ k: "free", v: free, t: tok(free) });
    if (rsv) rows.push({ k: "rsv", v: rsv, t: tok(rsv) });
  }
  const label = rows.map((x) => `${NAME[x.k]} ${pct(x.v, c.win)}%`).join(", ");
  return (
    <div className="stt-s stt-cx">
      <h3>Context</h3>
      <p className="stt-big">
        <b>{fig}</b>
        <span>{c.win ? `${tok(c.used)} of ${tok(c.win)} tokens` : "tokens, window unknown"}</span>
      </p>
      {c.win ? (
        <div className="stt-bar" role="img" aria-label={c.parts.length ? label : `${pct(c.used, c.win)}% used`}>
          {c.parts.length ? (
            c.parts.map((p) => <i key={p.k} data-k={p.k} style={{ "--v": p.tokens * scale } as React.CSSProperties} />)
          ) : (
            <i className="all" style={{ "--v": c.used } as React.CSSProperties} />
          )}
          {free ? <i data-k="free" style={{ "--v": free } as React.CSSProperties} /> : null}
          {rsv ? <i data-k="rsv" style={{ "--v": rsv } as React.CSSProperties} /> : null}
        </div>
      ) : null}
      {c.win && lv !== "calm" ? (
        <p className="stt-w">{lv === "full" ? (c.reserve ? "No room left before the reserve" : "The window is full") : `${tok(leftOf(c))} left before ${c.reserve ? "the reserve" : "the window ends"}`}</p>
      ) : null}
      {c.parts.length ? (
        <ul className="stt-l">
          {rows.map((x) => (
            <li key={x.k} data-k={x.k}>
              <i />
              <span>{NAME[x.k]}</span>
              <em>{x.t}</em>
              <b>{c.win ? pct(x.v, c.win) + "%" : ""}</b>
            </li>
          ))}
        </ul>
      ) : null}
      <p className="stt-n">{howOf(c)}</p>
    </div>
  );
}

function clock(d: Date): string {
  const t = d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
  return d.toDateString() === new Date().toDateString() ? t : `${d.toLocaleDateString([], { day: "numeric", month: "short" })} ${t}`;
}

/** One plain line on how the figures were obtained. */
function howOf(c: Ctx): string {
  if (c.fromList) return "Last measured request; details are loading.";
  const total = c.approx ? (c.live ? " The total is projected, not measured." : " The total is their sum, not measured.") : "";
  if (!c.parts.length) return "No split by part yet." + total;
  if (c.live) return "Estimated from the running request; the parts need not add up to the total." + total;
  const ovh = c.remembered
    ? `instructions and tools as last measured at ${clock(c.remembered)}`
    : c.remainder
      ? "instructions and tools as the rest of the last measured total"
      : "instructions and tools not measured yet";
  return `Estimated from the conversation; ${ovh}.` + total;
}

function SpendSection({ res }: { res: GetSessionStatusResponse }) {
  const b = res.budget;
  const shown = b && (b.state === BudgetState.ARMED || b.state === BudgetState.FIRED) ? b : undefined;
  if (!res.promptTokens && !res.completionTokens && !res.costUsd && !shown) return null;
  const fired = shown?.state === BudgetState.FIRED;
  let meter: { v: number; lv: Lv; dt: string; dd: string } | null = null;
  if (shown?.costLimitUsd) {
    const f = shown.costSpentUsd / shown.costLimitUsd;
    meter = {
      v: Math.min(100, f * 100),
      lv: fired || f >= 1 ? "full" : f >= 0.85 ? "near" : "calm",
      dt: fired ? "Budget reached" : "Budget",
      dd: `${usd(shown.costSpentUsd)} of ${usd(shown.costLimitUsd)}`,
    };
  } else if (shown?.durationLimitSeconds) {
    const lim = Number(shown.durationLimitSeconds);
    const el = Number(shown.elapsedSeconds ?? 0n);
    const f = lim ? el / lim : 0;
    meter = { v: Math.min(100, f * 100), lv: fired || f >= 1 ? "full" : f >= 0.85 ? "near" : "calm", dt: fired ? "Time budget reached" : "Time budget", dd: `${secs(el)} of ${secs(lim)}` };
  }
  const time = shown?.costLimitUsd && shown.durationLimitSeconds ? `${secs(Number(shown.elapsedSeconds ?? 0n))} of ${secs(Number(shown.durationLimitSeconds))}` : "";
  return (
    <div className="stt-s">
      <h3>Spend</h3>
      <dl className="stt-kv">
        <dt>In</dt>
        <dd>{tok(Number(res.promptTokens))}</dd>
        <dt>Out</dt>
        <dd>{tok(Number(res.completionTokens))}</dd>
        {res.cacheReadTokens ? (
          <>
            <dt>Cached</dt>
            <dd>{tok(Number(res.cacheReadTokens))}</dd>
          </>
        ) : null}
        <dt>Cost</dt>
        <dd>{usd(res.costUsd)}</dd>
      </dl>
      {meter ? (
        <div className="stt-bud" data-lv={meter.lv}>
          <dl className="stt-kv">
            <dt>{meter.dt}</dt>
            <dd>{meter.dd}</dd>
            {time ? (
              <>
                <dt>Time</dt>
                <dd>{time}</dd>
              </>
            ) : null}
          </dl>
          <span className="stt-m">
            <i style={{ "--v": meter.v + "%" } as React.CSSProperties} />
          </span>
        </div>
      ) : null}
    </div>
  );
}

function BackgroundSection({ bg, rootId }: { bg: BackgroundProcess[]; rootId: bigint }) {
  if (!bg.length) return null;
  return (
    <div className="stt-s">
      <h3>
        Background <em>{bg.length}</em>
      </h3>
      <ul className="stt-bgl">
        {bg.map((p) => {
          const at = tsDate(p.startedAt);
          const by = p.ownerSessionId && p.ownerSessionId !== rootId ? `subagent #${p.ownerSessionId}` : "this session";
          return (
            <li key={p.id} className={bgClass(p.state)} title={`${p.id}, ${p.state}, started by ${by}`}>
              <i className="lamp" />
              <code>{p.id}</code>
              <em>{at ? age(Date.now() - at.getTime()) : p.state}</em>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function EnvSection({ res }: { res: GetSessionStatusResponse }) {
  const e = res.environment;
  if (!e) return null;
  const mcp = e.mcpServers.join(", ");
  return (
    <div className="stt-s">
      <h3>Environment</h3>
      <dl className="stt-kv">
        {e.workDir ? (
          <>
            <dt>Directory</dt>
            <dd className="path" title={e.workDir}>
              {"‎" + e.workDir}
            </dd>
          </>
        ) : null}
        {e.branch ? (
          <>
            <dt>Branch</dt>
            <dd title={e.branch}>{e.branch}</dd>
          </>
        ) : null}
        {e.worktreeRepoRoot ? (
          <>
            <dt>Worktree of</dt>
            <dd className="path" title={e.worktreeRepoRoot}>
              {"‎" + e.worktreeRepoRoot}
            </dd>
          </>
        ) : null}
        {e.model ? (
          <>
            <dt>Model</dt>
            <dd>{e.model + (e.effort ? ", " + e.effort : "")}</dd>
          </>
        ) : null}
        {e.agentType ? (
          <>
            <dt>Agent</dt>
            <dd>{e.agentType}</dd>
          </>
        ) : null}
        {e.orchestrator ? (
          <>
            <dt>Coordinator</dt>
            <dd>yes</dd>
          </>
        ) : null}
        <dt>Sandbox</dt>
        <dd>{e.sandboxEnabled ? "on" : "off"}</dd>
        {mcp ? (
          <>
            <dt>MCP</dt>
            <dd className="many" title={mcp}>
              {mcp}
            </dd>
          </>
        ) : null}
      </dl>
    </div>
  );
}

function Body({ g, rootId }: { g: Glance; rootId: bigint }) {
  return (
    <div className="stt-b">
      <div className="stt-in">
        <ContextSection c={g.ctx} />
        {g.res ? <SpendSection res={g.res} /> : null}
        <BackgroundSection bg={g.bg} rootId={rootId} />
        {g.res ? <EnvSection res={g.res} /> : null}
      </div>
    </div>
  );
}

function Meter({ c }: { c: Ctx | null }) {
  if (!c?.win) return null;
  return (
    <span className="stt-m">
      <i style={{ "--v": Math.min(100, pct(c.used, c.win)) + "%" } as React.CSSProperties} />
    </span>
  );
}
const figure = (c: Ctx | null) => (c ? (c.approx ? "~" : "") + (c.win ? pct(c.used, c.win) + "%" : tok(c.used)) : "");

function useGlance(r: Root): Glance {
  const got = useSlice(() => STATUS.get(r.key));
  return glanceOf(r, got);
}

/** The git branch the root's work dir has checked out, from its last status read; empty before one or outside git. */
export function useBranch(r: Root): string {
  return useSlice(() => STATUS.get(r.key)?.res?.environment?.branch ?? "");
}
const empty = (g: Glance) => !g.res && !g.ctx;

export type StatusPlace = "column" | "collapsed" | "chip";

export function statusPlace(width: number, split: boolean, open: boolean): StatusPlace {
  // Page padding + navigation + thread: 32 + 280 + 720; with a split: 32 + 320 + 440 + 720.
  if (width <= (split ? 1512 : 1032)) return "chip";
  return open ? "column" : "collapsed";
}

function Running({ g }: { g: Glance }) {
  const n = running(g);
  return n ? (
    <span className="stt-bg hs-run" title={`${n} background ${n === 1 ? "process" : "processes"} running`}>
      <i className="lamp" />
      {n}
    </span>
  ) : null;
}

/** The root's meters and subagent list in their own layout column. */
export function StatusColumn({ r, children, scrollTop }: { r: Root; children: ReactNode; scrollTop: React.RefObject<number> }) {
  const g = useGlance(r);
  const section = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    if (section.current) section.current.scrollTop = scrollTop.current;
  }, []);
  return (
    <div className="stt-col">
      <section
        ref={section}
        className="stt"
        data-lv={levelOf(g.ctx)}
        aria-label="Status"
        onScroll={(e) => {
          scrollTop.current = e.currentTarget.scrollTop;
        }}
      >
        <button className="stt-h" type="button" aria-expanded title="Collapse" onClick={() => setStatusOpen(false)}>
          <span className="stt-t">Status</span>
          <Running g={g} />
          <i className="car">›</i>
        </button>
        <Body g={g} rootId={r.id} />
      </section>
      {children}
    </div>
  );
}

/** The header chip: expands a collapsed column; on a narrow window opens a popover, on the phone the full-screen sheet. */
export function StatusChip({ r, phone, place }: { r: Root; phone: boolean; place: "collapsed" | "chip" }) {
  const g = useGlance(r);
  const [open, setOpen] = useState(false);
  const pop = useRef<HTMLElement>(null);
  const chip = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!open) return;
    const key = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    const down = (e: PointerEvent) => {
      const t = e.target as Node;
      if (!pop.current?.contains(t) && !chip.current?.contains(t)) setOpen(false);
    };
    window.addEventListener("keydown", key);
    if (!phone) document.addEventListener("pointerdown", down);
    return () => {
      window.removeEventListener("keydown", key);
      document.removeEventListener("pointerdown", down);
    };
  }, [open, phone]);
  if (empty(g) && place === "chip") return null;
  const lv = levelOf(g.ctx);
  return (
    <>
      <button
        ref={chip}
        className="stt-chip"
        type="button"
        data-lv={lv}
        aria-expanded={open}
        aria-label="Status"
        onClick={() => (place === "collapsed" ? setStatusOpen(true) : setOpen(!open))}
      >
        <Running g={g} />
        <Meter c={g.ctx} />
        {g.ctx ? <b className="stt-pc">{figure(g.ctx)}</b> : null}
        {g.cost ? usd(g.cost) : null}
        {!g.ctx && !g.cost ? "Status" : null}
      </button>
      {open && !phone ? (
        <section ref={pop} className="stt pop" data-lv={lv} aria-label="Status">
          <Body g={g} rootId={r.id} />
        </section>
      ) : null}
      {open && phone ? (
        <div className="sheet" role="dialog" aria-label="Status">
          <div className="ta-h">
            <button className="back" type="button" onClick={() => setOpen(false)} aria-label="Back to the thread">
              ‹
            </button>
            <h1>Status</h1>
          </div>
          <section className="stt" data-lv={lv}>
            <Body g={g} rootId={r.id} />
          </section>
        </div>
      ) : null}
    </>
  );
}
