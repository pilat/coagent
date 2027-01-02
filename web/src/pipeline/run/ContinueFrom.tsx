import { Anchor, Button } from "@mantine/core";
import { IconRefresh } from "@tabler/icons-react";
import { useRef } from "react";
import { RunState, type BlockExecution, type GetRunResponse } from "../../gen/coagent/v1/coagent_pb";
import { pipelines } from "../../lib/client";
import { restarting } from "../../lib/configuration";
import { deadEndOf, executionOf, failureWords, isLive } from "../../lib/pipelineRuns";
import { useAct } from "../../run/RunActions";
import { executionHref } from "./BlockTree";
import css from "./walk.module.css";

type Props = { walk: GetRunResponse; from: BlockExecution; onDone: () => void };
const continueWords = "Goes on in this run, with the pipeline it started with. Limits start afresh.";

/** Carries out a block and all that follows it once more, in a run that has ended. */
export function ContinueFrom({ walk: { run }, from: { id: execution, block, item }, onDone }: Props) {
  const { act, error, busy } = useAct();
  const pending = useRef<{ end: bigint; execution?: bigint } | null>(null);
  if (!run || isLive(run)) return null;
  const { seconds = 0n, nanos = 0 } = run.endedAt ?? {};
  const end = seconds * 1_000_000_000n + BigInt(nanos);
  const awaiting = () => pending.current?.end === end && pending.current.execution === execution;
  const again = async () => {
    if (busy || awaiting() || restarting()) return;
    pending.current = { end, execution };
    const accepted = await act(() => pipelines.runAgain({ runId: run.id, block, item }));
    if (!accepted) pending.current = null;
    onDone();
  };
  const label = `Continue from ${block}`;
  return (
    <>
      {error ? <span className={css.refusal}>{error}</span> : null}
      <Button
        variant="default"
        loading={busy || awaiting()}
        disabled={restarting()}
        className={css.continue}
        title={`${label}. ${continueWords}`}
        leftSection={<IconRefresh size={14} stroke={1.6} />}
        onClick={(event) => event.detail <= 1 && void again()}
      >
        <span className={css.continueLabel}>{label}</span>
      </Button>
    </>
  );
}

/** Says where a failed run ended, leads to what was written there, and offers to go on. */
export function FailureNote({ walk, onDone }: { walk: GetRunResponse; onDone: () => void }) {
  const end = deadEndOf(walk);
  if (!end || walk.run?.state !== RunState.FAILED) return null;
  const canSee = !!end.sessionId || executionOf(walk.executions, end.block)?.id === end.id;
  const what = end.sessionId ? "conversation" : "output";
  return (
    <div className={css.failure} role="status">
      <div className={css.failureText}>
        <div className={css.failureWords} title={failureWords(walk)}>{failureWords(walk)}</div>
        <div className={css.failureAbout}>
          {canSee && <Anchor inherit href={executionHref(walk.run.id, end)}>
            See {end.block}'s {what}
          </Anchor>}
          {canSee && ". "}{continueWords}
        </div>
      </div>
      <ContinueFrom walk={walk} from={end} onDone={onDone} />
    </div>
  );
}
