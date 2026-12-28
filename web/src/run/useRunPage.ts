import { useEffect, useMemo, useRef, useState } from "react";
import { go } from "../lib/route";
import { matchLocal, settleLocal } from "../lib/send";
import { S, emit, localMsgs, markSeen, seenOf } from "../lib/store";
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
    const waiting = sent.filter((m) => !matched.has(m.ikey) && (m.status !== "sent" || m.at >= log.floor));
    return buildItems(log.rows, log.inputs, waiting, log.breaks, log.floor, unreadAfter);
  }, [log.rows, log.inputs, matched, log.breaks, log.floor, unreadAfter]);
}

/** The opening read mark stays fixed while reaching the end advances the stored one. */
export function useReadMark(id: string, newest: bigint, atEnd: boolean) {
  const listed = S.roots.get(id)?.latest?.id ?? 0n;
  const [unreadAfter] = useState(() => {
    const seen = seenOf(id);
    return seen != null && (listed > seen || newest > seen) ? seen : null;
  });
  useEffect(() => {
    if (newest && atEnd) markSeen(id, listed > newest ? listed : newest);
  }, [id, newest, atEnd, listed]);
  return unreadAfter;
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

/** Carry even a historical run's unsent work, but only a page that saw it live follows the replacement. */
export function useReplacement(id: string, next: bigint, live: boolean) {
  const seenLive = useRef(false);
  const carried = useRef(false);
  seenLive.current ||= live;
  const sent = JSON.stringify(localMsgs(id));
  useEffect(() => {
    if (!next || carried.current || localMsgs(id).some((message) => message.status === "sending")) return;
    if (!carryUnsent(id, String(next))) return;
    carried.current = true;
    if (seenLive.current) go({ page: "run", id: String(next), pane: null });
  }, [id, next, sent]);
}
