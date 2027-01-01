import { Anchor } from "@mantine/core";
import { useContext } from "react";
import { SubagentState, type Subagent } from "../gen/coagent/v1/coagent_pb";
import { hrefOf } from "../lib/route";
import { StatusBadge, type Status } from "../ui/StatusBadge";
import { subagentName } from "./rounds";
import css from "./run.module.css";
import { RunContext, viewRoute } from "./RunContext";

const STATE: Partial<Record<SubagentState, Status>> = {
  [SubagentState.QUEUED]: { word: "Queued", tone: "idle" },
  [SubagentState.RUNNING]: { word: "Working", tone: "busy" },
  [SubagentState.COMPLETED]: { word: "Done", tone: "ok" },
  [SubagentState.FAILED]: { word: "Failed", tone: "error" },
  [SubagentState.STOPPED]: { word: "Stopped", tone: "idle" },
  [SubagentState.KILLED]: { word: "Killed", tone: "error" },
};
const UNKNOWN: Status = { word: "Unknown", tone: "idle" };

export function SubagentBadge({ subagent, plain }: { subagent: Subagent; plain?: boolean }) {
  return <StatusBadge {...(STATE[subagent.state] ?? UNKNOWN)} plain={plain} />;
}

export function SubagentLink({ subagent }: { subagent: Subagent }) {
  const shown = useContext(RunContext);
  const pane = { kind: "subagent" as const, id: String(subagent.sessionId) };
  return (
    <Anchor size="sm" fw={500} href={hrefOf(viewRoute(shown, pane))} className={css.plain}>
      {subagentName(subagent)}
    </Anchor>
  );
}
