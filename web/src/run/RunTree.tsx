import { Text } from "@mantine/core";
import { IconMessageCircle } from "@tabler/icons-react";
import { useContext } from "react";
import type { GetSessionStatusResponse } from "../gen/coagent/v1/coagent_pb";
import type { Root, RootState } from "../lib/store";
import { ProcessList, useProcesses } from "./ProcessList";
import { RunContext } from "./RunContext";
import { StateBadge } from "./StateBadge";
import { SubagentList } from "./SubagentList";
import css from "./tree.module.css";
import { TreeNode, TreeSection } from "./TreeNode";
import { wasRead } from "./useSubagents";

type Props = {
  root: Root;
  state: RootState | null;
  ended: boolean;
  status: GetSessionStatusResponse | null;
  subagentsError: string;
};

// The pipeline is one AI block, so its execution and the chat share one conversation node.
export function RunTree({ root, state, ended, status, subagentsError }: Props) {
  const { live, subagents } = useContext(RunContext);
  const processes = useProcesses(root.id, status, live, ended);
  const alone = wasRead(subagents) && !subagents.length && processes.page?.processes.length === 0;
  return (
    <nav className={css.tree} aria-label="The run">
      <TreeSection title="Run" count={`#${root.key}`}>
        <TreeNode icon={IconMessageCircle} name="Conversation" pane={null}>
          {state || ended ? <StateBadge state={state} plain /> : null}
        </TreeNode>
      </TreeSection>
      {alone && !subagentsError && !processes.error ? (
        <Text size="xs" c="dimmed" className={css.note}>
          {ended ? "No subagents or processes." : "No subagents or processes yet."}
        </Text>
      ) : (
        <>
          <SubagentList error={subagentsError} />
          <ProcessList {...processes} />
        </>
      )}
    </nav>
  );
}
