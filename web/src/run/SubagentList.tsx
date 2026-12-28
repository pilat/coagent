import { Box, Group, Stack, Text } from "@mantine/core";
import { useContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { ToolLine } from "./Fold";
import { toolOf } from "./items";
import { elapsed } from "./rounds";
import { RunContext } from "./RunContext";
import { SubagentBadge, SubagentLink } from "./SubagentLink";
import { inTreeOrder, isActive, wasRead } from "./useSubagents";

const INDENT = 16;

/** What an active subagent does right now: its newest tool call and how long its round has lasted. */
function Progress({ subagent }: { subagent: Subagent }) {
  const call = subagent.latestToolCall;
  return (
    <Group gap="xs" wrap="nowrap">
      {call ? (
        <Box miw={0}>
          <ToolLine tool={toolOf(call)} />
        </Box>
      ) : null}
      <Text size="xs" c="dimmed" flex="none">
        {elapsed(subagent)}
      </Text>
    </Group>
  );
}

/** Every subagent of the open run, each under the one that started it. */
export function SubagentList({ error }: { error: string }) {
  const { subagents, live } = useContext(RunContext);
  if (!subagents.length) {
    return (
      <Text size="sm" c="dimmed">
        {wasRead(subagents) ? "This run has started no subagents." : error || "Loading…"}
      </Text>
    );
  }
  return (
    <Stack gap="sm">
      {inTreeOrder(subagents).map((s) => (
        <Box key={String(s.sessionId)} pl={(s.depth - 1) * INDENT}>
          <Group gap="xs">
            <SubagentLink subagent={s} />
            <SubagentBadge subagent={s} />
          </Group>
          {live && isActive(s) ? <Progress subagent={s} /> : null}
        </Box>
      ))}
    </Stack>
  );
}
