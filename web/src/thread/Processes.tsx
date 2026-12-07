import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  type BackgroundProcess,
  type GetBackgroundProcessOutputResponse,
  type GetSessionStatusResponse,
  type ListBackgroundProcessesResponse,
} from "../gen/coagent/v1/coagent_pb";
import { handleApiError, isAbort, isRefusal, sessions } from "../lib/client";
import { S, closeHelper, displayTitle, emit, openProcess, tsDate, useSlice } from "../lib/store";

const PROCESSES = new Map<string, ListBackgroundProcessesResponse>();
const reading = new Set<string>();
const unfolded = new Set<string>();
const GAP = 4000;

export async function loadProcesses(rootKey: string, rootId: bigint, running: BackgroundProcess[] = []) {
  if (reading.has(rootKey)) return;
  reading.add(rootKey);
  try {
    const newest = await sessions.listBackgroundProcesses({ sessionId: rootId, limit: 100 });
    let page = newest;
    const processes = [...newest.processes];
    while (page.hasMore && running.some((p) => p.id < page.processes[0].id)) {
      page = await sessions.listBackgroundProcesses({ sessionId: rootId, limit: 100, beforeId: page.processes[0].id });
      processes.unshift(...page.processes.filter((p) => p.state === "running"));
    }
    PROCESSES.set(rootKey, { ...newest, processes });
  } catch (e) {
    handleApiError(e);
  } finally {
    reading.delete(rootKey);
    emit();
  }
}

function age(ms: number): string {
  if (ms < 60000) return `${Math.max(0, Math.floor(ms / 1000))} s`;
  const m = Math.max(0, Math.round(ms / 60000));
  if (m < 60) return `${m} m`;
  return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, "0")} m`;
}

const STATE: Record<string, { lamp: string; word: string }> = {
  running: { lamp: "hs-run", word: "running" },
  completed: { lamp: "hs-done", word: "done" },
  failed: { lamp: "hs-fail", word: "failed" },
  timed_out: { lamp: "hs-fail", word: "timed out" },
  output_limit_exceeded: { lamp: "hs-fail", word: "output limit exceeded" },
  output_drain_timeout: { lamp: "hs-fail", word: "output drain timeout" },
  cancelled: { lamp: "hs-done", word: "cancelled" },
  interrupted: { lamp: "hs-fail", word: "interrupted" },
};
const cls = (p: BackgroundProcess) => STATE[p.state]?.lamp ?? "hs-done";
const name = (p: BackgroundProcess) => p.toolCall?.argument || p.id;
const word = (p: BackgroundProcess) => p.state === "failed" && p.exitCode !== undefined ? `exit ${p.exitCode}` : STATE[p.state]?.word ?? p.state;
function duration(p: BackgroundProcess) {
  const at = tsDate(p.startedAt);
  return at ? age((tsDate(p.endedAt)?.getTime() ?? Date.now()) - at.getTime()) : "";
}

export function BackgroundSection({ rootKey, rootId, status }: { rootKey: string; rootId: bigint; status?: GetSessionStatusResponse | null }) {
  const got = useSlice(() => PROCESSES.get(rootKey));
  const all = useSlice(() => unfolded.has(rootKey));
  const selected = useSlice(() => S.process);
  const bg = [...(got?.processes ?? [])].reverse();
  const running = bg.filter((p) => p.state === "running");
  const ended = bg.filter((p) => p.state !== "running");
  useEffect(() => {
    void loadProcesses(rootKey, rootId, status?.backgroundProcesses);
  }, [rootKey, rootId, status]);
  if (!bg.length) return null;
  return (
    <div className="stt-s">
      <h3>
        Background processes {running.length ? <em>{running.length} running</em> : null}
      </h3>
      <ul className="stt-bgl">
        {[...running, ...(all ? ended : ended.slice(0, 4))].map((p) => {
          const by = p.ownerSessionId && p.ownerSessionId !== rootId ? `subagent #${p.ownerSessionId}` : "this session";
          return (
            <li key={p.id}>
              <button
                type="button"
                className={`${cls(p)}${selected === p.id ? " on" : ""}`}
                onClick={() => openProcess(p.id)}
                title={`${name(p)}, ${p.id}, ${p.state}, started by ${by}`}
              >
                <i className="lamp" />
                <code>{name(p)}</code>
                <em>{p.state === "running" ? duration(p) : word(p)}</em>
              </button>
            </li>
          );
        })}
      </ul>
      {ended.length > 4 || got?.hasMore ? (
        <button className="sa-all" type="button" onClick={() => {
          all ? unfolded.delete(rootKey) : unfolded.add(rootKey);
          emit();
        }}>
          {all ? "Show fewer" : got?.hasMore ? "Show the 100 newest" : `Show all ${bg.length}`}
        </button>
      ) : null}
      {all && got?.hasMore ? <p className="stt-n">Only the 100 newest are listed.</p> : null}
    </div>
  );
}

