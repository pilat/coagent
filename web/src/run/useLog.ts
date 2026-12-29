import { Code, ConnectError } from "@connectrpc/connect";
import { useCallback, useEffect, useRef, useState } from "react";
import { OutputKind, RuntimeState, SessionEventType, ToolCallState, type OutputRow, type SessionInput } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, isAbort, output, sessions } from "../lib/client";
import { S, tsDate } from "../lib/store";

export type Log = {
  rows: OutputRow[];
  /** What the root received, oldest first; inbox ids, unrelated to row ids. */
  inputs: SessionInput[];
  loading: boolean;
  /** Rows or inputs exist before the first ones held. */
  earlier: boolean;
  loadingEarlier: boolean;
  /** First row ids of the pages loaded later than the one above them. */
  breaks: ReadonlySet<bigint>;
  /** Nothing older than this (ms) is drawn: one of the two lists is not loaded that far back yet. */
  floor: number;
  ended: boolean;
  error: string | null;
  next: bigint;
};

const PAGE = 100;
// Input pages read per "Earlier" to reach back as far as the output page; the rest waits for the next press.
const INPUT_PAGES = 4;
const FIRST_DELAY = 1000;
const LONGEST_DELAY = 15000;

const isPassing = (e: unknown) => [Code.Unavailable, Code.Unknown, Code.Internal].includes(ConnectError.from(e).code);

const inAt = (x: SessionInput) => tsDate(x.receivedAt)?.getTime() ?? 0;
const rowAt = (x: OutputRow) => tsDate(x.createdAt)?.getTime() ?? 0;

/** Merges a page into the held inputs by id: a re-read replaces states, new ids are added, order is kept. */
function mergeInputs(held: SessionInput[], page: SessionInput[]): SessionInput[] {
  const m = new Map(held.map((x) => [x.id, x]));
  page.forEach((x) => m.set(x.id, x));
  return [...m.values()].sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
}

