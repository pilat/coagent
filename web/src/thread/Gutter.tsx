import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { SubagentRoundEnd, type Subagent } from "../gen/coagent/v1/coagent_pb";
import { MOCK } from "../lib/client";
import { S, closeHelper, openHelper, useSlice } from "../lib/store";
import { subagentsOf } from "../Subagents";
import { ToolLine } from "./Fold";
import type { Item } from "./items";
import { END, OUT_WORD, START_WORD, assignLanes, atId, clockOf, dur, nameOf, placeRounds, span, type Clock, type Rd } from "./rounds";

// `?mock&hover=<subagent id>:<round>` poses one round lit, for screenshots.
const FORCE = MOCK ? new URLSearchParams(window.location.search).get("hover") : null;

type Geo = {
  r: Rd;
  fe: HTMLElement | null;
  te: HTMLElement;
  closed: boolean;
  eye: boolean;
  dep: boolean;
  flat: boolean;
  skip: boolean;
  x: number;
  ox: number;
  y0: number;
  y1: number;
  h: number;
  a: number;
  bot: number;
  segs: [number, number][];
};
type Hot = { key: string; all?: boolean } | null;
type M = {
  B: number;
  memo: Map<string, number>;
  rds: Rd[];
  byKey: Map<string, Rd>;
  rows: HTMLElement[];
  geo: Map<string, Geo>;
  hot: Hot;
  pin: boolean;
  gx: number;
  gw: number;
};

type Slot = { ret: Geo[]; eye: Geo[]; dep: Geo[] };

/** Where a row's mark sits below its top: the speaker's card, an answer's time, a fold's line. */
function off(el: Element): number {
  const c = el.classList;
  if (c.contains("fd-s")) return 10;
  if (c.contains("k-you") || c.contains("k-in")) return c.contains("k-cmd") ? 36 : 39;
  if (c.contains("k-day")) return 30;
  if (c.contains("k-ans")) return 14;
  if (c.contains("k-fold")) return 17;
  if (c.contains("k-live")) return 20;
  return 16;
}

const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/"/g, "&quot;");
const clamp = (v: number, a: number, b: number) => Math.min(Math.max(v, a), b);

