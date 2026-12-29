import { Code, Group, Stack, Text, Title } from "@mantine/core";
import { useContext, useState } from "react";
import { ToolCallState, type GetToolCallResponse } from "../gen/coagent/v1/coagent_pb";
import { argumentsOf } from "../lib/callArguments";
import { sessions } from "../lib/client";
import { byteSize } from "../lib/format";
import { ErrorNote, Waiting } from "../ui/States";
import { StatusBadge, type Status } from "../ui/StatusBadge";
import { useRunRead } from "./useRunRead";
import { RunContext } from "./RunContext";
import { isActive } from "./useSubagents";
import css from "./run.module.css";

const MAX_BYTES = 256 * 1024;

const STATE: Partial<Record<ToolCallState, Status>> = {
  [ToolCallState.COMPLETED]: { word: "Done", tone: "ok" },
  [ToolCallState.FAILED]: { word: "Failed", tone: "error" },
};
const UNKNOWN: Status = { word: "Unknown", tone: "idle" };

function Part({ name, text, omitted }: { name: string; text: string; omitted?: bigint }) {
  return (
    <div>
      <Text size="xs" fw={500} c="var(--ui-text-tertiary)" mb="xs">
        {name}
      </Text>
      <Code block className={css.output}>
        {text}
      </Code>
      {omitted ? <Text size="xs" c="dimmed" mt="xs">The last {byteSize(omitted)} are not shown.</Text> : null}
    </div>
  );
}

function Arguments({ call }: { call: GetToolCallResponse }) {
  const args = argumentsOf(call.arguments);
  if (typeof args === "string") return <Part name="Arguments" text={args} omitted={call.omittedArgumentBytes} />;
  return args.map((arg) => <Part key={arg.name} name={arg.name} text={arg.text} />);
}

/** One call's arguments and result; only a live run can still store a result, so only then is it read again. */
export function CallView({ owner, id, live }: { owner: bigint; id: string; live: boolean }) {
  const { id: runId, subagents } = useContext(RunContext);
  const [call, setCall] = useState<GetToolCallResponse | null>(null);
  const error = useRunRead(
    async (signal) => {
      const got = await sessions.getToolCall({ sessionId: owner, toolCallId: id, maxBytes: MAX_BYTES }, { signal });
      if (signal.aborted) return false;
      setCall(got);
      return live && got.toolCall?.state === ToolCallState.PENDING;
    },
    [owner, id],
    live,
  );
  const toolState = call?.toolCall?.state ?? ToolCallState.UNSPECIFIED;
  const subagent = subagents.find((agent) => agent.sessionId === owner);
  const ownerLive = live && (String(owner) === runId || (subagent !== undefined && isActive(subagent)));
  const state: Status = toolState === ToolCallState.PENDING
    ? { word: "No result", tone: ownerLive ? "busy" : "idle" }
    : STATE[toolState] ?? UNKNOWN;
  return (
    <Stack gap={16} className={css.scrolled}>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {!call && !error ? <Waiting text="Loading the call…" /> : null}
      {call ? (
        <>
          <Group gap="sm">
            <Title order={2} ff="monospace">{call.toolCall?.name || "Tool call"}</Title>
            <StatusBadge {...state} />
          </Group>
          <Arguments call={call} />
          {toolState === ToolCallState.PENDING ? null : (
            <Part name="Result" text={call.result || "It returned nothing."} omitted={call.omittedResultBytes} />
          )}
        </>
      ) : null}
    </Stack>
  );
}
