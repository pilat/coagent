import { Anchor, Group, Text } from "@mantine/core";
import { useContext, type ReactNode } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { hrefOf } from "../lib/route";
import { RunContext } from "./RunContext";
import { SubagentLink } from "./SubagentLink";

const Next = () => (
  <Text size="sm" c="dimmed">
    ›
  </Text>
);

/** Where a view stands in the run: its conversation, the subagents above, then the view's own name. */
export function RunPath({ above = [], children }: { above?: Subagent[]; children: ReactNode }) {
  const { id } = useContext(RunContext);
  return (
    <Group component="nav" gap="sm" aria-label="Above in the session">
      <Anchor size="sm" href={hrefOf({ page: "session", id, pane: null })}>
        Conversation
      </Anchor>
      <Next />
      {above.map((s) => (
        <Group key={String(s.sessionId)} gap="sm">
          <SubagentLink subagent={s} />
          <Next />
        </Group>
      ))}
      {children}
    </Group>
  );
}