function draw(m: M, svg: SVGSVGElement, list: Item[], clock: Clock, phone: boolean, working: boolean) {
  const tlin = svg.parentElement as HTMLElement;
  const tl = tlin.parentElement as HTMLElement;
  const rows = [...tlin.children].filter((c): c is HTMLElement => c.classList.contains("row"));
  m.rows = rows;
  m.geo = new Map();
  if (!rows.length) {
    svg.innerHTML = "";
    return;
  }
  const W = tl.clientWidth;
  const B = phone ? 1 : W >= 700 ? 4 : W >= 480 ? 3 : 1;
  if (B !== m.B) {
    m.B = B;
    m.memo.clear();
  }
  assignLanes(m.rds, B, m.memo);
  const keyEl = new Map<string, HTMLElement>();
  list.forEach((it, i) => rows[i] && keyEl.set(it.key, rows[i]));
  const endEl = rows.findLast((r) => r.classList.contains("k-end") || r.classList.contains("k-live")) ?? rows[rows.length - 1];
  const resolve = (id: number, r: Rd): HTMLElement => {
    if (id === END) return (r.out === "running" ? tlin.querySelector<HTMLElement>(`[data-dock="${r.key}"]`) : null) ?? endEl;
    const i = atId(clock, id);
    const el = i < 0 ? undefined : keyEl.get(clock.keys[i]);
    if (!el) return endEl;
    if (el.classList.contains("k-fold") && el.classList.contains("open"))
      return el.querySelector<HTMLElement>(`[data-oid="${clock.ids[i]}"]`) ?? el;
    return el;
  };

  for (const r of m.rds) {
    if (!r.placed) continue;
    const fe = r.top ? null : resolve(r.s, r);
    const te = resolve(r.e, r);
    const g: Geo = {
      r, fe, te,
      closed: r.out === "completed" || r.out === "failed",
      eye: !r.p && !!fe && fe === te,
      dep: false, flat: false, skip: false,
      x: 0, ox: 0, y0: 0, y1: 0, h: 0, a: 0, bot: 0, segs: [],
    };
    m.geo.set(r.key, g);
  }
  const geos = [...m.geo.values()].sort((a, b) => a.r.x.depth - b.r.x.depth || a.r.i - b.r.i);
  const loops = geos.some((g) => !g.eye);
  // A thread whose loaded rounds all sit inside single folds keeps a slim rail with eyelets only.
  const slim = B === 1 || !loops;
  const sx = slim ? 8 : 11;
  const pitch = B === 4 ? 13 : B === 3 ? 11 : 9;
  const gw = slim ? 30 : sx + pitch * B + (B === 4 ? 15 : 14);
  m.gw = gw;
  tlin.style.setProperty("--w", gw - (phone ? 11 : 16) + "px");

  const T = tlin.getBoundingClientRect();
  m.gx = rows[0].getBoundingClientRect().left - T.left;
  const H = tlin.scrollHeight;
  svg.style.left = m.gx + "px";
  svg.style.width = gw + "px";
  svg.style.height = H + "px";
  const yc = new Map<Element, number>();
  const my = (el: Element) => {
    let v = yc.get(el);
    if (v === undefined) {
      v = Math.round((el.getBoundingClientRect().top - T.top + off(el)) * 2) / 2;
      yc.set(el, v);
    }
    return v;
  };
  const lx = (l: number) => sx + pitch * l;

  const slots = new Map<Element, Slot>();
  const slot = (el: Element) => {
    let s = slots.get(el);
    if (!s) slots.set(el, (s = { ret: [], eye: [], dep: [] }));
    return s;
  };
  for (const g of geos) {
    if (g.r.p) continue;
    if (g.eye) {
      slot(g.fe!).eye.push(g);
      continue;
    }
    if (g.fe) slot(g.fe).dep.push(g);
    if (g.closed) slot(g.te).ret.push(g);
  }
  // One block's joints around its mark: returns inner lane first, the eyelet, departures outer lane first,
  // so loops sharing a row nest instead of crossing. 8 px apart within a kind, 14 px between kinds.
  const joints = new Map<Element, { y: Map<Geo, number>; eye: number }>();
  const jointsOf = (el: Element) => {
    const have = joints.get(el);
    if (have) return have;
    const s = slot(el);
    const seq: [keyof Slot, Geo | null][] = [
      ...s.ret.toSorted((a, b) => a.r.lane - b.r.lane || a.r.i - b.r.i).map((g): [keyof Slot, Geo] => ["ret", g]),
      ...(s.eye.length ? [["eye", null] as [keyof Slot, null]] : []),
      ...s.dep.toSorted((a, b) => b.r.lane - a.r.lane || a.r.i - b.r.i).map((g): [keyof Slot, Geo] => ["dep", g]),
    ];
    const pos: number[] = [];
    seq.forEach(([k], i) => pos.push(i ? pos[i - 1] + (k === seq[i - 1][0] ? 8 : 14) : 0));
    const base = my(el) - (pos.at(-1) ?? 0) / 2;
    const j = { y: new Map<Geo, number>(), eye: base };
    seq.forEach(([, g], i) => (g ? j.y.set(g, base + pos[i]) : (j.eye = base + pos[i])));
    joints.set(el, j);
    return j;
  };
  const topY = Math.max(2, my(rows[0]) - 34);
  for (const g of geos) {
    const r = g.r;
    if (g.eye) {
      g.y0 = g.y1 = jointsOf(g.fe!).eye;
      continue;
    }
    const pg = r.p ? m.geo.get(r.p.key) : undefined;
    if (r.p && (!pg || pg.eye || pg.skip)) {
      g.skip = true;
      continue;
    }
    const l0 = pg ? r.p!.lane : 0;
    g.ox = pg ? lx(r.p!.lane) : sx;
    g.x = lx(r.lane);
    g.flat = !!pg && r.p!.lane === r.lane;
    g.dep = !g.flat && (!!pg || !!g.fe);
    if (pg) {
      // A child leaves its parent's fibre visibly below the parent's landing; a running one docks on its own row.
      const lo = pg.a + 10;
      g.y0 = r.s === END || !g.fe ? lo : clamp(my(g.fe), lo, Math.max(lo, pg.bot - 12));
      const docked = r.out === "running" && g.te.dataset.dock === r.key;
      g.y1 = docked ? Math.max(my(g.te), g.y0 + 12) : clamp(r.out === "running" ? pg.bot : my(g.te), g.y0 + 12, Math.max(g.y0 + 12, pg.bot - 2));
    } else {
      g.y0 = g.fe ? jointsOf(g.fe).y.get(g)! : topY;
      g.y1 = g.closed ? jointsOf(g.te).y.get(g)! : my(g.te);
    }
    g.h = 14 + 4 * Math.max(0, r.lane - l0 - 1);
    if (g.closed) g.h = Math.max(4, Math.min(g.h, (g.y1 - g.y0) / 2 - 1));
    g.a = g.dep ? g.y0 + g.h : g.y0;
    g.bot = g.flat ? g.y1 : g.closed ? g.y1 - g.h : r.out === "running" ? g.y1 : g.y1 - 4;
  }

  const dep = (g: Geo) => `M${g.ox},${g.y0}C${g.ox},${g.y0 + g.h * 0.55} ${g.x},${g.y0 + g.h * 0.45} ${g.x},${g.y0 + g.h}`;
  const retC = (g: Geo) => `C${g.x},${g.y1 - g.h * 0.45} ${g.ox},${g.y1 - g.h * 0.55} ${g.ox},${g.y1}`;
  const ret = (g: Geo) => `M${g.x},${g.y1 - g.h}` + retC(g);
  const full = (g: Geo) =>
    g.flat ? `M${g.x},${g.y0}V${g.y1}` : (g.dep ? dep(g) : `M${g.x},${g.y0}`) + `V${g.bot}` + (g.closed ? retC(g) : "");
  const pill = (x: number, y: number, t: string) => {
    const w = t.length > 1 ? 16 : 12;
    return `<g class="pill"><rect x="${x - w / 2}" y="${y - 6}" width="${w}" height="12" rx="6"/><text x="${x}" y="${y + 3}">${t}</text></g>`;
  };
  const grp = (gs: Geo[], cls: string, k: number, inner: string, top = false) =>
    `<g class="lp ${cls}" data-rs="${gs.map((g) => g.r.key).join(",")}" style="--k:${k.toFixed(3)}"${top ? ' mask="url(#gfade)"' : ""}>${inner}</g>`;
  const P = (c: string, d: string, x = "") => `<path class="${c}" d="${d}"${x}/>`;

  // The bundle: one round alone is a fibre, several overlapping are a band with a count.
  const drawn = geos.filter((g) => !g.eye && !g.skip);
  const bl = drawn.filter((g) => g.r.lane === B);
  const ys = [...new Set(bl.flatMap((g) => [g.a, g.bot]))].sort((a, b) => a - b);
  let bands = "";
  for (let i = 0; i < ys.length - 1; i++) {
    const [a, b] = [ys[i], ys[i + 1]];
    const mm = bl.filter((g) => g.a <= a && g.bot >= b);
    if (mm.length === 1) mm[0].segs.push([a, b]);
    else if (mm.length > 1) {
      const run = mm.some((g) => g.r.out === "running");
      bands += grp(mm, "band" + (run ? " s-running" : ""), 0, P("bp", `M${lx(B)},${a}V${b}`) + (b - a >= 34 ? pill(lx(B), a + 17, (B > 1 ? "+" : "") + mm.length) : ""));
    }
  }

  let s = `<defs><linearGradient id="gfg" x1="0" y1="${topY}" x2="0" y2="${topY + 24}" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#fff" stop-opacity="0"/><stop offset="1" stop-color="#fff"/></linearGradient><mask id="gfade" maskUnits="userSpaceOnUse" x="-40" y="0" width="${gw + 80}" height="${H}"><rect x="-40" y="0" width="${gw + 80}" height="${H}" fill="url(#gfg)"/></mask></defs>`;
  const yEnd = my(endEl);
  const lastAns = rows.findLast((r) => r.classList.contains("k-ans"));
  const outlives = !working && drawn.some((g) => g.r.out === "running" && !g.r.p);
  const yA = outlives && lastAns ? my(lastAns) : yEnd;
  const y0 = clock.more ? topY : my(rows[0]);
  s += `<g${clock.more ? ' mask="url(#gfade)"' : ""}>` + P("gsp", `M${sx},${y0}V${yA}`) + "</g>";
  if (yA < yEnd) s += P("gsp idle", `M${sx},${yA}V${yEnd}`);
  for (const row of rows) {
    const c = row.classList;
    if (c.contains("k-dock")) continue;
    const y = my(row);
    const at = `cx="${sx}" cy="${y}"`;
    if (c.contains("k-you")) s += `<circle class="m-halo" ${at} r="8.5"/><circle class="m-you" ${at} r="5"/>`;
    else if (c.contains("k-in")) s += `<circle class="m-halo" ${at} r="8.5"/><circle class="m-in" ${at} r="5"/>`;
    else if (c.contains("k-ans")) s += `<circle class="${c.contains("fin") ? "m-ans" : "m-dot"}" ${at} r="${c.contains("fin") ? 3.5 : 2.5}"/>`;
    else if (c.contains("k-day")) s += `<circle class="m-day" ${at} r="2.5"/>`;
    else if (c.contains("k-end")) s += `<circle class="m-end" ${at} r="4"/>`;
    else if (c.contains("k-live")) s += `<circle class="m-lh0" ${at} r="8"/><circle class="m-lh1" ${at} r="4.5"/>`;
  }
  const one = (g: Geo) => {
    const r = g.r;
    const run = r.out === "running";
    const l0 = r.p ? r.p.lane : 0;
    const inB = r.lane === B;
    let o = "";
    if (g.dep && r.lane - l0 > 1) {
      o += P("cs", dep(g), ' pathLength="100"');
      if (g.closed) o += P("cs", ret(g), ' pathLength="100"');
    }
    const seg = g.segs.map((q) => `M${g.x},${q[0]}V${q[1]}`);
    const pieces = inB ? (g.dep ? [dep(g)] : []).concat(seg, g.closed && !g.flat ? [ret(g)] : []) : [full(g)];
    const lit = inB ? seg : [full(g)];
    if (run) o += lit.map((d) => P("gl", d)).join("");
    o += pieces.map((d) => P("fb", d)).join("");
    if (run) o += lit.map((d) => P("pu", d)).join("");
    if (g.dep) o += `<circle class="jd" cx="${g.ox}" cy="${g.y0}" r="${r.p ? 2 : 2.5}"/>`;
    if (!g.flat && r.out === "completed") o += `<circle class="jd" cx="${g.ox}" cy="${g.y1}" r="${r.p ? 2.2 : 3}"/>`;
    if (!g.flat && r.out === "failed") o += `<rect class="jf" x="${g.ox - 5.5}" y="${g.y1 - 1.75}" width="11" height="3.5" rx="1.5"/>`;
    if (r.out === "stopped") o += `<circle class="ring" cx="${g.x}" cy="${g.y1}" r="3.2"/>`;
    if (r.out === "killed") o += `<rect class="jf" x="${g.x - 5.5}" y="${g.y1 - 1.75}" width="11" height="3.5" rx="1.5"/>`;
    if (run) o += `<circle class="hd0" cx="${g.x}" cy="${g.y1}" r="8"/><circle class="hd1" cx="${g.x}" cy="${g.y1}" r="4.5"/>`;
    if (r.seq > 1 && !inB) o += pill(g.x, g.a + 9, "r" + r.seq);
    o += P("hit", full(g));
    return grp([g], "s-" + r.out, 0, o, !g.fe && !r.p);
  };
  const ordered = drawn.toSorted((a, b) => a.r.lane - b.r.lane || a.r.i - b.r.i);
  for (const g of ordered) if (g.r.lane < B) s += one(g);
  s += bands;
  for (const g of ordered) if (g.r.lane === B) s += one(g);

  // Eyelet: a round that leaves and returns inside one folded block, drawn small.
  const bw = slim ? 5 : Math.min(10, pitch - 3);
  for (const [el, sl] of slots) {
    if (!sl.eye.length) continue;
    const y = jointsOf(el).eye;
    const x = sx + bw * 1.34;
    const st = sl.eye.some((g) => g.r.out === "running") ? "running" : sl.eye.some((g) => g.r.out === "failed" || g.r.out === "killed") ? "failed" : sl.eye.every((g) => g.r.out === "stopped") ? "stopped" : "completed";
    const d = `M${sx},${y - 6.5}C${x},${y - 9.5} ${x},${y + 9.5} ${sx},${y + 6.5}`;
    s += grp(sl.eye, "s-" + st, 0, P("ey", d) + (sl.eye.length > 1 ? `<text class="ey-n" x="${sx + bw + 7}" y="${y + 3}">${sl.eye.length}</text>` : "") + P("hit", d));
  }
  // Identity thread, lit on hover: joins rounds of one subagent that kept their lane.
  const bySub = new Map<bigint, Geo[]>();
  for (const g of drawn) bySub.set(g.r.x.sessionId, [...(bySub.get(g.r.x.sessionId) ?? []), g]);
  for (const [sid, gs] of bySub) {
    gs.sort((a, b) => a.r.seq - b.r.seq);
    for (let i = 1; i < gs.length; i++) {
      const [p, q] = [gs[i - 1], gs[i]];
      if (p.r.lane === q.r.lane && p.r.lane < B && q.a - 3 > p.bot + 3) s += `<path class="idl" data-s="${sid}" d="M${p.x},${p.bot + 3}V${q.a - 3}"/>`;
    }
  }
  svg.innerHTML = s;
}

