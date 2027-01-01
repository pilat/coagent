import { Button } from "@mantine/core";
import { IconMessageOff } from "@tabler/icons-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { BlockState, OutputKind, OutputType } from "../gen/coagent/v1/coagent_pb";
import { isLive, runTitle } from "../lib/pipelineRuns";
import { shownRoute } from "../lib/projectChat";
import { go, hrefOf, replaceRoute, type RunPane } from "../lib/route";
import { storedRoot, storedSession, useDetails } from "../lib/sessionRows";
import { emit, localMsgs, S, stateOf } from "../lib/store";
import { useTabTitle } from "../lib/tabTitle";
import { BlockHead } from "../pipeline/run/BlockHead";
import { BlockTree } from "../pipeline/run/BlockTree";
import { RunTop } from "../pipeline/run/RunTop";
import { runOfSession, useRun } from "../pipeline/run/useRun";
import { ChatHead } from "../run/ChatHead";
import { Composer } from "../run/Composer";
import { LogError } from "../run/LogError";
import { ModelSelect } from "../run/ModelSelect";
import { ProcessOutput } from "../run/ProcessOutput";
import { RunDialogs, RunMenu, useAct, useRunQuestion } from "../run/RunActions";
import { callKey, OpenCalls, useOpenCalls } from "../run/openCalls";
import css from "../run/run.module.css";
import { RunContext, viewRoute } from "../run/RunContext";
import { RunColumns } from "../run/RunColumns";
import { RunFacts, useRunStatus } from "../run/RunFacts";
import { RunBack, RunFigures, RunHead } from "../run/RunHead";
import { RunTree } from "../run/RunTree";
import { StopButton } from "../run/StopButton";
import { SubagentView } from "../run/SubagentView";
import { Timeline } from "../run/Timeline";
import { useLog, type Log } from "../run/useLog";
import { useItems, useReadMark, useReplacement, useRuntime } from "../run/useRunPage";
import { useSubagents } from "../run/useSubagents";
import { Card } from "../ui/Card";
import { Empty, Loading, ReadError } from "../ui/States";
import { ChatIntro } from "./ChatIntro";
import { SessionEnd } from "./SessionEnd";

/** What the tree has chosen; a tool call is a detail of the conversation that made it. */
function selectionOf(pane: RunPane | null, sessionId: bigint): Exclude<RunPane, { kind: "call" }> | null {
  if (pane?.kind !== "call") return pane;
  return BigInt(pane.owner) === sessionId ? null : { kind: "subagent", id: pane.owner };
}

function isUntouchedChat(id: string, log: Log) {
  return !log.inputs.length && !localMsgs(id).length && log.rows.every(({ type, kind, signalRunId }) =>
    !signalRunId && (type === OutputType.SESSION_OPENED || type === OutputType.SESSION_REPLACED ||
      type === OutputType.SESSION_CLOSED || kind === OutputKind.NOTICE));
}

type Props = {
  id: string;
  pane?: RunPane | null;
  legacy?: boolean;
  chat?: { workDir: string; onNext: (id: string) => void; onNew: () => void };
};

