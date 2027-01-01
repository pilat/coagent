import { Anchor } from "@mantine/core";
import { IconPlayerPlay } from "@tabler/icons-react";
import { useEffect } from "react";
import { BlockState, type GetRunResponse } from "../gen/coagent/v1/coagent_pb";
import { executionOf, runTitle } from "../lib/pipelineRuns";
import { hrefOf, type BlockPane, type RunPane } from "../lib/route";
import { markOpened } from "../lib/runLists";
import { storedSession } from "../lib/sessionRows";
import { S } from "../lib/store";
import { useTabTitle } from "../lib/tabTitle";
import { BlockHead } from "../pipeline/run/BlockHead";
import { BlockTree } from "../pipeline/run/BlockTree";
import { CommandView } from "../pipeline/run/CommandView";
import { FailureNote } from "../pipeline/run/ContinueFrom";
import { RunDrawing } from "../pipeline/run/RunDrawing";
import { RunTop } from "../pipeline/run/RunTop";
import { runOfSession, useRun } from "../pipeline/run/useRun";
import { RunColumns } from "../run/RunColumns";
import { RunBack } from "../run/RunHead";
import css from "../run/run.module.css";
import { Empty, Loading, ReadError } from "../ui/States";
import { SessionPage } from "./SessionPage";

const shownBy = ({ executions }: GetRunResponse, pane: BlockPane | null) => {
  if (!pane) return undefined;
  if (!pane.attempt) return executionOf(executions, pane.name);
  return executions.findLast(({ block, attempt, state }) =>
    block === pane.name && String(attempt) === pane.attempt && state !== BlockState.SKIPPED,
  );
};

function BlockView({ walk, pane, reread }: { walk: GetRunResponse; pane: BlockPane; reread: () => void }) {
  const execution = shownBy(walk, pane);
  const block = walk.pipeline?.blocks.find(({ name }) => name === pane.name);
  if (!execution) return <Empty icon={IconPlayerPlay}>{pane.name} has not run {pane.attempt ? "that often" : "yet"}.</Empty>;
  return (
    <>
      <BlockHead walk={walk} block={block} execution={execution} onAgain={reread} />
      {execution.sessionId ? (
        <Empty icon={IconPlayerPlay}>
          <Anchor href={hrefOf({ page: "session", id: String(execution.sessionId), pane: null })}>Open its conversation</Anchor>
        </Empty>
      ) : execution.state === BlockState.SKIPPED ? (
        <Empty icon={IconPlayerPlay}>{execution.block} was skipped.</Empty>
      ) : <CommandView key={String(execution.id)} block={block} execution={execution} />}
    </>
  );
}

export function RunPage({ id, pane }: { id: string; pane: RunPane | BlockPane | null }) {
  const knownSession = S.roots.has(id) || !!storedSession(id) || !!runOfSession(id);
  const { walk, error, missing, reread } = useRun(knownSession ? "" : id, true);
  const run = walk?.run;
  const block = pane?.kind === "block" ? pane : null;
  const session = !run && (knownSession || missing);
  useTabTitle(session ? null : `${block ? `${block.name} · ` : ""}${run ? runTitle(run) : `#${id}`} · coagent`);
  useEffect(() => {
    if (run) markOpened(run);
  }, [run]);
  if (session) return <SessionPage id={id} pane={pane?.kind === "block" ? null : pane} legacy />;
  if (!walk || !run) {
    return (
      <div className={css.page}>
        <RunBack other={{ page: "runs" }} />
        {error ? <ReadError onRetry={reread}>Cannot read the run: {error}</ReadError> : <Loading text="Loading the run…" />}
      </div>
    );
  }
  return (
    <RunColumns
      head={(opened, toggle) => (
        <>
          <RunTop run={run} inputs={walk.inputs} error={error} reread={reread} treeOpened={opened} onTree={toggle} />
          {!block ? <FailureNote walk={walk} onDone={reread} /> : null}
        </>
      )}
      tree={<BlockTree walk={walk} shown={shownBy(walk, block)} />}
    >
      <div className={css.view}>
        {block ? <BlockView walk={walk} pane={block} reread={reread} /> : <RunDrawing run={run} walk={walk} />}
      </div>
    </RunColumns>
  );
}
