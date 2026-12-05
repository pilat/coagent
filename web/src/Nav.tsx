import {
  CAP,
  N,
  STEP,
  capped,
  goHome,
  goProject,
  goThread,
  HOLD,
  hold,
  newCoordinator,
  newTemporaryChat,
  openSearch,
  openStart,
  orderedCoords,
  orderedRoots,
  projectNodes,
  rowName,
  rowWord,
  showMore,
  type PNode,
} from "./lib/navstate";
import { S, emit, mono, needs, stateOf, type Root } from "./lib/store";
import { forgetToken } from "./lib/token";
import { WorktreeChip } from "./ui";

/** How long an idle root has been quiet, for the list's cooling steps. */
export function ageOf(r: Root): "m" | "h" | "d" | undefined {
  if (stateOf(r).word !== "Idle" || !r.at) return undefined;
  const ms = Date.now() - r.at;
  return ms < 3600_000 ? "m" : ms < 86400_000 ? "h" : "d";
}

const blocked = (rs: Root[]) => rs.some((r) => stateOf(r).k === "blocked");

function Agg({ rs }: { rs: Root[] }) {
  const n = rs.filter(needs).length;
  const w = rs.filter((r) => stateOf(r).k === "working").length;
  return (
    <span className="agg">
      {n ? <i className={`a-n${blocked(rs) ? " blk" : ""}`} title={`${n} need you`}>{n}</i> : null}
      {w ? <i className="a-w" title={`${w} working`}>{w}</i> : null}
    </span>
  );
}

const lit = (r: Root) => needs(r) || stateOf(r).k === "working" || (S.view === "thread" && S.open === r.key);

/** A project's tree rows: the most recent few, then whatever is lit or open. */
function treeRoots(name: string) {
  return capped(orderedRoots(name), "p:" + name, CAP.roots, lit);
}

function MoreRow({ rest, k, base, step, what }: { rest: number; k: string; base: number; step: number; what: string }) {
  if (rest <= 0) return null;
  const n = Math.min(rest, step);
  return (
    <button className="more-l" title={`${rest} more ${what}`} onClick={() => showMore(k, base, step)}>
      Show {n} more
    </button>
  );
}

function SRow({ r }: { r: Root }) {
  const st = stateOf(r);
  const on = S.view === "thread" && S.open === r.key;
  const name = rowName(r);
  return (
    <div className="srw">
      <button className={`srow st-${st.k}${on ? " on" : ""}`} data-age={ageOf(r)} title={name} onClick={() => goThread(r.key)}>
        <i className="lamp" />
        <span className="nm">{name}</span>
        <span className="aux">
          {r.worktree ? <WorktreeChip name={r.worktree} /> : null}
          <span className="stw">{rowWord(r)}</span>
        </span>
      </button>
    </div>
  );
}

function ProjectGroup({ p, phone }: { p: PNode; phone: boolean }) {
  const f = S.filter;
  const all = orderedRoots(p.name);
  const match = (r: Root) => !f || (f === "needs" ? needs(r) : stateOf(r).k === "working");
  const vis = all.filter(match);
  if (f && !vis.length) return null;
  // The phone tree keeps only what is lit; the rest is one tap away in the project.
  const open = f ? true : phone ? false : !S.shut[p.name];
  const cap = open && !f ? treeRoots(p.name) : null;
  const shown = !open ? vis.filter(lit) : cap ? cap.shown : vis;
  const folded = open || phone ? 0 : vis.length - shown.length;
  return (
    <div className={"pg " + (p.temp ? "k-temp" : "k-perm")}>
      <div className={`prow${S.view === "project" && S.proj === p.name ? " on" : ""}`}>
        {phone ? null : (
          <button
            className="tg"
            aria-expanded={open}
            aria-label={(open ? "Collapse " : "Expand ") + p.name}
            onClick={() => {
              S.shut[p.name] = !S.shut[p.name];
              emit();
            }}
          >
            {open ? "▾" : "▸"}
          </button>
        )}
        <button className="pn" title={p.name} onClick={() => goProject(p.name)}>
          <span className="nm">{p.name}</span>
          <Agg rs={all} />
        </button>
        {phone || p.temp ? null : (
          <button className="padd" aria-label={"New task in " + p.name} title={"New task in " + p.name} onClick={() => openStart(p.name)}>
            +
          </button>
        )}
      </div>
      {shown.map((r) => (
        <SRow key={r.key} r={r} />
      ))}
      {folded ? (
        <button
          className="more-l"
          onClick={() => {
            S.shut[p.name] = false;
            emit();
          }}
        >
          +{folded} more
        </button>
      ) : null}
      {cap ? <MoreRow rest={cap.rest} k={"p:" + p.name} base={CAP.roots} step={STEP.roots} what="sessions" /> : null}
    </div>
  );
}