function UnreadSession({ id, log, legacy, inTab }: {
  id: string; log: ReturnType<typeof useLog>; legacy?: boolean; inTab: boolean;
}) {
  return (
    <div className={inTab ? css.inTab : css.page}>
      {inTab ? null : <RunBack />}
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
export function SessionPage({ id, pane = null, legacy, chat }: Props) {
  const log = useLog(BigInt(id));
  const shown = useRef(false);
  const unknown = !shown.current && !S.roots.has(id);
  const known = !unknown || !!storedSession(id) || !!runOfSession(id) || (!log.loading && !log.error);
  useEffect(() => {
    if (legacy && known) replaceRoute(shownRoute({ page: "session", id, pane }));
  }, [legacy, known, id, pane]);
  useTabTitle(unknown && !chat ? `#${id} · coagent` : null);
  const waiting = unknown || (!!chat && !shown.current);
  if (waiting && log.error && !log.rows.length) return <UnreadSession id={id} log={log} legacy={legacy} inTab={!!chat} />;
  if (waiting && log.loading) return <Loading text="Loading the conversation…" />;
  shown.current = true;
  return <RunContent id={id} pane={pane} chat={chat} log={log} />;
}

function RunContent({ id, pane = null, chat, log }: Props & { log: ReturnType<typeof useLog> }) {
  const sessionId = BigInt(id);
  const { details, error: detailsError } = useDetails(log.ended || !!log.next);
  const stored = details?.find((d) => d.id === sessionId);
  const root = S.roots.get(id) ?? storedRoot(sessionId, stored);
  const ended = log.ended || !!log.next || !!stored?.killed;
  const live = (S.roots.has(id) || !!chat) && !ended;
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
  const untouched = !!chat && !ended && isUntouchedChat(id, log);
  const showIntro = !!chat && untouched && !pane && !log.loading && !log.error;
  const [atEnd, setAtEnd] = useState(false);
  const newest = log.rows.at(-1)?.id ?? 0n;
  const unreadAfter = useReadMark(id, newest, atEnd, log.loading, showIntro);
  const items = useItems(id, log, unreadAfter);
  // Final inputs must settle accepted sends before unsent work moves to the replacement.
  useReplacement(id, log.next, live || !!chat, chat?.onNext);
  const { status, error, busy } = useRunStatus(sessionId, working, live && !untouched);
  const { subagents, error: subagentsError } = useSubagents(untouched ? 0n : sessionId, busy, live && !untouched, ended);
  const selected = selectionOf(pane, sessionId);
  const chatDir = chat?.workDir;
  const selectedRoute = viewRoute({ id, chatDir }, selected);
  // A new object only for another choice: whoever reads the context is drawn again with it.
  const run = useMemo(() => ({ id, chatDir, subagents, live, selected }), [id, chatDir, subagents, live, hrefOf(selectedRoute)]);
  const addressed = pane?.kind === "call" ? callKey(pane.owner, pane.id) : "";
  const calls = useOpenCalls(addressed, () => go(selectedRoute));
  const { act: actOnModel, error: modelRefusal } = useAct();
  const question = useRunQuestion();
  const [picked, pick] = useState<{ text: string }>();
  useTabTitle(walk?.run && execution ? `${execution.block} · ${runTitle(walk.run)} · coagent` : null);

  return (
    <RunContext value={run}>
      <RunColumns
        inTab={!!chat}
        head={(opened, toggle) => chat ? untouched ? null : (
          <ChatHead root={root} state={state} status={status} treeOpened={opened} onTree={toggle} />
        ) : walk?.run && execution ? (
          <RunTop run={walk.run} inputs={walk.inputs} error={runError} reread={reread} treeOpened={opened} onTree={toggle} />
        ) : (
          <RunHead root={root} state={state} ended={ended} status={status} treeOpened={opened} onTree={toggle} resting={resting} />
        )}
        tree={!untouched ? (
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
        ) : null}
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
            {showIntro ? (
              <ChatIntro workDir={chat.workDir} onPick={(text) => pick({ text })} />
            ) : <Timeline items={items} log={log} working={working} covered={!!selected} onAtEnd={setAtEnd} />}
            {blockEnded && !ended ? (
              <div className={css.viewFoot} data-no-anchor>This block has ended. The AI answers here, but the run does not go on.</div>
            ) : null}
            <Composer
              runId={id}
              newest={newest}
              live={live}
              ended={ended}
              working={working}
              question={picked}
              untouched={untouched}
              refusal={modelRefusal && `The model was not changed: ${modelRefusal}`}
              settings={state ? <ModelSelect root={root} act={actOnModel} /> : null}
            />
            {ended && !showingBlock ? <SessionEnd root={root} next={log.next} onNewChat={chat?.onNew} /> : null}
          </div>
          {selected?.kind === "subagent" ? (
            <div key={selected.id} className={css.view}>
              <SubagentView id={selected.id} error={untouched ? "The chat has no subagents yet." : subagentsError} />
            </div>
          ) : null}
          {selected?.kind === "process" ? (
            <div key={selected.id} className={css.view}>
              <ProcessOutput sessionId={sessionId} id={selected.id} live={live && !untouched} ended={ended} resting={resting || untouched} />
            </div>
          ) : null}
        </OpenCalls>
      </RunColumns>
    </RunContext>
  );
}
