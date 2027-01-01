import {
  BlockState,
  ConnectionOutcome,
  RunStarter,
  RunState,
  type BlockExecution,
  type GetRunResponse,
  type Run,
} from "../gen/coagent/v1/coagent_pb";
import type { Status } from "../ui/StatusBadge";
import { duration, ordinal } from "./format";
import { outcomeOf } from "./pipeline";
import { START } from "./pipelineWays";
import { tsDate } from "./store";

const RUNNING: Status = { word: "Running", tone: "busy" };
const FAILED: Status = { word: "Failed", tone: "error" };
const STOPPED: Status = { word: "Stopped", tone: "idle" };
const RUN: Partial<Record<RunState, Status>> = {
  [RunState.RUNNING]: RUNNING,
  [RunState.SUCCEEDED]: { word: "Succeeded", tone: "ok" },
  [RunState.FAILED]: FAILED,
  [RunState.STOPPED]: STOPPED,
};

const BLOCK: Partial<Record<BlockState, Status>> = {
  [BlockState.RUNNING]: RUNNING,
  [BlockState.DONE]: { word: "Done", tone: "ok" },
  [BlockState.FAILED]: FAILED,
  [BlockState.STOPPED]: STOPPED,
  [BlockState.SKIPPED]: { word: "Skipped", tone: "idle" },
};

const STARTER: Partial<Record<RunStarter, string>> = {
  [RunStarter.OPERATOR]: "by hand",
  [RunStarter.APP]: "by an app",
  [RunStarter.SCHEDULE]: "by a schedule",
  [RunStarter.PROJECT_CHAT]: "by the chat",
};

const UNKNOWN: Status = { word: "Unknown", tone: "idle" };

type Timed = Pick<Run, "startedAt" | "endedAt">;

export const runStatus = ({ state }: Pick<Run, "state">): Status => RUN[state] ?? UNKNOWN;
export const blockStatus = ({ state }: Pick<BlockExecution, "state">): Status => BLOCK[state] ?? UNKNOWN;
export const starterWords = ({ startedBy }: Run) => STARTER[startedBy] ?? "";
export const isLive = ({ state }: Pick<Run, "state">) => state === RunState.RUNNING;

/** What it was started with, or its pipeline and the time when it was started with nothing. */
export function runTitle({ title, pipelineName, startedAt }: Run): string {
  const started = tsDate(startedAt);
  if (title || !started) return title || pipelineName;
  const day = started.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  const time = started.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  return `${pipelineName}, ${day} ${time}`;
}

/** How long a run or an execution took, or has taken so far. */
export function took({ startedAt, endedAt }: Timed): string {
  const started = tsDate(startedAt);
  return started ? duration((tsDate(endedAt)?.getTime() ?? Date.now()) - started.getTime()) : "";
}

/** "2nd time" from the second execution of a block on. */
export const timeOf = ({ attempt, earlier }: BlockExecution) =>
  [attempt > 1 ? `${ordinal(attempt)} time` : "", earlier ? "earlier" : ""].filter(Boolean).join(", ");

/** The execution of a block that counts now. */
export const currentOf = (executions: BlockExecution[], block: string) =>
  executions.findLast((execution) => execution.block === block && !execution.earlier);

export function executionOf(executions: BlockExecution[], block: string) {
  const current = currentOf(executions, block);
  if (current && current.state !== BlockState.SKIPPED) return current;
  return executions.findLast((row) => row.block === block && row.earlier && row.state !== BlockState.SKIPPED) ?? current;
}

/** The executions of a block before the newest one, newest first. */
export const earlierOf = (executions: BlockExecution[], block: string) =>
  executions.filter((row) => row.block === block && row.earlier && row.state !== BlockState.SKIPPED).reverse();

/** Whether a run went along a connection, turned away from it, or has not come to it yet. */
export function wayTaken(executions: BlockExecution[], { from, to }: { from: string; to: string }) {
  if (from === START) return executions.some(({ block, state }) => block === to && state !== BlockState.SKIPPED)
    ? "taken" : undefined;
  const ended = executions.filter(({ block, endedAt, state }) => block === from && endedAt && state !== BlockState.SKIPPED);
  if (ended.some(({ held }) => held.includes(to))) return "taken";
  return ended.length ? "passed" : undefined;
}

const often = (n: number) => (n === 1 ? "once" : `${n} times`);

function endWords(end: BlockExecution, { pipeline, executions }: GetRunResponse): string {
  const { block, state, reason, exitStatus } = end;
  const failed = state === BlockState.FAILED;
  const matching = failed ? ConnectionOutcome.FAILURE : ConnectionOutcome.SUCCESS;
  const ways = (pipeline?.connections ?? []).filter((connection) => {
    const outcome = outcomeOf(connection);
    return connection.from === block && (outcome === matching || outcome === ConnectionOutcome.ALWAYS);
  });
  const word = failed ? "failed" : "ended";
  const status = exitStatus === undefined ? "" : ` with exit status ${exitStatus}`;
  const endOfPath = failed ? "No block handles its failure." : "No block followed it.";
  const detail = reason.trimEnd();
  const reasonWords = detail ? `: ${detail}${/[.!?]$/.test(detail) ? "" : "."}` : `${status}.`;
  const [only] = ways;
  const count = executions.filter((row) => row.block === block && row.state === state).length;
  const showCount = count > 1 && ways.length === 1 && only.limit && !only.test;
  const outcome = showCount ? `${block} ${word} ${often(count)}.` : `${block} ${word}${reasonWords}`;
  const rules = ways.filter(({ test, limit }) => test || limit).map(({ to, test, limit }) => {
    if (!test) return `${to} may follow it at most ${often(limit)}.`;
    const condition = `Its way to ${to} has a condition`;
    return limit ? `${condition} and may be taken at most ${often(limit)}.` : `${condition} that was not met.`;
  });
  return [outcome, ...(rules.length ? rules : [endOfPath])].join(" ");
}

/** The execution at which a failed run came to its end. */
export const deadEndOf = ({ executions }: GetRunResponse) =>
  executions.findLast(({ deadEnd, earlier }) => deadEnd && !earlier);

/** Why a failed run could not go on, named by its blocks. */
export function failureWords(walk: GetRunResponse): string {
  const ends = walk.executions.filter(({ deadEnd, earlier }) => deadEnd && !earlier);
  return ends.map((end) => endWords(end, walk)).join(" ");
}

/** What a run is doing or how far it came, in a line under its name. */
export function progressWords({ executions }: Run): string {
  const running = executions.filter(({ state }) => state === BlockState.RUNNING);
  if (running.length > 1) return `${running.map(({ block }) => block).join(" and ")} are running`;
  if (running.length) {
    const again = timeOf(running[0]);
    return `${running[0].block} is running${again ? ` for the ${again}` : ""}`;
  }
  const end = executions.find(({ deadEnd }) => deadEnd);
  if (end?.state === BlockState.FAILED) return `${end.block} failed`;
  if (end) return `${end.block} ended, and its limit was reached`;
  const stopped = executions.find(({ state }) => state === BlockState.STOPPED);
  if (stopped) return `Stopped in ${stopped.block}`;
  const done = executions.filter(({ state }) => state === BlockState.DONE).length;
  return done === 1 ? "1 block done" : `${done} blocks done`;
}
