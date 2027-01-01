import { Anchor, Stack, Text, Title } from "@mantine/core";
import { useContext } from "react";
import type { SubagentRound } from "../gen/coagent/v1/coagent_pb";
import { modelName } from "../lib/models";
import { hrefOf } from "../lib/route";
import { elapsed, endWord, subagentName } from "./rounds";
import css from "./run.module.css";
import { RunContext, viewRoute } from "./RunContext";
import { RunPath } from "./RunPath";
import { SubagentConversation } from "./SubagentConversation";
import { SubagentBadge } from "./SubagentLink";
import { ancestorsOf, wasRead } from "./useSubagents";

/** The last round, named only once there is a second one; its title has them all. */
function Rounds({ rounds }: { rounds: SubagentRound[] }) {
  const last = rounds.at(-1);
  if (!last || rounds.length < 2) return null;
  const all = rounds.map((round) => `round ${round.seq}: ${endWord(round)}`).join(" · ");
  return (
    <span title={all}>
      {" · "}Round {rounds.length} of {rounds.length}, {endWord(last)}
    </span>
  );
}

export function SubagentView({ id, error }: { id: string; error: string }) {
  const shown = useContext(RunContext);
  const { subagents, live } = shown;
  const subagent = subagents.find((s) => String(s.sessionId) === id);
  if (!subagent) {
    return (
      <div className={css.viewHead}>
        <RunPath>
          <Text size="sm" c="dimmed">
            {wasRead(subagents) ? "This session has no such subagent." : error || "Loading…"}
          </Text>
        </RunPath>
      </div>
    );
  }
  const ancestors = ancestorsOf(subagents, subagent);
  const parent = ancestors.at(-1);
  const facts = [subagent.agentType, modelName(subagent.model), live ? elapsed(subagent) : ""];
  return (
    <>
      <Stack gap={4} mah="40%" className={css.viewHead}>
        <RunPath above={ancestors}>
          <Title order={2} className={css.plain}>{subagentName(subagent)}</Title>
          <SubagentBadge subagent={subagent} />
        </RunPath>
        <Text size="sm" c="dimmed" className={css.plain} title={subagent.model}>
          {facts.filter(Boolean).join(" · ")}
          <Rounds rounds={subagent.rounds} />
        </Text>
      </Stack>
      <SubagentConversation subagent={subagent} parent={parent ? subagentName(parent) : "the session"} />
      <Text size="xs" c="dimmed" className={css.viewFoot}>
        You cannot message a subagent.{" "}
        <Anchor inherit href={hrefOf(viewRoute(shown, null))}>
          Write to the session
        </Anchor>{" "}
        instead.
      </Text>
    </>
  );
}