function paint(m: M, svg: SVGSVGElement, wash: HTMLDivElement, plate: HTMLDivElement, y?: number) {
  const tlin = svg.parentElement as HTMLElement;
  const tl = tlin.parentElement as HTMLElement;
  const h = m.hot ? m.byKey.get(m.hot.key) : undefined;
  const all = !!m.hot?.all;
  const lit = h ? m.rds.filter((q) => m.geo.has(q.key) && !m.geo.get(q.key)!.skip && (all ? q.x.sessionId === h.x.sessionId : q === h)) : [];
  const on = lit.length > 0;
  const match = (r: Rd) => {
    if (!on || !h) return "";
    if (r === h || (all && r.x.sessionId === h.x.sessionId)) return "hot";
    if (r.x.sessionId === h.x.sessionId || r.x.parentId === h.x.sessionId || h.x.parentId === r.x.sessionId) return "kin";
    return "";
  };
  svg.classList.toggle("has-hot", on);
  svg.querySelectorAll<SVGGElement>(".lp").forEach((el) => {
    const cs = el.dataset.rs!.split(",").map((k) => match(m.byKey.get(k)!));
    el.classList.toggle("hot", cs.includes("hot"));
    el.classList.toggle("kin", !cs.includes("hot") && cs.includes("kin"));
  });
  svg.querySelectorAll<SVGPathElement>(".idl").forEach((el) => el.classList.toggle("on", on && el.dataset.s === String(h!.x.sessionId)));
  tl.parentElement?.querySelectorAll<HTMLElement>(".sar [data-sid]").forEach((el) => el.toggleAttribute("data-lit", !!h && el.dataset.sid === String(h.x.sessionId)));
  m.rows.forEach((e) => e.removeAttribute("data-in"));
  tlin.classList.toggle("focus", on);
  wash.classList.remove("on");
  plate.hidden = true;
  if (!on || !h) return;
  for (const q of lit) {
    const g = m.geo.get(q.key)!;
    const a = g.fe ? m.rows.indexOf(g.fe.closest(".row") as HTMLElement) : 0;
    const b = m.rows.indexOf(g.te.closest(".row") as HTMLElement);
    for (let k = Math.max(a, 0); k <= b; k++) m.rows[k].setAttribute("data-in", "");
  }
  if (all) return;
  const g = m.geo.get(h.key)!;
  const T = tlin.getBoundingClientRect();
  const box = (el: HTMLElement) => (el.querySelector(".bd") ?? el).getBoundingClientRect();
  const ft = g.fe ? box(g.fe).top - T.top : 0;
  const tb = box(g.te).bottom - T.top;
  Object.assign(wash.style, { left: m.gx + m.gw - 10 + "px", top: ft - 6 + "px", height: tb - ft + 12 + "px" });
  wash.classList.add("on");
  const x = h.x;
  const r = h.r;
  const last = x.rounds[x.rounds.length - 1] === r;
  plate.innerHTML =
    `<h4>${esc(nameOf(x))}${h.n > 1 ? `<i class="rb">r${h.seq}</i>` : ""}</h4>` +
    `<div class="mono">${esc([x.agentType, x.model, r.background ? "background" : "foreground"].filter(Boolean).join(" · "))} · round ${h.seq} of ${h.n}</div>` +
    `<div class="mono">${esc(span(r))} · ${OUT_WORD[h.out]}${r.incomplete ? " · incomplete" : ""}</div>` +
    `<div class="mono">${esc(START_WORD[r.start] ?? "")}${r.reconstructed ? " · reconstructed from older records" : ""}</div>` +
    (last && x.resultPreview && h.out !== "running" ? `<p>${esc(x.resultPreview)}</p>` : "");
  plate.style.left = m.gx + m.gw + 6 + "px";
  plate.hidden = false;
  let py = y ?? g.y0 + 26;
  py = Math.max(tl.scrollTop + 8, Math.min(py, tl.scrollTop + tl.clientHeight - plate.offsetHeight - 8));
  plate.style.top = py + "px";
}

