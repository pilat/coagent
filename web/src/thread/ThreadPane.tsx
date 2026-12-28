import { useEffect, useMemo, useRef, useState } from "react";
import { InputSender, RuntimeState, type SessionDetails } from "../gen/coagent/v1/coagent_pb";
import { matchLocal, settleLocal } from "../lib/send";
import { S, displayTitle, emit, localMsgs, markSeen, seenOf, stateOf, type Root } from "../lib/store";
import { useSubagents } from "../Subagents";
import { AskBar, Head, type Ask } from "./Head";
import { buildItems, isStep } from "./items";
import { Timeline } from "./Timeline";
import { useLog } from "./useLog";
import { Composer } from "./Composer";
import { StatusColumn, useStatus, type StatusPlace } from "./Status";

function fallbackRoot(key: string, stored?: SessionDetails): Root {
  return {
    id: BigInt(key),
    key,
    name: "",
    project: stored?.projectName ?? "",
    projectDir: stored?.workDir ?? "",
    title: stored?.title ?? "",
    scheduled: false,
    workDir: stored?.workDir ?? "",
    model: stored?.model ?? "",
    effort: stored?.effort ?? "",
    status: "",
    over: true,
    orch: false,
    temp: false,
    at: 0,
    state: RuntimeState.UNSPECIFIED,
    ctx: 0,
    win: 0,
    ask: InputSender.UNSPECIFIED,
    askFrom: 0n,
  };
}

export function ThreadPane({ phone, place, stored }: { phone: boolean; place: StatusPlace; stored?: SessionDetails }) {
  const key = S.open;
  const r = S.roots.get(key) ?? fallbackRoot(key, stored);
  const log = useLog(r.id);
  // Status and commands start the project's box, so an ended run asks for neither. After /clear the log follows the replacement.
  const live = S.roots.has(String(log.sid));
  // Read mark as it was on opening, when the root had replies since; it stays put while the thread is open.
  const [unreadAfter] = useState(() => {
    const seen = seenOf(key);
    return seen != null && (r.latest?.id ?? 0n) > seen ? seen : null;
  });
  // The open thread's tail is the freshest runtime signal; the tree reads it from the root.
  useEffect(() => {
    const root = S.roots.get(key);
    if (!root) return;
    root.runtime = log.runtime;
    emit();
    return () => {
      root.runtime = undefined;
    };
  }, [key, log.runtime]);
  const st = log.ended ? { k: "quiet" as const, word: "Ended" } : stateOf(r);
  useSubagents(key, r.id, st.k === "working");
  useStatus(key, log.sid, st.k === "working", live);
  const mine = localMsgs(key);
  const mineSig = mine.map((m) => m.ikey + m.status).join();
  const matched = useMemo(() => matchLocal(log.inputs, mine), [log.inputs, mineSig]);
  useEffect(() => settleLocal(key, matched), [key, matched]);
  // A sent copy older than the loaded window waits for "Earlier" to bring its daemon input.
  const shownMine = mine.filter((m) => !matched.has(m.ikey) && (m.status !== "sent" || m.at >= log.floor));
  const shownSig = shownMine.map((m) => m.ikey).join();
  const list = useMemo(
    () => buildItems(log.rows, log.inputs, shownMine, log.breaks, log.floor, unreadAfter),
    [log.rows, log.inputs, shownSig, log.breaks, log.floor, unreadAfter],
  );
  const newest = log.rows.length ? log.rows[log.rows.length - 1].id : 0n;
  const last = log.rows.findLast((x) => !isStep(x)) ?? log.rows[log.rows.length - 1];
  const [ask, setAsk] = useState<Ask>(null);
  const [up, setUp] = useState(false);
  const statusScroll = useRef(0);
  // What this browser has read: the newest row, once the reader is at the end.
  useEffect(() => {
    const listed = r.latest?.id ?? 0n;
    if (newest > 0n && !up) markSeen(key, listed > newest ? listed : newest);
  }, [newest, up, key, r.latest?.id]);

  return (
    <>
      <main className={`pane st-${st.k}`} aria-label={displayTitle(r)}>
        <Head r={r} st={st} phone={phone} place={place} compact={up} onAsk={setAsk} />
        <AskBar ask={ask} r={r} close={() => setAsk(null)} />
        <Timeline
          list={list}
          rootKey={key}
          sid={log.sid}
          st={st}
          ended={log.ended}
          loading={log.loading}
          earlier={log.earlier}
          loadingEarlier={log.loadingEarlier}
          onEarlier={log.loadEarlier}
          error={log.error}
          last={last}
          phone={phone}
          onUp={setUp}
        />
        <Composer r={r} sid={log.sid} newest={newest} live={live} disabled={log.ended} />
      </main>
      {place === "column" ? <StatusColumn r={r} scrollTop={statusScroll} /> : null}
    </>
  );
}
