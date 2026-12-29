import { IconRobot } from "@tabler/icons-react";
import { useContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { ErrorNote, Waiting } from "../ui/States";
import { elapsed, subagentName } from "./rounds";
import { RunContext } from "./RunContext";
import { SubagentBadge } from "./SubagentLink";
import { countOf, TreeNode, TreeSection } from "./TreeNode";
import { inTreeOrder, isActive, wasRead } from "./useSubagents";

function SubagentNode({ subagent }: { subagent: Subagent }) {
  const { live } = useContext(RunContext);
  const active = live && isActive(subagent);
  const call = active ? subagent.latestToolCall : undefined;
  return (
    <TreeNode
      icon={IconRobot}
      name={subagentName(subagent)}
      pane={{ kind: "subagent", id: String(subagent.sessionId) }}
      depth={subagent.depth - 1}
      now={call ? `${call.name} ${call.argument}` : ""}
    >
      <SubagentBadge subagent={subagent} plain />
      <span>{[active ? elapsed(subagent) : "", subagent.agentType].filter(Boolean).join(" · ")}</span>
    </TreeNode>
  );
}

/** Every subagent of the run under the one that started it. */
export function SubagentList({ error }: { error: string }) {
  const { subagents, live } = useContext(RunContext);
  const read = wasRead(subagents);
  const active = live ? subagents.filter(isActive).length : 0;
  return (
    <TreeSection title="Subagents" count={read ? countOf(subagents.length, active, "working") : ""}>
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      {!read && !error ? <Waiting /> : null}
      {inTreeOrder(subagents).map((s) => (
        <SubagentNode key={String(s.sessionId)} subagent={s} />
      ))}
    </TreeSection>
  );
}
