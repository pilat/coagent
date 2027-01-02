import { useState } from "react";
import { RunState, type Run } from "../gen/coagent/v1/coagent_pb";
import { pipelines } from "./client";
import { working } from "./pipelineRuns";
import { listedRunImage } from "./runLists";
import { listedSessions, type SessionRow } from "./sessionRows";
import { loadRuns, S } from "./store";
import { useReread } from "./useReread";

type Work = { runs: Run[]; images: Map<string, string> };

export async function readWorkingRuns(workDir: string, ids: string[], signal: AbortSignal): Promise<Work> {
  const runs: Run[] = [];
  let beforeId = 0n;
  while (!signal.aborted) {
    const got = await pipelines.listRuns({ workDir, state: RunState.RUNNING, limit: 100, beforeId }, { signal });
    runs.push(...got.runs);
    const oldest = got.runs.at(-1)?.id;
    if (!got.hasMore || oldest === undefined || (beforeId && oldest >= beforeId)) break;
    beforeId = oldest;
  }
  const images = new Map(runs.map((run) => [String(run.id), run.image]));
  await Promise.all(ids.map(async (id) => {
    if (images.has(id) || signal.aborted) return;
    const known = listedRunImage(id);
    if (known !== undefined) {
      images.set(id, known);
      return;
    }
    const { run } = await pipelines.getRun({ runId: BigInt(id) }, { signal });
    if (!run) throw new Error(`The server did not return run #${id}.`);
    images.set(id, run.image);
  }));
  return { runs, images };
}

export const workingSessions = (workDir = "") => listedSessions([], "working", workDir, true);

export function workInBox({ runs, images }: Work, workDir: string, image: string) {
  return {
    runs: runs.filter((run) => run.image === image),
    sessions: workingSessions(workDir).filter(({ root }) => root?.runId ? images.get(root.runId) === image : !image),
  };
}

export const runningScripts = ({ executions }: Run) =>
  working(executions).filter(({ sessionId }) => !sessionId);

const runIdsOf = (roots: SessionRow[]) => [...new Set(roots.flatMap(({ root }) => root?.runId ? [root.runId] : []))].sort();

/** False only when the server has just said that nothing works in the box. */
export async function boxAtWork(workDir: string, image: string): Promise<boolean> {
  try {
    await loadRuns();
    if (!S.loaded || S.error) return true;
    const read = await readWorkingRuns(workDir, runIdsOf(workingSessions(workDir)), new AbortController().signal);
    if (S.error || runIdsOf(workingSessions(workDir)).some((id) => !read.images.has(id))) return true;
    const { runs, sessions } = workInBox(read, workDir, image);
    return runs.length > 0 || sessions.length > 0;
  } catch {
    return true;
  }
}

export function useWorkingRuns(workDir?: string) {
  const roots = workDir ? workingSessions(workDir) : [];
  const ids = runIdsOf(roots);
  const key = ids.join(",");
  const [work, show] = useState<Work>();
  const [turn, retry] = useState(0);
  const error = useReread(async (signal) => {
    const next = await readWorkingRuns(workDir ?? "", ids, signal);
    if (!signal.aborted) show(next);
    return true;
  }, [workDir, key, turn]);
  return {
    runs: work?.runs ?? [],
    images: work?.images ?? new Map<string, string>(),
    pending: !work || !S.loaded || ids.some((id) => !work.images.has(id)),
    error: error || S.error || "",
    retry: () => {
      void loadRuns();
      retry((n) => n + 1);
    },
  };
}
