import { Button, Text } from "@mantine/core";
import { IconTerminal2 } from "@tabler/icons-react";
import { useContext, useState } from "react";
import type {
  BackgroundProcess,
  GetSessionStatusResponse,
  ListBackgroundProcessesResponse,
} from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { duration } from "../lib/format";
import { tsDate } from "../lib/store";
import { ErrorNote, Waiting } from "../ui/States";
import { StatusBadge, type Status } from "../ui/StatusBadge";
import { subagentName } from "./rounds";
import { RunContext } from "./RunContext";
import css from "./tree.module.css";
import { countOf, TreeNode, TreeSection } from "./TreeNode";
import { useRunRead } from "./useRunRead";

const PAGE = 100;
const ENDED_SHOWN = 4;

type ProcessPage = Pick<ListBackgroundProcessesResponse, "processes" | "hasMore">;

const STATE: Record<string, Status> = {
  running: { word: "Running", tone: "ok" },
  completed: { word: "Done", tone: "ok" },
  failed: { word: "Failed", tone: "error" },
  timed_out: { word: "Timed out", tone: "error" },
  output_limit_exceeded: { word: "Output limit exceeded", tone: "error" },
  output_drain_timeout: { word: "Output drain timeout", tone: "error" },
  cancelled: { word: "Cancelled", tone: "idle" },
  interrupted: { word: "Interrupted", tone: "error" },
};

export function processState({ state, exitCode }: BackgroundProcess, live: boolean): Status {
  if (state === "running" && !live) return { word: "Running", tone: "idle" };
  if (state === "failed" && exitCode !== undefined) return { word: `Exit ${exitCode}`, tone: "error" };
  return STATE[state] ?? { word: state, tone: "idle" };
}

export const isRunning = (process: BackgroundProcess) => process.state === "running";

/** The command of a process, or its id when the call that started it is unknown. */
export const processName = (process: BackgroundProcess) => process.toolCall?.argument || process.id;

export function processDuration(process: BackgroundProcess): string {
  const started = tsDate(process.startedAt);
  if (!started) return "";
  const ended = tsDate(process.endedAt)?.getTime() ?? Date.now();
  return duration(ended - started.getTime());
}

/** The newest page, oldest first, and before it the older processes that still run, down to the oldest of `running`. */
export async function readProcesses(
  sessionId: bigint,
  running: BackgroundProcess[],
  signal?: AbortSignal,
): Promise<ProcessPage> {
  const newest = await sessions.listBackgroundProcesses({ sessionId, limit: PAGE }, { signal });
  const { hasMore } = newest;
  let { processes } = newest;
  let page = newest;
  while (page.hasMore && running.some((p) => p.id < page.processes[0].id)) {
    page = await sessions.listBackgroundProcesses(
      { sessionId, limit: PAGE, beforeId: page.processes[0].id },
      { signal },
    );
    processes = [...page.processes.filter(isRunning), ...processes];
  }
  return { processes, hasMore };
}

/** Running processes before ended ones, newest first; the shortened list keeps the selected process too. */
export function shownProcesses(processes: BackgroundProcess[], all: boolean, selected = ""): BackgroundProcess[] {
  const newestFirst = [...processes].reverse();
  const ended = newestFirst.filter((p) => !isRunning(p));
  const visible = all ? ended : ended.filter((process, i) => i < ENDED_SHOWN || process.id === selected);
  return [...newestFirst.filter(isRunning), ...visible];
}

function ProcessNode({ process }: { process: BackgroundProcess }) {
  const { live, subagents } = useContext(RunContext);
  const starter = subagents.find((s) => s.sessionId === process.ownerSessionId);
  return (
    <TreeNode icon={IconTerminal2} mono name={processName(process)} pane={{ kind: "process", id: process.id }}>
      <StatusBadge {...processState(process, live)} plain />
      <span>{live || !isRunning(process) ? processDuration(process) : ""}</span>
      {starter ? <span>by {subagentName(starter)}</span> : null}
    </TreeNode>
  );
}

export function ProcessRows({ processes, hasMore }: ProcessPage) {
  const { selected } = useContext(RunContext);
  const selectedId = selected?.kind === "process" ? selected.id : "";
  const [all, setAll] = useState(false);
  const folds = shownProcesses(processes, false, selectedId).length < processes.length;
  return (
    <>
      {shownProcesses(processes, all, selectedId).map((p) => (
        <ProcessNode key={p.id} process={p} />
      ))}
      {folds ? (
        <Button variant="subtle" color="gray" onClick={() => setAll(!all)}>
          {all ? "Show fewer" : `Show all ${processes.length}`}
        </Button>
      ) : null}
      {hasMore ? (
        <Text size="xs" c="dimmed" className={css.note}>
          Only the 100 newest are listed.
        </Text>
      ) : null}
    </>
  );
}

/** The background processes of a run and its subagents, read when the page opens and with every reply of Status. */
export function useProcesses(
  sessionId: bigint,
  status: GetSessionStatusResponse | null,
  live: boolean,
  ended: boolean,
): { page: ProcessPage | null; error: string } {
  const [page, setPage] = useState<ProcessPage | null>(null);
  const error = useRunRead(
    async (signal) => {
      const got = await readProcesses(sessionId, live ? status?.backgroundProcesses ?? [] : [], signal);
      if (!signal.aborted) setPage(got);
      return false;
    },
    [sessionId, live ? status : null, ended],
    live,
  );
  return { page, error };
}

export function ProcessList({ page, error }: ReturnType<typeof useProcesses>) {
  const { live } = useContext(RunContext);
  const running = live ? page?.processes.filter(isRunning).length ?? 0 : 0;
  return (
    <TreeSection title="Processes" count={page ? countOf(page.processes.length, running, "running") : ""}>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {page ? <ProcessRows processes={page.processes} hasMore={page.hasMore} /> : null}
      {!page && !error ? <Waiting /> : null}
    </TreeSection>
  );
}
