import { useState } from "react";
import { RunState, type Run } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, pipelines } from "./client";
import { markSeen, seenOf } from "./readMarks";
import { S, blockNeeds } from "./store";
import { getToken } from "./token";
import { useReread } from "./useReread";

const PAGE = 100;
const FIRST_USE = "runs";
const endedAt = (run: Run) => run.endedAt ? run.endedAt.seconds * 1_000_000_000n + BigInt(run.endedAt.nanos) : 0n;
const now = () => BigInt(Date.now()) * 1_000_000n;
const NO_ACTIVITY = { failed: [], running: [] };
let activity: { token: string; failed: Run[]; running: Run[] } | undefined;

export function runActivity() {
  return activity?.token === getToken() ? activity : NO_ACTIVITY;
}

export async function readRunActivity(signal: AbortSignal) {
  const token = getToken();
  if (!token || signal.aborted) return;
  if (seenOf(FIRST_USE) === null) markSeen(FIRST_USE, now());
  const read = async (state: RunState, key: "failed" | "running") => {
    const { runs } = await pipelines.listRuns({ state, limit: PAGE }, { signal });
    if (!signal.aborted && getToken() === token) activity = { ...runActivity(), token, [key]: runs };
  };
  await Promise.all([read(RunState.FAILED, "failed"), read(RunState.RUNNING, "running")]);
}

export function isNews(run: Run): boolean {
  const seen = seenOf(`run.${run.id}`) ?? seenOf(FIRST_USE) ?? now();
  return run.state === RunState.FAILED && endedAt(run) > seen;
}

export const markOpened = (run: Run) => markSeen(`run.${run.id}`, endedAt(run));

export const runNeeds = (run: Run) =>
  isNews(run) || [...S.roots.values()].some((root) => root.runId === String(run.id) && blockNeeds(root));

export function runsThatNeed(workDir = "") {
  const ids = [...S.roots.values()].filter((root) => (!workDir || root.projectDir === workDir) && blockNeeds(root))
    .map((root) => root.runId);
  ids.push(...runActivity().failed.filter((run) => (!workDir || run.workDir === workDir) && isNews(run)).map(({ id }) => String(id)));
  return new Set(ids).size;
}

export function mergedRuns(read: Run[], held: Run[]): Run[] {
  const oldest = read.at(-1)?.id;
  return oldest === undefined ? [] : [...read, ...held.filter(({ id }) => id < oldest)];
}

type Page = { runs: Run[]; older: boolean };
const pages = new Map<string, Page>();
let owner: string | null;

function currentPages() {
  const token = getToken();
  if (owner !== token) pages.clear();
  owner = token;
  return pages;
}

export function listedRunImage(id: string) {
  for (const page of currentPages().values()) {
    const row = page.runs.find((run) => String(run.id) === id);
    if (row) return row.image;
  }
  const { running, failed } = runActivity();
  return running.find((run) => String(run.id) === id)?.image ?? failed.find((run) => String(run.id) === id)?.image;
}

export function useRuns(workDir: string, state: RunState) {
  const token = getToken();
  const key = `${state}:${workDir}`;
  currentPages();
  const [turn, retry] = useState(0);
  const [_, draw] = useState(0);
  const [held, setHeld] = useState<Map<bigint, Run>>(() => new Map());
  const page = pages.get(key);
  const read = (beforeId?: bigint, signal?: AbortSignal) =>
    pipelines.listRuns({ workDir, state, limit: PAGE, beforeId }, { signal });
  const save = (next: Page) => {
    pages.set(key, next);
    draw((n) => n + 1);
  };
  const error = useReread(async (signal) => {
    if (!token) return false;
    const got = await read(undefined, signal);
    if (signal.aborted || getToken() !== token) return false;
    const old = pages.get(key);
    const runs = got.hasMore ? mergedRuns(got.runs, old?.runs ?? []) : got.runs;
    save({ runs, older: runs.length > got.runs.length ? !!old?.older : got.hasMore });
    return true;
  }, [token, key, turn]);
  const readOlder = async () => {
    const before = page?.runs.at(-1)?.id;
    if (!token || before === undefined) return;
    const got = await read(before);
    if (getToken() !== token) return;
    save({ runs: mergedRuns(pages.get(key)?.runs ?? [], got.runs), older: got.hasMore });
  };
  const readStopped = async (id: bigint) => {
    try {
      const { run } = await pipelines.getRun({ runId: id });
      if (run && getToken() === token) setHeld((old) => new Map(old).set(id, run));
    } catch (error) {
      if (getToken() === token) handleApiError(error);
    } finally {
      if (getToken() === token) retry((n) => n + 1);
    }
  };
  const current = (row: Run) => held.get(row.id) ?? row;
  return { runs: page?.runs, older: page?.older, error, readOlder, readStopped, current, retry: () => retry((n) => n + 1) };
}
