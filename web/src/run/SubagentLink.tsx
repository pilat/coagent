import { Anchor, Badge } from "@mantine/core";
import { useContext } from "react";
import { SubagentState, type Subagent } from "../gen/coagent/v1/coagent_pb";
import { hrefOf } from "../lib/route";
import { subagentName } from "./rounds";
import css from "./run.module.css";
import { RunContext } from "./RunContext";

const STATE: Partial<Record<SubagentState, { word: string; color: string }>> = {
  [SubagentState.QUEUED]: { word: "Queued", color: "gray" },
  [SubagentState.RUNNING]: { word: "Working", color: "yellow" },
  [SubagentState.COMPLETED]: { word: "Returned", color: "teal" },
  [SubagentState.FAILED]: { word: "Failed", color: "red" },
  [SubagentState.STOPPED]: { word: "Stopped", color: "gray" },
  [SubagentState.KILLED]: { word: "Killed", color: "red" },
};
const UNKNOWN = { word: "Unknown", color: "gray" };

/** The subagent state recorded by the daemon. */
export function SubagentBadge({ subagent }: { subagent: Subagent }) {
  const { word, color } = STATE[subagent.state] ?? UNKNOWN;
  return (
    <Badge variant="light" color={color}>
      {word}
    </Badge>
  );
}

/** A subagent in the addressed run, under its present name. */
export function SubagentLink({ subagent }: { subagent: Subagent }) {
  const { id } = useContext(RunContext);
  const pane = { kind: "subagent" as const, id: String(subagent.sessionId) };
  return (
    <Anchor size="sm" href={hrefOf({ page: "run", id, pane })} className={css.plain}>
      {subagentName(subagent)}
    </Anchor>
  );
}
