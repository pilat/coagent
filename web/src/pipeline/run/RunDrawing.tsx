import { useMemo } from "react";
import { BlockState, type BlockExecution, type GetRunResponse, type Run } from "../../gen/coagent/v1/coagent_pb";
import { placed } from "../../lib/pipelineLayout";
import { blockStatus, executionOf, starterWords, wayTaken } from "../../lib/pipelineRuns";
import { StatusBadge } from "../../ui/StatusBadge";
import { Canvas } from "../Canvas";
import { RunMarksContext, type RunMarks } from "./RunMarks";
import { aboutOf, executionHref, hasView } from "./BlockTree";
import css from "./walk.module.css";

function markOf(execution?: BlockExecution) {
  if (!execution) {
    return { shown: <span className={css.about}>Not started</span>, words: "Not started", quiet: true, failed: false };
  }
  const status = blockStatus(execution);
  const about = aboutOf(execution);
  return {
    shown: (
      <span className={css.about}>
        <StatusBadge {...status} plain />
        {about}
      </span>
    ),
    words: [status.word, about].filter(Boolean).join(", "),
    quiet: !hasView(execution),
    failed: execution.state === BlockState.FAILED,
  };
}

function marksOf(run: Run, executions: BlockExecution[]): RunMarks {
  return {
    start: starterWords(run),
    of: (block) => markOf(executionOf(executions, block)),
    wayOf: (connection) => wayTaken(executions, connection),
  };
}

/** The pipeline that a run walks, with the state of each block and the way it took. A block opens its view. */
export function RunDrawing({ run, walk }: { run: Run; walk: GetRunResponse }) {
  const { pipeline, executions } = walk;
  const drawn = useMemo(() => pipeline && placed(pipeline), [pipeline]);
  // The times of a running run go on between two reads.
  const second = run.endedAt ? 0 : Math.floor(Date.now() / 1000);
  const marks = useMemo(() => marksOf(run, executions), [run, executions, second]);
  if (!drawn) return null;
  const open = (block: string) => {
    const execution = executionOf(executions, block);
    if (execution && hasView(execution)) window.location.hash = executionHref(run.id, execution);
  };
  return (
    <RunMarksContext value={marks}>
      <Canvas pipeline={drawn} onSelect={open} />
    </RunMarksContext>
  );
}
