import { useEffect, useMemo, useRef } from "react";
import { go } from "../lib/route";
import { matchLocal, settleLocal } from "../lib/send";
import { markSeen, seenOf } from "../lib/readMarks";
import { S, emit, localMsgs } from "../lib/store";
import { carryUnsent } from "./Composer";
import { buildItems } from "./items";
import type { Log, useLog } from "./useLog";

/** Local sends stay until the daemon's own inputs confirm them. */
export function useItems(id: string, log: Log, unreadAfter: bigint | null) {
  const sent = localMsgs(id);
  const sentKey = JSON.stringify(sent);
  const matched = useMemo(() => matchLocal(log.inputs, sent), [log.inputs, sentKey]);
  useEffect(() => settleLocal(id, matched), [id, matched]);
  return useMemo(() => {
    // Failed and pending sends stay visible; confirmed local copies below the paging floor would fill a history gap.
    const waiting = sent.filter((m) => !matched.has(m.ikey) && (m.status !== "sent" || m.at >= log.floor));
    return buildItems(log.rows, log.inputs, waiting, log.breaks, log.floor, unreadAfter);
  }, [log.rows, log.inputs, matched, log.breaks, log.floor, unreadAfter]);
}

/** The opening read mark stays fixed while reaching the end advances the stored one. */
export function useReadMark(id: string, newest: bigint, atEnd: boolean, loading: boolean, showIntro = false) {
  const listed = S.roots.get(id)?.latest?.id ?? 0n;
  const readThrough = showIntro || newest >= listed ? newest : listed;
  const opening = useRef({
    seen: seenOf(id),
    newest: S.roots.get(id)?.latest?.id,
    unreadAfter: undefined as bigint | null | undefined,
  }).current;
  if (opening.unreadAfter === undefined && (opening.newest !== undefined || !loading)) {
    const first = opening.newest ?? newest;
    opening.unreadAfter = opening.seen !== null && first > opening.seen ? opening.seen : null;
  }
  useEffect(() => {
    if (loading || !newest || (!showIntro && !atEnd) || readThrough <= (seenOf(id) ?? 0n)) return;
    markSeen(id, readThrough);
    emit();
  }, [id, newest, atEnd, readThrough, loading, showIntro]);
  if (opening.unreadAfter === undefined) return opening.seen;
  return opening.unreadAfter;
}

/** The list uses the addressed run's stream while that page is open. */
export function useRuntime(id: string, runtime: ReturnType<typeof useLog>["runtime"]) {
  const listed = S.roots.has(id);
  useEffect(() => {
    const root = S.roots.get(id);
    if (!root) return;
    root.runtime = runtime;
    emit();
    return () => {
      const last = S.roots.get(id);
      if (last) last.runtime = undefined;
    };
  }, [id, runtime, listed]);
}

const openSession = (id: string) => go({ page: "session", id, pane: null });

/** Carry even a historical run's unsent work, but only a page that saw it live follows the replacement. */
export function useReplacement(id: string, next: bigint, live: boolean, follow = openSession) {
  const seenLive = useRef(false);
  const carried = useRef(false);
  seenLive.current ||= live;
  const sent = JSON.stringify(localMsgs(id));
  useEffect(() => {
    if (!next || carried.current) return;
    if (!carryUnsent(id, String(next))) return;
    carried.current = true;
    if (seenLive.current) follow(String(next));
  }, [id, next, sent]);
}