/** The output log and the root's inputs from their end: newest pages, the live tail, earlier pages on demand. */
export function useLog(rootId: bigint): Log & { runtime?: RuntimeState; loadEarlier: () => void; retry: () => void } {
  const [log, setLog] = useState<Log>({
    rows: [],
    inputs: [],
    loading: true,
    earlier: false,
    loadingEarlier: false,
    breaks: new Set(),
    floor: -Infinity,
    ended: false,
    error: null,
    next: 0n,
  });
  const [runtime, setRuntime] = useState<RuntimeState>();
  const first = useRef(0n);
  const busy = useRef(false);
  const ac = useRef<AbortController | null>(null);
  const wake = useRef(() => {});
  // Storing a result raises no hint, so later output rows trigger reads of these steps.
  const pending = useRef(new Map<bigint, OutputRow>());
  // Paging cursors of both lists; `*At` is the oldest time held, -Infinity once the list is held from its start.
  const cur = useRef({ outMore: false, outAt: -Infinity, inFirst: 0n, inMore: false, inAt: -Infinity });

  const floorNow = () => Math.max(cur.current.outAt, cur.current.inAt);
  const holdPending = (rows: OutputRow[]) => {
    for (const row of rows) {
      if (row.toolCalls.some((call) => call.state === ToolCallState.PENDING)) pending.current.set(row.id, row);
    }
  };

  /** Reads input pages backwards until they reach `to` (ms) or `pages` run out; returns them oldest first. */
  const readInputsBack = async (to: number, pages: number, signal: AbortSignal): Promise<SessionInput[]> => {
    const c = cur.current;
    let got: SessionInput[] = [];
    for (let i = 0; i < pages && c.inMore && c.inAt > to; i++) {
      const res = await sessions.listInputs({ sessionId: rootId, limit: PAGE, beforeId: c.inFirst }, { signal });
      got = [...res.inputs, ...got];
      if (res.inputs.length) {
        c.inFirst = res.inputs[0].id;
        c.inAt = inAt(res.inputs[0]);
      }
      c.inMore = res.hasMore && res.inputs.length > 0;
      if (!c.inMore) c.inAt = -Infinity;
    }
    return got;
  };

  useEffect(() => {
    const abort = new AbortController();
    ac.current = abort;
    first.current = 0n;
    busy.current = false;
    cur.current = { outMore: false, outAt: -Infinity, inFirst: 0n, inMore: false, inAt: -Infinity };
    let after = 0n;
    pending.current.clear();
    // The model goes on only after every call has a result; later work settles the read obligation.
    const rereadStep = async (row: OutputRow, newest: OutputRow) => {
      try {
        const page = await output.listOutput({ sessionId: row.sessionId, afterId: row.id - 1n, limit: 1 }, { signal: abort.signal });
        const fresh = page.rows[0];
        if (!fresh || fresh.id !== row.id || !pending.current.has(row.id)) return;
        setLog((l) => ({ ...l, rows: l.rows.map((r) => r.id === row.id ? fresh : r) }));
        const advanced = newest.sessionId !== row.sessionId || newest.kind === OutputKind.STEP || newest.kind === OutputKind.ANSWER;
        if (advanced || !fresh.toolCalls.some((c) => c.state === ToolCallState.PENDING)) pending.current.delete(row.id);
      } catch (e) {
        if (!isAbort(e)) handleApiError(e);
      }
    };
    const add = (rs: OutputRow[]) => {
      const fresh = rs.filter((r) => r.sessionId === rootId && r.id > after);
      if (!fresh.length) return;
      if (!first.current) first.current = fresh[0].id;
      const newest = fresh[fresh.length - 1];
      after = newest.id;
      holdPending(fresh);
      setLog((l) => ({ ...l, rows: [...l.rows, ...fresh] }));
      pending.current.forEach((row) => {
        if (row.id < newest.id) void rereadStep(row, newest);
      });
    };

    const readNewestInputs = () => sessions.listInputs({ sessionId: rootId, limit: PAGE }, { signal: abort.signal });

    // The newest input page again, on the root's hints: new inputs and changed states.
    let reading = false;
    let again = false;
    let inputsFinal = false;
    const rereadInputs = async () => {
      if (inputsFinal) return;
      if (reading) {
        again = true;
        return;
      }
      reading = true;
      try {
        do {
          again = false;
          const res = await readNewestInputs();
          if (inputsFinal || abort.signal.aborted) return;
          setLog((l) => ({ ...l, inputs: mergeInputs(l.inputs, res.inputs) }));
        } while (again && !abort.signal.aborted);
      } catch (e) {
        if (!isAbort(e)) handleApiError(e);
      } finally {
        reading = false;
      }
    };
    const replaceRun = async (replacement: OutputRow) => {
      const next = replacement.sessionId;
      pending.current.forEach((row) => void rereadStep(row, replacement));
      const final = await readNewestInputs();
      if (abort.signal.aborted) return;
      inputsFinal = true;
      setLog((l) => ({ ...l, inputs: mergeInputs(l.inputs, final.inputs), next, ended: true }));
      setRuntime(undefined);
    };
    let timer = 0;
    const onHint = (type: SessionEventType) => {
      if (type === SessionEventType.HEARTBEAT || timer) return;
      timer = window.setTimeout(() => {
        timer = 0;
        void rereadInputs();
      }, 250);
    };
    const key = String(rootId);
    const set = S.hint.get(key) ?? new Set();
    set.add(onHint);
    S.hint.set(key, set);

    const readNewest = async () => {
      const [out, ins] = await Promise.all([
        output.listOutput({ sessionId: rootId, newest: true, limit: PAGE }, { signal: abort.signal }),
        readNewestInputs(),
      ]);
      const c = cur.current;
      c.outMore = out.hasMore;
      c.outAt = out.hasMore && out.rows.length ? rowAt(out.rows[0]) : -Infinity;
      c.inMore = ins.hasMore && ins.inputs.length > 0;
      c.inFirst = ins.inputs[0]?.id ?? 0n;
      c.inAt = c.inMore ? inAt(ins.inputs[0]) : -Infinity;
      const older = await readInputsBack(c.outAt, INPUT_PAGES - 1, abort.signal);
      add(out.rows);
      setLog((l) => ({
        ...l,
        inputs: mergeInputs(l.inputs, [...older, ...ins.inputs]),
        loading: false,
        earlier: c.outMore || c.inMore,
        floor: floorNow(),
        error: null,
      }));
    };
    const pause = (ms: number) =>
      new Promise<void>((resolve) => {
        wake.current = resolve;
        setTimeout(resolve, ms);
      });
    /** Tries until the first pages are read; false when the daemon refused, and then nothing reads this address. */
    const open = async (): Promise<boolean> => {
      for (let delay = FIRST_DELAY; ; delay = Math.min(delay * 2, LONGEST_DELAY)) {
        try {
          await readNewest();
          return true;
        } catch (e) {
          if (isAbort(e) || abort.signal.aborted) return false;
          const reason = handleApiError(e);
          if (!isPassing(e)) {
            setLog((l) => ({ ...l, loading: false, error: reason }));
            set.delete(onHint);
            window.clearTimeout(timer);
            abort.abort();
            return false;
          }
          setLog((l) => ({ ...l, error: `Cannot load the conversation: ${reason}. Trying again…` }));
        }
        await pause(delay);
      }
    };

    void (async () => {
      if (!(await open())) return;
      // The tail follows /clear, but a page holds only the run in its address.
      let delay = FIRST_DELAY;
      let firstTry = true;
      while (!abort.signal.aborted) {
        try {
          for await (const ev of output.tailOutput({ sessionId: rootId, afterId: after }, { signal: abort.signal })) {
            firstTry = false;
            delay = FIRST_DELAY;
            if (ev.event.case === "output") {
              if (ev.event.value.sessionId !== rootId) {
                await replaceRun(ev.event.value);
                return;
              }
              add([ev.event.value]);
            } else if (ev.event.case === "state") setRuntime(ev.event.value.state);
          }
          setLog((l) => ({ ...l, ended: true }));
          setRuntime(undefined);
          return;
        } catch (e) {
          if (isAbort(e) || abort.signal.aborted) return;
          if (ConnectError.from(e).code === Code.Unauthenticated || (firstTry && !isPassing(e))) {
            setLog((l) => ({ ...l, error: handleApiError(e) }));
            return;
          }
        }
        await new Promise((r) => setTimeout(r, delay));
        delay = Math.min(delay * 2, LONGEST_DELAY);
      }
    })();
    return () => {
      abort.abort();
      set.delete(onHint);
      window.clearTimeout(timer);
    };
  }, [rootId]);

  const loadEarlier = useCallback(() => {
    const signal = ac.current?.signal;
    if (busy.current || !signal) return;
    busy.current = true;
    setLog((l) => ({ ...l, loadingEarlier: true, error: null }));
    void (async () => {
      try {
        const c = cur.current;
        let older: OutputRow[] = [];
        if (c.outMore && first.current) {
          const res = await output.listOutput({ sessionId: rootId, beforeId: first.current, limit: PAGE }, { signal });
          older = res.rows.filter((r) => r.id < first.current);
          holdPending(older);
          c.outMore = res.hasMore && older.length > 0;
          c.outAt = c.outMore ? rowAt(older[0]) : -Infinity;
        }
        // With the output exhausted, one more input page; otherwise inputs catch up to the output page.
        const ins = await readInputsBack(c.outMore ? c.outAt : c.inAt - 1, c.outMore ? INPUT_PAGES : 1, signal);
        const was = first.current;
        if (older.length) first.current = older[0].id;
        setLog((l) => ({
          ...l,
          rows: [...older, ...l.rows],
          inputs: mergeInputs(l.inputs, ins),
          breaks: older.length ? new Set(l.breaks).add(was) : l.breaks,
          earlier: c.outMore || c.inMore,
          floor: floorNow(),
          loadingEarlier: false,
        }));
      } catch (e) {
        if (isAbort(e)) return;
        setLog((l) => ({ ...l, loadingEarlier: false, error: handleApiError(e) }));
      } finally {
        busy.current = false;
      }
    })();
  }, [rootId]);

  const retry = useCallback(() => wake.current(), []);

  return { ...log, runtime, loadEarlier, retry };
}