export function plainText(output: Uint8Array, omitted: bigint): string {
  const lines = new TextDecoder().decode(output)
    .replace(/\u001b\[[0-9;]*m/g, "")
    .split("\n")
    .map((line) => line.replace(/\r+$/, ""));
  const firstWhole = lines[0].includes("\r");
  const shown = lines.map((line) => line.slice(line.lastIndexOf("\r") + 1));
  if (omitted > 0n && !firstWhole && shown.slice(1).some((line) => line.length > 0)) shown.shift();
  return shown.join("\n");
}

function outputSize(bytes: bigint): string {
  const n = Number(bytes);
  if (n >= 1024 ** 3) return `${(n / 1024 ** 3).toFixed(1)} GB`;
  if (n >= 1024 ** 2) return `${(n / 1024 ** 2).toFixed(1)} MB`;
  if (n >= 1024) return `${Math.round(n / 1024)} KB`;
  return `${n} bytes`;
}

export function ProcessPane({ phone }: { phone: boolean }) {
  const root = S.roots.get(S.open);
  const rootId = BigInt(S.open);
  const id = S.process;
  const [data, setData] = useState<GetBackgroundProcessOutputResponse | null>(null);
  const [error, setError] = useState("");
  const body = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  useEffect(() => {
    let dead = false;
    let timer = 0;
    const abort = new AbortController();
    const load = async () => {
      try {
        const got = await sessions.getBackgroundProcessOutput(
          { sessionId: rootId, processId: id, maxBytes: 128 * 1024 },
          { signal: abort.signal },
        );
        if (dead) return;
        setData(got);
        setError("");
        if (got.process?.state === "running") timer = window.setTimeout(load, GAP);
      } catch (e) {
        if (dead || isAbort(e)) return;
        setError(handleApiError(e));
        if (!isRefusal(e)) timer = window.setTimeout(load, GAP);
      }
    };
    void load();
    return () => {
      dead = true;
      abort.abort();
      window.clearTimeout(timer);
    };
  }, [rootId, id]);
  useLayoutEffect(() => {
    if (follow.current && body.current) body.current.scrollTop = body.current.scrollHeight;
  }, [data]);
  const p = data?.process;
  const text = data ? plainText(data.output, data.omittedBytes) : "";
  return (
    <aside className={`hpn ${p ? cls(p) : ""}`} aria-label={`Background process: ${p ? name(p) : id}`}>
      <div className="hpn-h">
        <button className="back" onClick={closeHelper} aria-label="Close the process split">
          {phone ? "‹" : "×"}
        </button>
        <div className="crumb">
          <button onClick={closeHelper}>{root ? displayTitle(root) : "Session"}</button>
        </div>
        <h2>{p ? name(p) : id}</h2>
        {p ? (
          <div className="hpn-s">
            <i className="lamp" />
            <b>{word(p)}</b>
            <span>{duration(p)}</span>
          </div>
        ) : null}
      </div>
      <div className="bgp-o" ref={body} onScroll={(e) => {
        const el = e.currentTarget;
        follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < 32;
      }}>
        {error ? <p className="err">{error}</p> : null}
        {data?.omittedBytes ? <p>The first {outputSize(data.omittedBytes)} are not shown.</p> : null}
        {data ? (
          text ? <pre>{text}</pre> : <p>{p?.state === "running" ? "No output yet." : "It printed nothing."}</p>
        ) : !error ? <p>Loading output…</p> : null}
      </div>
    </aside>
  );
}
