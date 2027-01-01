import { Button } from "@mantine/core";
import { IconMessageOff } from "@tabler/icons-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { BlockState } from "../gen/coagent/v1/coagent_pb";
import { isLive, runTitle } from "../lib/pipelineRuns";
import { go, hrefOf, replaceRoute, type RunPane } from "../lib/route";
import { storedRoot, storedSession, useDetails } from "../lib/sessionRows";
import { emit, S, stateOf } from "../lib/store";
import { useTabTitle } from "../lib/tabTitle";
import { BlockHead } from "../pipeline/run/BlockHead";
import { BlockTree } from "../pipeline/run/BlockTree";
import { RunTop } from "../pipeline/run/RunTop";
import { runOfSession, useRun } from "../pipeline/run/useRun";
import { Composer } from "../run/Composer";
import { LogError } from "../run/LogError";
import { ModelSelect } from "../run/ModelSelect";
import { ProcessOutput } from "../run/ProcessOutput";
import { RunDialogs, RunMenu, useAct, useRunQuestion } from "../run/RunActions";
import { callKey, OpenCalls, useOpenCalls } from "../run/openCalls";
import css from "../run/run.module.css";
import { RunContext } from "../run/RunContext";
import { RunColumns } from "../run/RunColumns";
import { RunFacts, useRunStatus } from "../run/RunFacts";
import { RunBack, RunFigures, RunHead } from "../run/RunHead";
import { RunTree } from "../run/RunTree";
import { StopButton } from "../run/StopButton";
import { SubagentView } from "../run/SubagentView";
import { Timeline } from "../run/Timeline";
import { useLog } from "../run/useLog";
import { useItems, useReadMark, useReplacement, useRuntime } from "../run/useRunPage";
import { useSubagents } from "../run/useSubagents";
import { Card } from "../ui/Card";
import { Empty, Loading, ReadError } from "../ui/States";
import { SessionEnd } from "./SessionEnd";

/** What the tree has chosen; a tool call is a detail of the conversation that made it. */
function selectionOf(pane: RunPane | null, sessionId: bigint): Exclude<RunPane, { kind: "call" }> | null {
  if (pane?.kind !== "call") return pane;
  return BigInt(pane.owner) === sessionId ? null : { kind: "subagent", id: pane.owner };
}

type Props = {
  id: string;
  pane?: RunPane | null;
  legacy?: boolean;
};

function UnreadSession({ id, log, legacy }: { id: string; log: ReturnType<typeof useLog>; legacy?: boolean }) {
  return (
    <div className={css.page}>
      <RunBack />
      {log.loading ? (
        <LogError log={log} />
      ) : !log.missing ? (
        <ReadError onRetry={log.retry}>Cannot read the conversation: {log.error}</ReadError>
      ) : (
        <Card flush>
          <Empty icon={IconMessageOff}>
            <span title={log.error ?? undefined}>There is no {legacy ? "run or session" : "session"} #{id}.</span>
            <Button component="a" variant="default" mt="md" href={hrefOf({ page: "sessions" })}>All sessions</Button>
          </Empty>
        </Card>
      )}
    </div>
  );
}

/** Keeping shown content mounted preserves its draft, focus and knowledge that the session was live. */
export function SessionPage({ id, pane = null, legacy }: Props) {
  const log = useLog(BigInt(id));
  const shown = useRef(false);
  const unknown = !shown.current && !S.roots.has(id);
  const known = !unknown || !!storedSession(id) || !!runOfSession(id) || (!log.loading && !log.error);
  useEffect(() => {
    if (legacy && known) replaceRoute({ page: "session", id, pane });
  }, [legacy, known, id, pane]);
  useTabTitle(unknown ? `#${id} · coagent` : null);
  if (unknown && log.error && !log.rows.length) return <UnreadSession id={id} log={log} legacy={legacy} />;
  if (unknown && log.loading) return <Loading text="Loading the conversation…" />;
  shown.current = true;
  return <RunContent id={id} pane={pane} log={log} />;
}

