import { Anchor, Button, Group, Stack, Text } from "@mantine/core";
import { useContext, useState } from "react";
import type {
  BackgroundProcess,
  GetSessionStatusResponse,
  ListBackgroundProcessesResponse,
} from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { duration } from "../lib/format";
import { hrefOf } from "../lib/route";
import { tsDate } from "../lib/store";
import { ErrorNote, Waiting } from "../ui/States";
import { StatusBadge, type Status } from "../ui/StatusBadge";
import { useRunRead } from "./useRunRead";
import css from "./run.module.css";
import { RunContext } from "./RunContext";

const PAGE = 100;
const ENDED_SHOWN = 4;

type ProcessPage = Pick<ListBackgroundProcessesResponse, "processes" | "hasMore">;

const STATE: Record<string, Status> = {
  running: { word: "Running", tone: "busy" },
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

/** Running processes before ended ones, newest first in both; without `all`, only the last few ended. */
export function shownProcesses(processes: BackgroundProcess[], all: boolean): BackgroundProcess[] {
  const newestFirst = [...processes].reverse();
  const ended = newestFirst.filter((p) => !isRunning(p));
  return [...newestFirst.filter(isRunning), ...(all ? ended : ended.slice(0, ENDED_SHOWN))];
}

function ProcessRow({ process }: { process: BackgroundProcess }) {
  const { id, live } = useContext(RunContext);
  const { word, tone } = processState(process, live);
  const name = processName(process);
  return (
    <Group gap="md" wrap="nowrap" justify="space-between" className={css.sideRow}>
      <Anchor
        size="xs"
        ff="monospace"
        className={css.plain}
        title={name}
        href={hrefOf({ page: "run", id, pane: { kind: "process", id: process.id } })}
      >
        {name}
      </Anchor>
      <StatusBadge word={live && isRunning(process) ? processDuration(process) : word} tone={tone} />
    </Group>
  );
}

export function ProcessRows({ processes, hasMore }: ProcessPage) {
  const [all, setAll] = useState(false);
  if (!processes.length) {
    return (
      <Text size="sm" c="dimmed">
        This run has started no background processes.
      </Text>
    );
  }
  const folds = shownProcesses(processes, false).length < processes.length;
  return (
    <Stack gap="sm">
      {shownProcesses(processes, all).map((p) => (
        <ProcessRow key={p.id} process={p} />
      ))}
      {folds ? (
        <Button variant="default" onClick={() => setAll(!all)}>
          {all ? "Show fewer" : `Show all ${processes.length}`}
        </Button>
      ) : null}
      {hasMore ? (
        <Text size="xs" c="dimmed">
          Only the 100 newest are listed.
        </Text>
      ) : null}
    </Stack>
  );
}

type ListProps = {
  sessionId: bigint;
  status: GetSessionStatusResponse | null;
  ended: boolean;
};

/** The background processes of a run, read when the list opens and with every reply of Status. */
export function ProcessList({ sessionId, status, ended }: ListProps) {
  const { live } = useContext(RunContext);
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
  return (
    <Stack gap="sm">
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {page ? <ProcessRows processes={page.processes} hasMore={page.hasMore} /> : null}
      {!page && !error ? <Waiting /> : null}
    </Stack>
  );
}
