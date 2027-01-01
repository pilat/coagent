import { useEffect, useMemo, useReducer, useState } from "react";
import { InputSender, RuntimeState, type SessionDetails } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, sessions } from "./client";
import { RETRY_MS, S, needs, stateOf, tsDate, type Root } from "./store";

export type SessionFilter = "live" | "working" | "needs" | "ended";

/** One run in a list. `root` is the live session's row; an ended run has only what the daemon stored. */
export type SessionRow = {
  id: string;
  title: string;
  project: string;
  workDir: string;
  model: string;
  started: Date | null;
  last: Date | null;
  root?: Root;
};

export const sessionName = (id: string | bigint, title: string) => title || `Untitled #${id}`;

/** Uses the live title first, then the title stored with the message. */
export function rootLabel(id: bigint, fallback = ""): string {
  const root = S.roots.get(String(id));
  return root?.title || fallback || `#${id}`;
}

/** The daemon's stored identity while the live list does not hold this run. */
export function storedRoot(id: bigint, details?: SessionDetails): Root {
  return {
    id,
    key: String(id),
    runId: details?.runId ? String(details.runId) : undefined,
    chat: details?.projectChat,
    project: details?.projectName ?? "",
    projectDir: details?.workDir ?? "",
    title: details?.title ?? "",
    model: details?.model ?? "",
    effort: details?.effort ?? "",
    scheduled: false,
    orch: false,
    temp: false,
    status: details?.status ?? "",
    over: true,
    at: 0,
    state: RuntimeState.IDLE,
    ask: InputSender.UNSPECIFIED,
  };
}

// Without a date a run has just started or is still ending: it goes first.
const time = (d: Date | null) => d?.getTime() ?? Infinity;
const newestFirst = (a: SessionRow, b: SessionRow) => time(b.last) - time(a.last) || Number(b.id) - Number(a.id);

function endedRun(d: SessionDetails): SessionRow {
  return {
    id: String(d.id),
    title: d.title,
    project: d.projectName,
    workDir: d.workDir,
    model: d.model,
    started: tsDate(d.createdAt),
    last: tsDate(d.killedAt),
  };
}

function liveRun(root: Root, details?: SessionDetails): SessionRow {
  return {
    id: root.key,
    title: root.title,
    project: root.project,
    workDir: root.projectDir,
    model: root.model,
    started: tsDate(details?.createdAt),
    last: root.at ? new Date(root.at) : null,
    root,
  };
}

const PICK: Record<Exclude<SessionFilter, "ended">, (r: Root) => boolean> = {
  live: () => true,
  working: (r) => stateOf(r).k === "working",
  needs,
};

// A kill leaves the live list as "terminating" and gets its date when its work has stopped.
const ended = (d: SessionDetails) => d.killed || d.status === "terminating";

/** The runs under `filter`, newest first; `workDir` keeps one project's. */
export function listedSessions(details: SessionDetails[], filter: SessionFilter, workDir = "", withBlocks = false): SessionRow[] {
  const stored = new Map(details.map((d) => [String(d.id), d]));
  const runs =
    filter === "ended"
      ? details.filter((detail) => !detail.runId && ended(detail)).map(endedRun)
      : [...S.roots.values()].filter((root) => (withBlocks || (!root.chat && !root.runId)) && PICK[filter](root))
        .map((r) => liveRun(r, stored.get(r.key)));
  return runs.filter((r) => !workDir || r.workDir === workDir).sort(newestFirst);
}

// A page that is opened again shows these at once, so Back finds the list as long as it was.
let lastDetails: SessionDetails[] | null = null;

export const storedSession = (id: string) => lastDetails?.find((detail) => String(detail.id) === id);

/** What the daemon stored about every run; read again when a run starts or ends and with every read of the projects. */
export function useDetails(finished = false): {
  details: SessionDetails[] | null;
  ended: SessionRow[];
  error: string | null;
} {
  const [state, setState] = useState({ details: lastDetails, error: null as string | null });
  const [failures, countFailure] = useReducer((n: number) => n + 1, 0);
  const live = [...S.roots.keys()].sort().join();
  useEffect(() => {
    let dead = false;
    let retry = 0;
    sessions.listSessionDetails({}).then(
      (got) => {
        if (dead) return;
        lastDetails = got.sessions;
        setState({ details: got.sessions, error: null });
      },
      (err) => {
        if (dead) return;
        setState((old) => ({ ...old, error: handleApiError(err) }));
        retry = window.setTimeout(countFailure, RETRY_MS);
      },
    );
    return () => {
      dead = true;
      window.clearTimeout(retry);
    };
  }, [live, S.projects, finished, failures]);
  const ended = useMemo(() => listedSessions(state.details ?? [], "ended"), [state.details]);
  return { ...state, ended };
}
