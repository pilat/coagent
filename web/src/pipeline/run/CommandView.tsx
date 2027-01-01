import { Code } from "@mantine/core";
import { useState } from "react";
import {
  BlockState,
  type Block,
  type BlockExecution,
  type GetBlockOutputResponse,
} from "../../gen/coagent/v1/coagent_pb";
import { pipelines } from "../../lib/client";
import { useReread } from "../../lib/useReread";
import { Disclosure } from "../../run/Disclosure";
import { CapturedOutput } from "../../run/ProcessOutput";
import runCss from "../../run/run.module.css";
import { useFollowEnd } from "../../run/useFollowEnd";
import { ErrorNote, Waiting } from "../../ui/States";
import css from "./walk.module.css";

const MAX_BYTES = 256 * 1024;

/** The end of what a command block wrote, read again while it runs and once more when it has ended. */
function useBlockOutput({ id, state }: BlockExecution) {
  const [got, setGot] = useState<GetBlockOutputResponse | null>(null);
  const running = state === BlockState.RUNNING;
  const error = useReread(
    async (signal) => {
      const next = await pipelines.getBlockOutput({ executionId: id, maxBytes: MAX_BYTES }, { signal });
      if (!signal.aborted) setGot(next);
      return running;
    },
    [id, running],
  );
  return { got, error, running };
}

/** A command block's script and output. The output stays at its end while the block runs. */
export function CommandView({ block, execution }: { block?: Block; execution: BlockExecution }) {
  const { got, error, running } = useBlockOutput(execution);
  const { box, onScroll } = useFollowEnd("output", [got]);
  return (
    <>
      {block ? (
        <div className={css.script}>
          <Disclosure label="Script" startsOpened>
            <Code block className={css.scriptText}>
              {block.script}
            </Code>
          </Disclosure>
        </div>
      ) : null}
      <div ref={box} onScroll={onScroll} className={runCss.log} tabIndex={0} role="region" aria-label="Output">
        <div className={css.output}>
          {execution.reason ? <ErrorNote mb="sm" data-no-anchor>{execution.reason}</ErrorNote> : null}
          {error ? <ErrorNote mb="sm" data-no-anchor>{error}</ErrorNote> : null}
          {got ? <CapturedOutput got={got} running={running} terminal={css.terminal} /> : null}
          {!got && !error ? <Waiting text="Loading output…" /> : null}
        </div>
      </div>
    </>
  );
}
