import { Button, Code, Group, Text } from "@mantine/core";
import { memo, useRef, useState } from "react";
import type { BackgroundProcess, GetBackgroundProcessOutputResponse } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { byteSize } from "../lib/format";
import { ErrorNote, Waiting } from "../ui/States";
import { StatusBadge } from "../ui/StatusBadge";
import { useRunRead } from "./useRunRead";
import { isRunning, processDuration, processName, processState } from "./ProcessList";
import css from "./run.module.css";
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

function Facts({ process, live }: { process: BackgroundProcess; live: boolean }) {
  return (
    <div>
      <Text size="sm" ff="monospace" className={css.plain}>
        {processName(process)}
      </Text>
      <Group gap="sm" mt="sm">
        <StatusBadge {...processState(process, live)} />
        <Text size="sm" c="dimmed">
          {live || !isRunning(process) ? processDuration(process) : ""}
        </Text>
      </Group>
    </div>
  );
}

function Output({ got }: { got: GetBackgroundProcessOutputResponse }) {
  const text = plainText(got.output, got.omittedBytes);
  const empty = got.process && isRunning(got.process) ? "No output yet." : "It printed nothing.";
  return (
    <>
      {got.omittedBytes ? (
        <Text size="xs" c="dimmed" mb="xs">
          The first {byteSize(got.omittedBytes)} are not shown.
        </Text>
      ) : null}
      {text ? (
        <Code block className={css.output}>
          {text}
        </Code>
      ) : (
        <Text size="sm" c="dimmed">{empty}</Text>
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
};

export const ProcessOutput = memo(function ProcessOutput({ sessionId, id, live, ended }: Props) {
  const [request, setRequest] = useState(0);
  // The run's agent holds the output, and asking it starts the box: for an ended run only on request.
  const { got, error, loading } = useOutput(sessionId, id, live, request);
  const { box, onScroll } = useFollowEnd("output", [got]);
  return (
    <>
      {got?.process ? (
        <Facts process={got.process} live={live} />
      ) : (
        <Text size="sm" ff="monospace" className={css.plain}>{id}</Text>
      )}
      {error && !loading ? <ErrorNote>{error}</ErrorNote> : null}
      {ended ? (
        <>
          <Text size="sm" c="dimmed">Reading the output starts its project&apos;s box.</Text>
          <Button variant="default" loading={loading} onClick={() => setRequest((now) => now + 1)}>
            Read the output
          </Button>
        </>
      ) : null}
      <div ref={box} onScroll={onScroll} className={css.log} tabIndex={0} role="region" aria-label="Output">
        <div>
          {got ? <Output got={got} /> : null}
          {loading || (!got && !error && !ended) ? <Waiting text="Loading output…" /> : null}
        </div>
      </div>
    </>
  );
});