/** A project past the cap stays listed while it is open, or has a lit session (or one matching the filter). */
function keepProject(p: PNode, f: typeof S.filter): boolean {
  if (S.proj === p.name) return true;
  return orderedRoots(p.name).some((r) => (f === "working" ? stateOf(r).k === "working" : f === "needs" ? needs(r) : lit(r)));
}

const SEARCH_ICON = (
  <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
    <circle cx="9" cy="9" r="5.5" />
    <path d="M13 13l4 4" />
  </svg>
);

export function Nav({ phone }: { phone: boolean }) {
  const all = [...S.roots.values()];
  const f = S.filter;
  const nN = all.filter(needs).length;
  const nW = all.filter((r) => stateOf(r).k === "working").length;
  const match = (r: Root) => !f || (f === "needs" ? needs(r) : stateOf(r).k === "working");
  const cc = capped(orderedCoords().filter(match), "coords", CAP.coords, lit);
  const cs = cc.shown;
  const flt = (k: "needs" | "working", n: number, label: string) => (
    <button
      className={`flt f-${k}${f === k ? " on" : ""}${k === "needs" && blocked(all) ? " blk" : ""}`}
      aria-pressed={f === k}
      onClick={() => {
        S.filter = f === k ? null : k;
        emit();
      }}
    >
      <b>{n}</b>
      {label}
    </button>
  );
  const every = projectNodes();
  const nodes = every.filter((n) => !n.coordOnly);
  const pc = capped(nodes.filter((n) => !n.temp), "projects", CAP.projects, (n) => keepProject(n, f));
  const tc = capped(nodes.filter((n) => n.temp), "temp", CAP.temp, (n) => keepProject(n, f));
  const perm = pc.shown;
  const temp = tc.shown;
  const temps = new Set(every.filter((n) => n.temp).map((n) => n.name));
  const group = (p: PNode) => <ProjectGroup key={p.name} p={p} phone={phone} />;
  const home = !phone && S.view === "home" && !N.start;
  return (
    <aside className="sb" aria-label="Projects">
      <div className="sb-top">
        <button className={"brand" + (home ? " on" : "")} aria-label="Home" aria-current={home ? "page" : undefined} onClick={goHome}>
          coagent
        </button>
        <div className="flts" role="group" aria-label="Show only">
          {flt("needs", nN, nN === 1 ? "needs you" : "need you")}
          {flt("working", nW, "working")}
        </div>
      </div>
      <div className="sb-act">
        <button className="find" onClick={openSearch} aria-label="Search by name">
          <span className="fi">{SEARCH_ICON}</span>
          <span>Search…</span>
          {phone ? null : <kbd>Ctrl K</kbd>}
        </button>
        <button className="newt" onClick={() => openStart()} aria-label="New task">
          {phone ? "+" : "+ New task"}
        </button>
      </div>
      <div className="sb-list">
        {S.error && !S.loaded ? <p className="none">{S.error}</p> : null}
        {!S.loaded && !S.error ? <p className="none">Loading…</p> : null}
        <div className={HOLD} {...hold}>
          <section className="sec z-coord">
            <h3>
              <span>Coordinators</span>
            </h3>
            {cs.map((c) => {
              const st = stateOf(c);
              const tmp = temps.has(c.project);
              return (
                <button
                  key={c.key}
                  className={`crow st-${st.k}${S.view === "thread" && S.open === c.key ? " on" : ""}`}
                  data-age={ageOf(c)}
                  title={rowName(c)}
                  onClick={() => goThread(c.key)}
                >
                  <i className="hub">{mono(c)}</i>
                  <span className="nm">{rowName(c)}</span>
                  <span className="aux">
                    <span className="stw">{rowWord(c)}</span>
                  </span>
                  <span className="sen">{tmp ? "in a temporary project" : "started in " + c.project}</span>
                </button>
              );
            })}
            <MoreRow rest={cc.rest} k="coords" base={CAP.coords} step={STEP.coords} what="coordinators" />
            <button className="crow nrow ncrd" disabled={!!N.busy} onClick={() => void newCoordinator()}>
              <i className="hub">+</i>
              <span className="nm">{N.busy === "coord" ? "Creating…" : "New coordinator"}</span>
              <span className="sen">starts in a temporary project</span>
            </button>
          </section>
          {S.loaded ? (
            <section className="sec z-perm">
              <h3>
                <span>Projects</span>
              </h3>
              {perm.map(group)}
              <MoreRow rest={pc.rest} k="projects" base={CAP.projects} step={STEP.projects} what="projects" />
              {perm.length === 0 ? <p className="none">No projects yet.</p> : null}
            </section>
          ) : null}
        </div>
      </div>
      <div className={"sb-temp " + HOLD} {...hold}>
        <section className="sec z-temp">
          <h3>
            <span>Temporary</span>
          </h3>
          {temp.map(group)}
          <MoreRow rest={tc.rest} k="temp" base={CAP.temp} step={STEP.temp} what="temporary projects" />
          <button className="srow nrow ntmp" disabled={!!N.busy} onClick={() => void newTemporaryChat()}>
            <i className="lamp" />
            <span className="nm">{N.busy === "temp" ? "Creating…" : "New temporary chat"}</span>
          </button>
          {N.err ? <p className="nv-err">{N.err}</p> : null}
        </section>
      </div>
      <div className="sb-foot">
        <span className="cst">
          <i className={`conn c-${S.conn === "live" ? "ok" : S.conn === "retry" ? "retry" : "none"}`} />
          <span>{S.conn === "live" ? "live" : S.conn === "retry" ? "reconnecting…" : "connecting…"}</span>
        </span>
        <button className="setb" onClick={() => forgetToken()}>
          Forget token
        </button>
      </div>
    </aside>
  );
}

/** 900-1199 px with the split open: the tree with its words switched off. */
export function RailNav({ onOpen }: { onOpen: () => void }) {
  const it: React.ReactNode[] = [];
  const sess = (r: Root) =>
    it.push(
      <i key={r.key} className={`rl st-${stateOf(r).k}${S.view === "thread" && S.open === r.key ? " on" : ""}`}>
        <i className="lamp" />
      </i>,
    );
  const cs = orderedCoords();
  if (cs.length) {
    it.push(<b key="zc" className="rz" />);
    cs.forEach(sess);
  }
  it.push(<b key="zp" className="rz" />);
  const nodes = projectNodes().filter((n) => !n.coordOnly);
  capped(nodes, "projects", CAP.projects, (n) => keepProject(n, null)).shown.forEach((p) => {
    it.push(<i key={"p" + p.name} className={"rp " + (p.temp ? "k-temp" : "k-perm")} />);
    treeRoots(p.name).shown.forEach(sess);
  });
  return (
    <aside className="sb rnav" aria-label="Projects, words hidden">
      <button className="rn" onClick={onOpen} aria-label="Show the full tree" title="Show the full tree">
        {it}
      </button>
    </aside>
  );
}
