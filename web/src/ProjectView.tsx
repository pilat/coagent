import { useState } from "react";
import { FileField } from "./FileField";
import { handleApiError, sessions } from "./lib/client";
import { CAP, HOLD, STEP, capped, goThread, hold, orderedRoots, projectNode, rowName, rowWord, showMore } from "./lib/navstate";
import { sendLocal } from "./lib/send";
import { S, hhmm, loadAll, needs, openThread, previewLine, stateOf, toNav, tsDate, type Root } from "./lib/store";
import { WorktreeChip } from "./ui";

const H = 3600_000;
const pad = (n: number) => String(n).padStart(2, "0");

function Clock({ r, w0, w1 }: { r: Root; w0: number; w1: number }) {
  const pct = (t: number) => Math.max(0, Math.min(100, ((t - w0) / (w1 - w0)) * 100));
  const at = tsDate(r.latest?.createdAt)?.getTime();
  const now = Date.now();
  const working = stateOf(r).k === "working";
  const marks: React.ReactNode[] = [];
  if (at != null && at >= w0) {
    const a = Math.max(0, Math.min(1, 1 - (now - at) / (3 * H)));
    marks.push(<i key="l" className="sp" style={{ left: pct(at) + "%", width: "0.6%", ["--a" as string]: a.toFixed(2) }} />);
  }
  if (working) {
    const from = at != null && now - at < 30 * 60_000 ? at : now - 4 * 60_000;
    marks.push(
      <i key="w" className="sp live" style={{ left: pct(from) + "%", width: Math.max(pct(now) - pct(from), 0.4) + "%" }} />,
    );
  }
  return (
    <span className="trk" aria-hidden="true">
      {marks}
    </span>
  );
}

function PRow({ r, clock }: { r: Root; clock: { w0: number; w1: number } | null }) {
  const st = stateOf(r);
  const d = tsDate(r.latest?.createdAt);
  const line = previewLine(r.latest);
  return (
    <button className={`pj st-${st.k}`} onClick={() => goThread(r.key)} title={rowName(r)}>
      <span className="pj-t">
        <i className="lamp" />
        <span className="nm">
          {rowName(r)}
          {r.worktree ? <WorktreeChip name={r.worktree} /> : null}
        </span>
        <b className="stw">{rowWord(r)}</b>
        <span className="ll">
          {d ? <time className="pj-at">{hhmm(d)}</time> : null}
          {line || "No output yet"}
        </span>
      </span>
      {clock ? <Clock r={r} w0={clock.w0} w1={clock.w1} /> : null}
    </button>
  );
}

export function ProjectView({ phone }: { phone: boolean }) {
  const p = projectNode(S.proj);
  const rs = orderedRoots(S.proj);
  const [v, setV] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  if (!p) {
    return (
      <main className="pane pv">
        <header className="pv-h">
          {phone ? <button className="back" onClick={toNav} aria-label="Back to the tree">‹</button> : null}
          <div className="pv-k">Project</div>
          <h1>{S.loaded ? "Pick a project" : "Loading…"}</h1>
        </header>
      </main>
    );
  }
  const n = rs.filter(needs).length;
  const w = rs.filter((r) => stateOf(r).k === "working").length;
  const rest = rs.length - n - w;
  const parts = [n ? `${n} ${n === 1 ? "needs" : "need"} you` : "", w ? `${w} working` : "", rest ? `${rest} at rest` : ""]
    .filter(Boolean)
    .join(", ");
  const { dir, name } = p;
  const now = Date.now();
  const w0 = Math.floor(now / H) * H - 6 * H;
  const clock = phone ? null : { w0, w1: w0 + 9 * H };
  const vk = "v:" + dir;
  const cap = capped(rs, vk, CAP.view, (r) => needs(r) || stateOf(r).k === "working");
  const nowPct = clock ? ((now - clock.w0) / (clock.w1 - clock.w0)) * 100 : 0;
  const hours = clock ? Array.from({ length: 10 }, (_, i) => w0 + i * H) : [];

  const start = async () => {
    const text = v.trim();
    if ((!text && !files.length) || busy) return;
    setBusy(true);
    setErr(null);
    try {
      const res = await sessions.createSession({ workDir: dir });
      const key = String(res.sessionId);
      await loadAll();
      setV("");
      setFiles([]);
      openThread(key);
      void sendLocal(key, res.sessionId, text, 0n, files);
    } catch (e) {
      setErr(handleApiError(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className={"pane pv " + (p.temp ? "k-temp" : "k-perm")} aria-label={`Project ${name}`}>
      <header className="pv-h">
        {phone ? <button className="back" onClick={toNav} aria-label="Back to the tree">‹</button> : null}
        <div className="pv-k">{p.temp ? "Temporary project" : "Project"}</div>
        <h1>{name}</h1>
        <div className="pv-m">
          <code>{dir}</code>
          <span className="pv-a">{parts || "nothing here yet"}</span>
        </div>
      </header>
      <div className={"pv-b " + HOLD} {...hold}>
        <div
          className={`wf${clock ? "" : " no-clock"}`}
          style={clock ? ({ "--now": nowPct + "%", "--nowf": (nowPct / 100).toFixed(4) } as React.CSSProperties) : undefined}
        >
          {clock ? (
            <div className="pj ax-r">
              <span className="pj-t">
                <span className="ll">
                  {rs.length} session{rs.length === 1 ? "" : "s"}, last output
                </span>
              </span>
              <span className="trk ax" aria-hidden="true">
                {hours.map((h) => (
                  <i key={h} style={{ left: ((h - w0) / (9 * H)) * 100 + "%" }}>
                    {pad(new Date(h).getHours())}
                  </i>
                ))}
                <b className="now">{hhmm(new Date(now))}</b>
              </span>
            </div>
          ) : null}
          {cap.shown.map((r) => (
            <PRow key={r.key} r={r} clock={clock} />
          ))}
          {cap.rest > 0 ? (
            <button className="more-l pv-more" title={`${cap.rest} more sessions`} onClick={() => showMore(vk, CAP.view, STEP.view)}>
              Show {Math.min(cap.rest, STEP.view)} more
            </button>
          ) : null}
          {rs.length === 0 ? <p className="none">No live sessions in this project.</p> : null}
        </div>
      </div>
      <form
        className="cp"
        onSubmit={(e) => {
          e.preventDefault();
          void start();
        }}
      >
        {err ? <p className="cp-err">{err}</p> : null}
        <FileField files={files} onChange={setFiles} disabled={busy}>
          {(pick) => (
            <div className="cp-box">
              <span className="to">
                <span>In</span>
                <b>{name}</b>
              </span>
              <textarea
                rows={1}
                value={v}
                placeholder="Start a session here…"
                aria-label="First message of a new session"
                onChange={(e) => setV(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    void start();
                  }
                }}
              />
              {pick}
              <button className="send" type="submit" disabled={(!v.trim() && !files.length) || busy}>
                {busy ? "Starting…" : "Start"}
              </button>
            </div>
          )}
        </FileField>
      </form>
    </main>
  );
}
