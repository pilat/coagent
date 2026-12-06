import { useEffect } from "react";
import { InputSender, SessionEventType } from "./gen/coagent/v1/coagent_pb";
import { HOLD, ago, capped, goThread, hold, openStart, recentRoots, rowName, rowWord, showMore } from "./lib/navstate";
import { S, mono, needs, previewLine, rootLabel, stateOf, toNav, tsDate, type Root } from "./lib/store";
import { ageOf } from "./Nav";
import { loadStatus, statusOf, statusReadAt } from "./thread/Status";

/* Home, behind the logo: what wants the operator across every project, what works, and where he was. */

const NEEDS = { cap: 8, step: 20 };
const EARLIER = { desk: 5, phone: 3 };
/** GetSessionStatus feeds at most this many working rows, each at most once per gap. */
const READS = { roots: 6, gap: 10_000 };

const working = (r: Root) => stateOf(r).k === "working";
const rose = (r: Root) => (stateOf(r).k === "blocked" ? 1 : 0);
const placeOf = (r: Root) => (r.orch ? "coordinator" : r.temp ? "temporary" : r.project);

/** Reads the status of the given roots on entry and on their ACTIVITY hints, while Home is mounted and the tab visible. */
function useWorkingStatus(keys: string[]) {
  const sig = keys.join();
  useEffect(() => {
    if (!sig) return;
    const ks = sig.split(",");
    const timers = new Map<string, number>();
    const since = (k: string) => Date.now() - statusReadAt(k);
    const load = (k: string) => {
      if (!document.hidden) void loadStatus(k, BigInt(k));
    };
    const enter = () =>
      ks.forEach((k) => {
        if (since(k) >= READS.gap) load(k);
      });
    const offs = ks.map((k) => {
      const onHint = (type: SessionEventType) => {
        if (type !== SessionEventType.ACTIVITY || document.hidden || timers.has(k)) return;
        const t = window.setTimeout(() => {
          timers.delete(k);
          load(k);
        }, Math.max(0, READS.gap - since(k)));
        timers.set(k, t);
      };
      const set = S.hint.get(k) ?? new Set();
      set.add(onHint);
      S.hint.set(k, set);
      return () => set.delete(onHint);
    });
    enter();
    document.addEventListener("visibilitychange", enter);
    return () => {
      offs.forEach((off) => off());
      timers.forEach((t) => window.clearTimeout(t));
      document.removeEventListener("visibilitychange", enter);
    };
  }, [sig]);
}

/** The state word with its age: since the newest output for an answer or an error, since the episode began for work. */
function wordOf(r: Root, started?: Date | null): string {
  const st = stateOf(r);
  if (st.k === "working") {
    const e = started ? ago(started.getTime()) : "now";
    return e === "now" ? st.word : `${st.word} ${e}`;
  }
  const at = tsDate(r.latest?.createdAt);
  return at && (st.word === "Replied" || st.word === "Error") ? `${st.word} ${ago(at.getTime())}` : rowWord(r);
}

function HRow({ r, word, where, fig }: { r: Root; word: string; where: string; fig?: string }) {
  return (
    <button className={`pj st-${stateOf(r).k}`} data-age={ageOf(r)} title={rowName(r)} onClick={() => goThread(r.key, "", "home")}>
      <span className="pj-t">
        {r.orch ? <i className="hub">{mono(r)}</i> : <i className="lamp" />}
        <span className="nm">{rowName(r)}</span>
        <b className="stw">
          {fig ? <em className="hm-f">{fig}</em> : null}
          {word}
        </b>
        <span className="ll">
          <span className="hm-w">{where} · </span>
          {previewLine(r.latest) || "No output yet"}
        </span>
      </span>
    </button>
  );
}

function Block({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className={"sec " + HOLD} {...hold}>
      <h3>{title}</h3>
      <div className="wf no-clock">{children}</div>
    </section>
  );
}

export function Home({ phone }: { phone: boolean }) {
  const all = S.loaded ? recentRoots(S.roots.size) : [];
  const busy = all.filter(working);
  const want = all.filter((r) => needs(r) && !working(r)).sort((a, b) => rose(b) - rose(a));
  const earlier = all.filter((r) => !needs(r) && !working(r)).slice(0, phone ? EARLIER.phone : EARLIER.desk);
  useWorkingStatus(busy.slice(0, READS.roots).map((r) => r.key));
  const cap = capped(want, "h:needs", NEEDS.cap, (r) => rose(r) === 1);
  const stale = S.models.filter((m) => m.catalogStale);
  const n = want.length;
  const head = !S.loaded
    ? "Loading…"
    : !all.length
      ? "Nothing here yet"
      : n
        ? `${n} ${n === 1 ? "needs" : "need"} you`
        : busy.length
          ? `${busy.length} working`
          : "All quiet";
  return (
    <main className="pane pv hm" aria-label="Home">
      <header className="pv-h">
        {phone ? (
          <button className="back" onClick={toNav} aria-label="Back to the tree">
            ‹
          </button>
        ) : null}
        <div className="pv-k">Home</div>
        <h1>{head}</h1>
        {S.loaded && !all.length ? (
          <button className="btn pri hm-new" onClick={() => openStart()}>
            New task
          </button>
        ) : null}
      </header>
      <div className="pv-b">
        <div className="hm-b">
          {!S.loaded && S.error ? <p className="none">{S.error}</p> : null}
          {cap.shown.length ? (
            <Block title="Needs you">
              {cap.shown.map((r) => (
                <HRow key={r.key} r={r} word={wordOf(r)} where={placeOf(r)} />
              ))}
              {cap.rest > 0 ? (
                <button className="more-l pv-more" title={`${cap.rest} more sessions`} onClick={() => showMore("h:needs", NEEDS.cap, NEEDS.step)}>
                  Show {Math.min(cap.rest, NEEDS.step)} more
                </button>
              ) : null}
            </Block>
          ) : null}
          {busy.length ? (
            <Block title="Working">
              {busy.map((r, i) => {
                const res = i < READS.roots ? statusOf(r.key) : null;
                const subs = phone ? 0 : (res?.subagentsActive ?? 0);
                return (
                  <HRow
                    key={r.key}
                    r={r}
                    word={wordOf(r, tsDate(res?.episodeStartedAt))}
                    where={placeOf(r)}
                    fig={subs ? `${subs} subagent${subs === 1 ? "" : "s"}` : ""}
                  />
                );
              })}
            </Block>
          ) : null}
          {earlier.length ? (
            <Block title="Earlier">
              {earlier.map((r) => (
                <HRow
                  key={r.key}
                  r={r}
                  word={wordOf(r)}
                  where={placeOf(r) + (r.ask === InputSender.SESSION ? ", for " + rootLabel(r.askFrom, "a coordinator") : "")}
                />
              ))}
            </Block>
          ) : null}
          {stale.length ? (
            <p className="hm-m">
              <b>{stale.length}</b> stale model{stale.length === 1 ? "" : "s"}:{" "}
              <span>{stale.map((m) => m.displayName || m.name || m.id).join(", ")}</span>
            </p>
          ) : null}
        </div>
      </div>
    </main>
  );
}