type Props = { list: Item[]; rootKey: string; phone: boolean; more: boolean; working: boolean };

/**
 * The spine and every subagent round on it, one SVG over the thread's content box. Layout reruns on a new
 * list, new subagent data or a resize of the content (fold toggles, loaded pages, width); scrolling runs nothing.
 */
export const Gutter = memo(function Gutter({ list, rootKey, phone, more, working }: Props) {
  const svg = useRef<SVGSVGElement>(null);
  const wash = useRef<HTMLDivElement>(null);
  const plate = useRef<HTMLDivElement>(null);
  const subs = useSlice(() => subagentsOf(rootKey));
  const helper = useSlice(() => S.helper);
  const clock = useMemo(() => clockOf(list, more), [list, more]);
  const rds = useMemo(() => placeRounds(subs, clock), [subs, clock]);
  const m = useRef<M>({ B: 0, memo: new Map(), rds: [], byKey: new Map(), rows: [], geo: new Map(), hot: null, pin: false, gx: 0, gw: 0 }).current;
  m.rds = rds;
  m.byKey = new Map(rds.map((r) => [r.key, r]));
  const [ver, setVer] = useState(0);
  const run = useRef(() => {});
  run.current = () => {
    if (!svg.current || !wash.current || !plate.current) return;
    draw(m, svg.current, list, clock, phone, working);
    if (FORCE && !m.hot && m.geo.has(FORCE)) {
      m.hot = { key: FORCE };
      m.pin = true;
    }
    if (m.hot && !m.byKey.has(m.hot.key)) m.hot = null;
    paint(m, svg.current, wash.current, plate.current);
  };
  useLayoutEffect(() => {
    run.current();
    setVer((v) => v + 1);
  }, [list, rds, phone, working]);
  useEffect(() => {
    const tlin = svg.current?.parentElement;
    const tl = tlin?.parentElement;
    if (!tlin || !tl) return;
    let raf = 0;
    const ro = new ResizeObserver(() => {
      if (raf) return;
      raf = requestAnimationFrame(() => {
        raf = 0;
        run.current();
      });
    });
    ro.observe(tlin);
    ro.observe(tl);
    return () => {
      ro.disconnect();
      cancelAnimationFrame(raf);
    };
  }, []);
  // The card pins its subagent's light until it closes (Esc closes it).
  useEffect(() => {
    if (!svg.current || !wash.current || !plate.current) return;
    if (FORCE && m.pin && m.hot?.key === FORCE) return;
    const r = rds.findLast((q) => String(q.x.sessionId) === helper && m.geo.has(q.key));
    m.hot = r ? { key: r.key, all: true } : null;
    m.pin = !!r;
    paint(m, svg.current, wash.current, plate.current);
  }, [helper, ver]);
  useEffect(() => {
    const tlw = svg.current?.parentElement?.parentElement?.parentElement;
    if (!tlw) return;
    const set = (h: Hot, y?: number) => {
      if (m.pin || !svg.current || !wash.current || !plate.current) return;
      m.hot = h;
      paint(m, svg.current, wash.current, plate.current, y);
    };
    const keyOf = (t: EventTarget | null): Hot => {
      if (!(t instanceof Element)) return null;
      const g = t.closest<SVGGElement>(".lp");
      if (g) return { key: g.dataset.rs!.split(",")[0] };
      const b = t.closest<HTMLElement>("[data-rnd]");
      if (b) return { key: b.dataset.rnd! };
      const s = t.closest<HTMLElement>(".sar [data-sid]");
      if (s) {
        const r = m.rds.find((q) => String(q.x.sessionId) === s.dataset.sid && m.geo.has(q.key));
        return r ? { key: r.key, all: true } : null;
      }
      return null;
    };
    const over = (e: MouseEvent) => {
      const k = keyOf(e.target);
      if (!k) return;
      const tlin = svg.current!.parentElement!;
      set(k, e.target instanceof SVGElement ? e.clientY - tlin.getBoundingClientRect().top + 14 : undefined);
    };
    const out = (e: MouseEvent) => {
      if (keyOf(e.target) && keyOf(e.relatedTarget)?.key !== keyOf(e.target)?.key) set(null);
    };
    const click = (e: MouseEvent) => {
      if (!(e.target instanceof Element) || e.target.closest(".sar")) return;
      const k = keyOf(e.target);
      const r = k && m.byKey.get(k.key);
      if (r) openHelper(String(r.x.sessionId));
    };
    const focus = (e: FocusEvent) => {
      const k = e.target instanceof Element && e.target.closest("[data-rnd]") ? keyOf(e.target) : null;
      if (k) set(k);
    };
    const blur = (e: FocusEvent) => {
      if (e.target instanceof Element && e.target.closest("[data-rnd]")) set(null);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && m.pin && S.helper) closeHelper();
    };
    tlw.addEventListener("mouseover", over);
    tlw.addEventListener("mouseout", out);
    tlw.addEventListener("click", click);
    tlw.addEventListener("focusin", focus);
    tlw.addEventListener("focusout", blur);
    window.addEventListener("keydown", esc);
    return () => {
      tlw.removeEventListener("mouseover", over);
      tlw.removeEventListener("mouseout", out);
      tlw.removeEventListener("click", click);
      tlw.removeEventListener("focusin", focus);
      tlw.removeEventListener("focusout", blur);
      window.removeEventListener("keydown", esc);
    };
  }, []);
  return (
    <>
      <div className="wash" ref={wash} />
      <svg className="gut" ref={svg} aria-hidden="true" />
      <div className="plate" ref={plate} hidden />
    </>
  );
});