function RunContent({ id, pane = null, log }: Props & { log: ReturnType<typeof useLog> }) {
  const sessionId = BigInt(id);
  const { details, error: detailsError } = useDetails(log.ended || !!log.next);
  const stored = details?.find((d) => d.id === sessionId);
  const root = S.roots.get(id) ?? storedRoot(sessionId, stored);
  const ended = log.ended || !!log.next || !!stored?.killed;
  const live = S.roots.has(id) && !ended;
  const ownerId = root.runId || runOfSession(id);
  useEffect(() => {
    if (ownerId) emit();
  }, [ownerId]);
  const resting = !!ownerId && !!stored && !live && !ended;
  const { walk, error: runError, reread } = useRun(ownerId);
  const execution = walk?.executions.find((row) => row.sessionId === sessionId);
  const block = walk?.pipeline?.blocks.find(({ name }) => name === execution?.block);
  const blockEnded = !!execution && execution.state !== BlockState.RUNNING;
  const showingBlock = !!(walk?.run && execution);
  useRuntime(id, log.runtime);
  const state = live ? stateOf(root) : null;
  const working = state?.k === "working";
  const [atEnd, setAtEnd] = useState(false);
  const newest = log.rows.at(-1)?.id ?? 0n;
  const unreadAfter = useReadMark(id, newest, atEnd, log.loading);
  const items = useItems(id, log, unreadAfter);
  // Final inputs must settle accepted sends before unsent work moves to the replacement.
  useReplacement(id, log.next, live);
  const { status, error, busy } = useRunStatus(sessionId, working, live);
  const { subagents, error: subagentsError } = useSubagents(sessionId, busy, live, ended);
  const selected = selectionOf(pane, sessionId);
  const selectedHref = hrefOf({ page: "session", id, pane: selected });
  // A new object only for another choice: whoever reads the context is drawn again with it.
  const run = useMemo(() => ({ id, subagents, live, selected }), [id, subagents, live, selectedHref]);
  const addressed = pane?.kind === "call" ? callKey(pane.owner, pane.id) : "";
  const calls = useOpenCalls(addressed, () => go({ page: "session", id, pane: selected }));
  const { act: actOnModel, error: modelRefusal } = useAct();
  const question = useRunQuestion();
  useTabTitle(walk?.run && execution ? `${execution.block} · ${runTitle(walk.run)} · coagent` : null);

  return (
    <RunContext value={run}>
      <RunColumns
        head={(opened, toggle) => walk?.run && execution ? (
          <RunTop run={walk.run} inputs={walk.inputs} error={runError} reread={reread} treeOpened={opened} onTree={toggle} />
        ) : (
          <RunHead root={root} state={state} ended={ended} status={status} treeOpened={opened} onTree={toggle} resting={resting} />
        )}
        tree={
          <RunTree
            root={root}
            state={state}
            ended={ended}
            status={status}
            subagentsError={subagentsError}
            surround={walk && execution ? (children) => (
              <BlockTree walk={walk} shown={execution} beside={!!selected}>{children}</BlockTree>
            ) : undefined}
          />
        }
        facts={
          <RunFacts
            status={status}
            error={live ? error : detailsError ?? ""}
            live={live}
            ended={ended}
            resting={resting}
            details={stored}
          />
        }
      >
        <OpenCalls value={calls}>
          <div className={css.view} inert={!!selected}>
            {walk && execution ? (
              <BlockHead
                walk={walk}
                block={block}
                execution={execution}
                onAgain={reread}
                actions={
                  <>
                    {working || execution.state === BlockState.RUNNING ? (
                      <StopButton
                        root={root}
                        label="Stop this AI"
                        hint={!blockEnded && walk.run && isLive(walk.run)
                          ? "Stops this block, and the run with it unless another block still works"
                          : "Stop this AI. The session stays open."}
                      />
                    ) : null}
                    {state ? (
                      <>
                        <RunMenu root={root.runId ? root : { ...root, runId: ownerId }} onAsk={question.ask} />
                        <RunDialogs question={question} />
                      </>
                    ) : null}
                  </>
                }
              >
                {status ? <RunFigures status={status} /> : null}
              </BlockHead>
            ) : null}
            <Timeline items={items} log={log} working={working} covered={!!selected} onAtEnd={setAtEnd} />
            {blockEnded && !ended ? (
              <div className={css.viewFoot} data-no-anchor>This block has ended. The AI answers here, but the run does not go on.</div>
            ) : null}
            <Composer
              runId={id}
              newest={newest}
              live={live}
              ended={ended}
              working={working}
              refusal={modelRefusal && `The model was not changed: ${modelRefusal}`}
              settings={state ? <ModelSelect root={root} act={actOnModel} /> : null}
            />
            {ended && !showingBlock ? <SessionEnd root={root} next={log.next} /> : null}
          </div>
          {selected?.kind === "subagent" ? (
            <div key={selected.id} className={css.view}>
              <SubagentView id={selected.id} error={subagentsError} />
            </div>
          ) : null}
          {selected?.kind === "process" ? (
            <div key={selected.id} className={css.view}>
              <ProcessOutput sessionId={sessionId} id={selected.id} live={live} ended={ended} resting={resting} />
            </div>
          ) : null}
        </OpenCalls>
      </RunColumns>
    </RunContext>
  );
}
