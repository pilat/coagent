import { useEffect, useMemo, useState } from "react";
import { InputSender, RuntimeState, type SessionDetails } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, sessions } from "./client";
import { S, needs, stateOf, tsDate, type Root } from "./store";

export type RunFilter = "live" | "working" | "needs" | "ended";

/** One run in a list. `root` is the live session's row; an ended run has only what the daemon stored. */
export type Run = {
  id: string;
  title: string;
  project: string;
  workDir: string;
  model: string;
  started: Date | null;
  last: Date | null;
  root?: Root;
};

/** An empty title stays identifiable in the list and at its address. */
export const runName = (id: string | bigint, title: string) => title || `Untitled #${id}`;

/** The daemon's stored identity while the live list does not hold this run. */
export function storedRoot(id: bigint, details?: SessionDetails): Root {
  return {
    id,
    key: String(id),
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
const newestFirst = (a: Run, b: Run) => time(b.last) - time(a.last) || Number(b.id) - Number(a.id);

function endedRun(d: SessionDetails): Run {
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

function liveRun(root: Root, details?: SessionDetails): Run {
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

const PICK: Record<Exclude<RunFilter, "ended">, (r: Root) => boolean> = {
  live: () => true,
  working: (r) => stateOf(r).k === "working",
  needs,
};

// A kill leaves the live list as "terminating" and gets its date when its work has stopped.
const ended = (d: SessionDetails) => d.killed || d.status === "terminating";

/** The runs under `filter`, newest first; `workDir` keeps one project's. */
export function listRuns(details: SessionDetails[], filter: RunFilter, workDir = ""): Run[] {
  const stored = new Map(details.map((d) => [String(d.id), d]));
  const runs =
    filter === "ended"
      ? details.filter(ended).map(endedRun)
      : [...S.roots.values()].filter(PICK[filter]).map((r) => liveRun(r, stored.get(r.key)));
  return runs.filter((r) => !workDir || r.workDir === workDir).sort(newestFirst);
}

/** What the daemon stored about every run; read again when a run starts or ends and with every read of the projects. */
export function useDetails(): { details: SessionDetails[] | null; ended: Run[]; error: string | null } {
  const [state, setState] = useState({ details: null as SessionDetails[] | null, error: null as string | null });
  const live = [...S.roots.keys()].sort().join();
  useEffect(() => {
    let dead = false;
    sessions.listSessionDetails({}).then(
      (got) => !dead && setState({ details: got.sessions, error: null }),
      (err) => !dead && setState((old) => ({ ...old, error: handleApiError(err) })),
    );
    return () => {
      dead = true;
    };
  }, [live, S.projects]);
  const ended = useMemo(() => listRuns(state.details ?? [], "ended"), [state.details]);
  return { ...state, ended };
}
