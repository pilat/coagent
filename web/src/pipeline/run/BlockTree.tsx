import { IconArrowBackUp, IconRoute } from "@tabler/icons-react";
import type { ReactNode } from "react";
import { BlockState, type BlockExecution, type GetRunResponse } from "../../gen/coagent/v1/coagent_pb";
import { ordinal } from "../../lib/format";
import { inOrder } from "../../lib/pipelineLayout";
import { blockStatus, earlierOf, executionOf, timeOf, took } from "../../lib/pipelineRuns";
import { hrefOf } from "../../lib/route";
import { S, blockNeeds } from "../../lib/store";
import { TreeLink, TreeSection } from "../../run/TreeNode";
import tree from "../../run/tree.module.css";
import { StatusBadge } from "../../ui/StatusBadge";
import { iconOf } from "../kinds";
import css from "./walk.module.css";

/** Where an execution is shown: an AI block's is a session, a command block's a view of its run. */
export function executionHref(runId: bigint, { block, sessionId, earlier, attempt }: BlockExecution): string {
  if (sessionId) return hrefOf({ page: "session", id: String(sessionId), pane: null });
  const pane = { kind: "block", name: block, attempt: earlier ? String(attempt) : "" } as const;
  return hrefOf({ page: "run", id: String(runId), pane });
}

/** A block that was passed over has nothing to show. */
export const hasView = ({ state }: BlockExecution) => state !== BlockState.SKIPPED;

/** How long an execution took and which one it was. */
export function aboutOf(execution: BlockExecution): string {
  return [hasView(execution) ? took(execution) : "", timeOf(execution)].filter(Boolean).join(" · ");
}

type Props = {
  walk: GetRunResponse;
  /** The execution whose view is open; undefined beside the drawing of the whole run. */
  shown?: BlockExecution;
  /** Something that the open block started is shown in its place. */
  beside?: boolean;
  /** What the open block started: an AI block's subagents and processes. */
  children?: ReactNode;
};

/** A run and its blocks in the order in which they can run; the open one shows its earlier rounds. */
export function BlockTree({ walk: { run, pipeline, executions }, shown, beside, children }: Props) {
  if (!run || !pipeline) return null;
  const isShown = ({ id }: BlockExecution) => !beside && shown?.id === id;
  return (
    <nav className={tree.tree} aria-label="The run">
      <TreeSection title="Run" count={`#${run.id}`}>
        <TreeLink
          icon={IconRoute}
          name="Whole run"
          href={hrefOf({ page: "run", id: String(run.id), pane: null })}
          current={!shown}
        >
          {run.pipelineName}
        </TreeLink>
      </TreeSection>
      <TreeSection title="Blocks">
        {inOrder(pipeline).map(({ name, kind }) => {
          const current = executionOf(executions, name);
          return (
            <div key={name}>
              <TreeLink
                icon={iconOf(kind)}
                name={name}
                href={current && hasView(current) ? executionHref(run.id, current) : undefined}
                current={!!current && isShown(current)}
              >
                {current ? <StatusBadge {...blockStatus(current)} plain /> : null}
                {executions.some((row) => row.block === name && needsReply(row)) ? (
                  <span className={css.news} title="Unread answer" role="img" aria-label="Unread answer" />
                ) : null}
                <span>{current ? aboutOf(current) : "Not started"}</span>
              </TreeLink>
              {shown?.block === name ? (
                <div className={css.inside}>
                  {earlierOf(executions, name).filter(({ id }) => id !== current?.id).map((execution) => (
                    <TreeLink
                      key={String(execution.id)}
                      icon={IconArrowBackUp}
                      name={`${ordinal(execution.attempt)} time`}
                      href={executionHref(run.id, execution)}
                      current={isShown(execution)}
                    >
                      <StatusBadge {...blockStatus(execution)} plain />
                      {needsReply(execution) ? <span className={css.news} title="Unread answer" /> : null}
                      <span>{took(execution)}</span>
                    </TreeLink>
                  ))}
                  {children}
                </div>
              ) : null}
            </div>
          );
        })}
      </TreeSection>
    </nav>
  );
}

function needsReply({ sessionId }: BlockExecution) {
  const root = S.roots.get(String(sessionId));
  return root && blockNeeds(root);
}
