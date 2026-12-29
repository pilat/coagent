import { Group, Stack, Text, Title } from "@mantine/core";
import { useContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { elapsed, endWord, subagentName } from "./rounds";
import css from "./run.module.css";
import { RunContext } from "./RunContext";
import { SubagentConversation } from "./SubagentConversation";
import { SubagentBadge, SubagentLink } from "./SubagentLink";
import { ancestorsOf, wasRead } from "./useSubagents";

function Ancestors({ subagents }: { subagents: Subagent[] }) {
  if (!subagents.length) return null;
  return (
    <Group component="nav" gap="sm" aria-label="Subagents above">
      {subagents.map((s) => (
        <Group key={String(s.sessionId)} gap="sm">
          <SubagentLink subagent={s} />
          <Text size="sm" c="dimmed">
            ›
          </Text>
        </Group>
      ))}
    </Group>
  );
}

function Children({ subagents }: { subagents: Subagent[] }) {
  if (!subagents.length) return null;
  return (
    <div>
      <Text size="sm" c="dimmed">
        Its subagents
      </Text>
      <Group gap="md">
        {subagents.map((s) => (
          <Group key={String(s.sessionId)} gap="sm">
            <SubagentLink subagent={s} />
            <SubagentBadge subagent={s} />
          </Group>
        ))}
      </Group>
    </div>
  );
}

export function SubagentView({ id, error }: { id: string; error: string }) {
  const { subagents, live } = useContext(RunContext);
  const subagent = subagents.find((s) => String(s.sessionId) === id);
  if (!subagent) {
    return <Text size="sm" c="dimmed">{wasRead(subagents) ? "This run has no such subagent." : error || "Loading…"}</Text>;
  }
  const ancestors = ancestorsOf(subagents, subagent);
  const parent = ancestors.at(-1);
  const mode = subagent.background ? "background" : "foreground";
  const facts = [subagent.agentType, subagent.model, mode, live ? elapsed(subagent) : ""];
  const rounds = subagent.rounds.map((round) => `round ${round.seq}: ${endWord(round)}`).join(" · ");
  return (
    <>
      <Stack gap="sm" pb="sm" mah="40%" flex="0 1 auto" className={css.scrolled}>
        <Ancestors subagents={ancestors} />
        <Group gap="sm">
          <Title order={2} className={css.plain}>{subagentName(subagent)}</Title>
          <SubagentBadge subagent={subagent} />
        </Group>
        <Text size="sm" c="dimmed" className={css.plain}>
          {facts.filter(Boolean).join(" · ")}
        </Text>
        {rounds ? <Text size="xs" c="dimmed" className={css.rounds} aria-label="Rounds">{rounds}</Text> : null}
        <Children subagents={subagents.filter((s) => s.parentId === subagent.sessionId)} />
      </Stack>
      <SubagentConversation subagent={subagent} parent={parent ? subagentName(parent) : "the run"} />
      <Text size="xs" c="dimmed">
        Only its parent can message a subagent.
      </Text>
    </>
  );
}
