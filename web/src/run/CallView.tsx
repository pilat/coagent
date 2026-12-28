import { Alert, Badge, Code, Group, Stack, Text, Title } from "@mantine/core";
import { useState } from "react";
import { ToolCallState, type GetToolCallResponse } from "../gen/coagent/v1/coagent_pb";
import { argumentsOf } from "../lib/callArguments";
import { sessions } from "../lib/client";
import { byteSize } from "../lib/format";
import { useRunRead } from "./useRunRead";
import css from "./run.module.css";

const MAX_BYTES = 256 * 1024;

const STATE: Partial<Record<ToolCallState, { word: string; color: string }>> = {
  [ToolCallState.PENDING]: { word: "No result", color: "yellow" },
  [ToolCallState.FAILED]: { word: "Failed", color: "red" },
};
const DONE = { word: "Done", color: "gray" };

function Part({ name, text, omitted }: { name: string; text: string; omitted?: bigint }) {
  return (
    <div>
      <Text size="sm" fw={600}>
        {name}
      </Text>
      <Code block className={css.output}>
        {text}
      </Code>
      {omitted ? <Text size="sm">The last {byteSize(omitted)} are not shown.</Text> : null}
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
  const { word, color } = STATE[toolState] ?? DONE;
  return (
    <Stack className={css.scrolled}>
      {error ? <Alert color="red">{error}</Alert> : null}
      {!call && !error ? <Text c="dimmed">Loading the call…</Text> : null}
      {call ? (
        <>
          <Group>
            <Title order={4}>{call.toolCall?.name || "Tool call"}</Title>
            <Badge variant="light" color={color}>
              {word}
            </Badge>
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
