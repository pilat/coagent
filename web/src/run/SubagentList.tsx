import { Box, Group, Stack, Text } from "@mantine/core";
import { useContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { ToolLine } from "./Fold";
import { toolOf } from "./items";
import { elapsed } from "./rounds";
import css from "./run.module.css";
import { RunContext } from "./RunContext";
import { SubagentBadge, SubagentLink } from "./SubagentLink";
import { inTreeOrder, isActive, wasRead } from "./useSubagents";

const INDENT = 16;

function Progress({ subagent }: { subagent: Subagent }) {
  const call = subagent.latestToolCall;
  return (
    <Group gap="sm" mt="xs" wrap="nowrap" justify="space-between">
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
        <Box key={String(s.sessionId)} ml={(s.depth - 1) * INDENT} className={css.sideRow}>
          <Group gap="sm" justify="space-between" wrap="nowrap">
            <SubagentLink subagent={s} />
            <SubagentBadge subagent={s} />
          </Group>
          {live && isActive(s) ? <Progress subagent={s} /> : null}
        </Box>
      ))}
    </Stack>
  );
}
