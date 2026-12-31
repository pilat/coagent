import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { isAi } from "../lib/pipeline";
import { inOrder } from "../lib/pipelineLayout";
import { iconOf } from "./kinds";
import css from "./strip.module.css";

const MOST = 8;

/** A pipeline in one line of a list: its blocks in the order in which they can run. */
export function BlockStrip({ pipeline }: { pipeline: Pipeline }) {
  const blocks = inOrder(pipeline);
  const words = blocks.length === 1 ? "1 block" : `${blocks.length} blocks`;
  return (
    <span className={css.strip} role="img" aria-label={words}>
      {blocks.slice(0, MOST).map((block) => {
        const Shape = iconOf(block.kind);
        return (
          <span key={block.name} className={css.block} data-ai={isAi(block) || undefined} title={block.name}>
            <Shape size={14} stroke={1.6} aria-hidden />
          </span>
        );
      })}
      {blocks.length > MOST ? <span className={css.more}>+{blocks.length - MOST}</span> : null}
    </span>
  );
}
