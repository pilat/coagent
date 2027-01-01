import { Button, Code, Stack, Text } from "@mantine/core";
import { memo, useMemo, useRef, useState } from "react";
import type { GetBackgroundProcessOutputResponse } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { byteSize } from "../lib/format";
import { ErrorNote, Waiting } from "../ui/States";
import { StatusBadge } from "../ui/StatusBadge";
import { useRunRead } from "./useRunRead";
import { isRunning, processDuration, processName, processState } from "./ProcessList";
import css from "./run.module.css";
import { RunPath } from "./RunPath";
import { useFollowEnd } from "./useFollowEnd";

const MAX_BYTES = 128 * 1024;

/** Captured output as a terminal would leave it: no colours, and of a rewritten line only its last state. */
export function plainText(output: Uint8Array, omitted: bigint): string {
  const lines = new TextDecoder()
    .decode(output)
    .replace(/\u001b\[[0-9;]*m/g, "")
    .split("\n")
    .map((line) => line.replace(/\r+$/, ""));
  const shown = lines.map((line) => line.slice(line.lastIndexOf("\r") + 1));
  // The cut falls inside the first line. What follows a carriage return in it is whole again.
  const firstIsCut = omitted > 0n && !lines[0].includes("\r");
  const hasMore = shown.slice(1).some((line) => line.length > 0);
  return (firstIsCut && hasMore ? shown.slice(1) : shown).join("\n");
}

type Captured = Pick<GetBackgroundProcessOutputResponse, "output" | "omittedBytes">;

/** Process and command output share truncation and plain-text rendering. */
export function CapturedOutput({ got, running, terminal }: { got: Captured; running: boolean; terminal?: string }) {
  const text = useMemo(() => plainText(got.output, got.omittedBytes), [got]);
  return (
    <>
      {got.omittedBytes ? (
        <Text size="xs" c="dimmed" mb="xs" data-no-anchor>
          The first {byteSize(got.omittedBytes)} are not shown.
        </Text>
      ) : null}
      {text ? (
        terminal ? <pre className={terminal}>{text}</pre> : <Code block className={css.output}>{text}</Code>
      ) : (
        <Text size="sm" c="dimmed" data-no-anchor>{running ? "No output yet." : "It printed nothing."}</Text>
      )}
    </>
  );
}

/** Live output follows the process; a non-live run reads once for each explicit request. */
export function useOutput(sessionId: bigint, id: string, live: boolean, request = 0) {
  const [got, setGot] = useState<GetBackgroundProcessOutputResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const attempted = useRef(false);
  const error = useRunRead(
    async (signal) => {
      if (!live && !request) {
        setLoading(false);
        return false;
      }
      setLoading(!live || !attempted.current);
      attempted.current = true;
      try {
        const next = await sessions.getBackgroundProcessOutput(
          { sessionId, processId: id, maxBytes: MAX_BYTES },
          { signal },
        );
        if (signal.aborted) return false;
        setGot(next);
        return !!next.process && isRunning(next.process);
      } finally {
        if (!signal.aborted) setLoading(false);
      }
    },
    [sessionId, id, request],
    live,
  );
  return { got, error, loading };
}

type Props = {
  sessionId: bigint;
  id: string;
  live: boolean;
  ended: boolean;
  resting?: boolean;
};

export const ProcessOutput = memo(function ProcessOutput({ sessionId, id, live, ended, resting }: Props) {
  const [request, setRequest] = useState(0);
  const waitForRequest = ended || resting;
  // The agent holds the output, and asking it starts the box.
  const { got, error, loading } = useOutput(sessionId, id, live, request);
  const { box, onScroll } = useFollowEnd("output", [got]);
  const process = got?.process;
  return (
    <>
      <Stack gap="sm" align="flex-start" className={css.viewHead}>
        <RunPath>
          <Text size="sm" ff="monospace" className={css.plain}>
            {process ? processName(process) : id}
          </Text>
          {process ? <StatusBadge {...processState(process, live)} /> : null}
          <Text size="sm" c="dimmed">
            {process && (live || !isRunning(process)) ? processDuration(process) : ""}
          </Text>
        </RunPath>
        {error && !loading ? <ErrorNote>{error}</ErrorNote> : null}
        {waitForRequest ? (
          <>
            <Text size="sm" c="dimmed">Reading the output starts its project&apos;s box.</Text>
            <Button variant="default" loading={loading} onClick={() => setRequest((now) => now + 1)}>
              Read the output
            </Button>
          </>
        ) : null}
      </Stack>
      <div ref={box} onScroll={onScroll} className={css.log} tabIndex={0} role="region" aria-label="Output">
        <div className={css.entries}>
          {got ? <CapturedOutput got={got} running={!!process && isRunning(process)} /> : null}
          {loading || (!got && !error && !waitForRequest) ? <Waiting text="Loading output…" /> : null}
        </div>
      </div>
    </>
  );
});