/** One line per open round at the live end, a child's under its parent's: where each loop's lit head docks. */
export function Dock({ rootKey }: { rootKey: string }) {
  const subs = useSlice(() => subagentsOf(rootKey));
  const cur = (x: Subagent) => {
    const r = x.rounds[x.rounds.length - 1];
    return r?.end === SubagentRoundEnd.OPEN ? r : undefined;
  };
  const open = subs.flatMap((x) => {
    const r = x.depth === 1 ? cur(x) : undefined;
    if (!r) return [];
    const kids = subs.flatMap((k) => {
      const kr = k.depth === 2 && k.parentId === x.sessionId ? cur(k) : undefined;
      return kr ? [{ x: k, r: kr }] : [];
    });
    return [{ x, r }, ...kids];
  });
  const [, tick] = useState(0);
  useEffect(() => {
    if (!open.length) return;
    const iv = window.setInterval(() => tick((n) => n + 1), 10_000);
    return () => window.clearInterval(iv);
  }, [open.length]);
  return open.map(({ x, r }) => {
    const key = `${x.sessionId}:${r.seq}`;
    const t0 = r.startedAt ? Number(r.startedAt.seconds) * 1000 : 0;
    return (
      <div className={`row k-dock hs-run${x.depth > 1 ? " sub" : ""}`} key={key} data-dock={key}>
        <div className="bd">
          <div className="lv">
            <button className="lv-n" type="button" data-rnd={key}>
              {nameOf(x)}
              {x.rounds.length > 1 ? <i className="rb">r{String(r.seq)}</i> : null}
            </button>
            <span className="lv-w">
              {x.latestToolCall ? (
                <span className="lv-t" key={x.latestToolCall.name + x.latestToolCall.argument}>
                  <ToolLine t={{ name: x.latestToolCall.name, arg: x.latestToolCall.argument }} />
                </span>
              ) : (
                <span className="lv-t">{[x.agentType, x.model, r.background ? "background" : "foreground"].filter(Boolean).join(" · ")}</span>
              )}
            </span>
            <span className="lv-e">{t0 ? dur(Date.now() - t0) : "running"}</span>
          </div>
        </div>
      </div>
    );
  });
}
