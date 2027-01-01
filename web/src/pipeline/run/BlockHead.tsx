import type { ReactNode } from "react";
import type { Block, BlockExecution, GetRunResponse } from "../../gen/coagent/v1/coagent_pb";
import { fullDate } from "../../lib/format";
import { isAi, kindName } from "../../lib/pipeline";
import { blockStatus, isLive, timeOf, took } from "../../lib/pipelineRuns";
import { tsDate } from "../../lib/store";
import { StatusBadge } from "../../ui/StatusBadge";
import { Figure, Tag } from "../../ui/Values";
import { iconOf } from "../kinds";
import { ContinueFrom } from "./ContinueFrom";
import css from "./walk.module.css";

type Props = {
  walk: GetRunResponse;
  block?: Block;
  execution: BlockExecution;
  onAgain: () => void;
  actions?: ReactNode;
  /** Figures of the block's own, such as a session's cost. */
  children?: ReactNode;
};

/** What one execution of a block is and how it went, above its output or its conversation. */
export function BlockHead({ walk, block, execution, onAgain, actions, children }: Props) {
  const KindIcon = iconOf(block?.kind);
  const started = tsDate(execution.startedAt);
  const time = timeOf(execution);
  // Unmount while the run works so a refusal does not carry into its next ending.
  const canContinue = !execution.earlier && walk.run && !isLive(walk.run);
  return (
    <div className={css.head}>
      <div className={css.headRow} data-ai={(block ? isAi(block) : !!execution.sessionId) || undefined}>
        <div className={css.headIdentity}>
          <KindIcon size={16} stroke={1.6} aria-hidden />
          <h2 className={css.name} title={execution.block}>{execution.block}</h2>
          {block ? <Tag>{kindName(block.kind)}</Tag> : null}
          {time ? <Tag>{time}</Tag> : null}
          <StatusBadge {...blockStatus(execution)} />
        </div>
        <div className={css.headEnd}>
          {actions}
          {canContinue ? <ContinueFrom walk={walk} block={execution.block} onDone={onAgain} /> : null}
        </div>
        <div className={css.headFigures}>
          {execution.exitStatus === undefined ? null : <Figure label="Exit status">{execution.exitStatus}</Figure>}
          <Figure label="Took" title={started ? fullDate(started) : undefined}>{took(execution)}</Figure>
          {children}
        </div>
      </div>
    </div>
  );
}
