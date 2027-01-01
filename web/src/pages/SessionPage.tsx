import { Button } from "@mantine/core";
import { IconMessageOff } from "@tabler/icons-react";
import { useMemo, useRef, useState, type MouseEvent } from "react";
import { go, hrefOf, type RunPane } from "../lib/route";
import { storedRoot, useDetails } from "../lib/sessionRows";
import { S, stateOf } from "../lib/store";
import { useTabTitle } from "../lib/tabTitle";
import { Composer } from "../run/Composer";
import { LogError } from "../run/LogError";
import { ModelSelect } from "../run/ModelSelect";
import { ProcessOutput } from "../run/ProcessOutput";
import { useAct } from "../run/RunActions";
import { callKey, OpenCalls, useOpenCalls } from "../run/openCalls";
import css from "../run/run.module.css";
import { RunContext } from "../run/RunContext";
import { RunFacts, useRunStatus } from "../run/RunFacts";
import { RunBack, RunHead } from "../run/RunHead";
import { RunTree } from "../run/RunTree";
import { SubagentView } from "../run/SubagentView";
import { Timeline } from "../run/Timeline";
import { useLog } from "../run/useLog";
import { useItems, useReadMark, useReplacement, useRuntime } from "../run/useRunPage";
import { useSubagents } from "../run/useSubagents";
import { Card } from "../ui/Card";
import { Empty, Loading } from "../ui/States";
import { SessionEnd } from "./SessionEnd";

/** What the tree has chosen; a tool call is a detail of the conversation that made it. */
function selectionOf(pane: RunPane | null, sessionId: bigint): Exclude<RunPane, { kind: "call" }> | null {
  if (pane?.kind !== "call") return pane;
  return BigInt(pane.owner) === sessionId ? null : { kind: "subagent", id: pane.owner };
}

type Props = {
  id: string;
  pane?: RunPane | null;
};

/** An address whose conversation cannot be read: the daemon does not answer yet, or it has no such run. */
function NoRun({ id, log }: { id: string; log: ReturnType<typeof useLog> }) {
  return (
    <div className={css.page}>
      <RunBack />
      {log.loading ? (
        <LogError log={log} />
      ) : (
        <Card flush>
          <Empty icon={IconMessageOff}>
            <span title={log.error ?? undefined}>There is no run #{id}.</span>
            <Button component="a" variant="default" mt="md" href={hrefOf({ page: "runs" })}>
              All runs
            </Button>
          </Empty>
        </Card>
      )}
    </div>
  );
}

/** Keeping shown content mounted preserves its draft, focus and knowledge that the run was live. */
export function SessionPage({ id, pane = null }: Props) {
  const log = useLog(BigInt(id));
  const shown = useRef(false);
  const unknown = !shown.current && !S.roots.has(id);
  useTabTitle(unknown ? `#${id} · coagent` : null);
  if (unknown && log.error && !log.rows.length) return <NoRun id={id} log={log} />;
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
  const selectedHref = hrefOf({ page: "run", id, pane: selected });
  // A new object only for another choice: whoever reads the context is drawn again with it.
  const run = useMemo(() => ({ id, subagents, live, selected }), [id, subagents, live, selectedHref]);
  const addressed = pane?.kind === "call" ? callKey(pane.owner, pane.id) : "";
  const calls = useOpenCalls(addressed, () => go({ page: "run", id, pane: selected }));
  const { act: actOnModel, error: modelRefusal } = useAct();
  const [treeOpened, setTreeOpened] = useState(false);
  // A choice in the tree closes it again, also when it was chosen already.
  const closeTree = (e: MouseEvent) => {
    if ((e.target as Element).closest("a")) setTreeOpened(false);
  };

  return (
    <RunContext value={run}>
      <div className={css.page}>
        <RunHead
          root={root}
          state={state}
          ended={ended}
          status={status}
          treeOpened={treeOpened}
          onTree={() => setTreeOpened(!treeOpened)}
        />
        <div className={css.columns}>
          <div className={css.side} data-opened={treeOpened || undefined} onClick={closeTree}>
            <Card flush>
              <div className={css.treeOfRun}>
                <RunTree root={root} state={state} ended={ended} status={status} subagentsError={subagentsError} />
              </div>
              <div className={css.facts}>
                <RunFacts
                  status={status}
                  error={live ? error : detailsError ?? ""}
                  live={live}
                  ended={ended}
                  details={stored}
                />
              </div>
            </Card>
          </div>
          <Card flush className={css.views}>
            <OpenCalls value={calls}>
              <div className={css.view} inert={!!selected}>
                <Timeline items={items} log={log} working={working} covered={!!selected} onAtEnd={setAtEnd} />
                <Composer
                  runId={id}
                  newest={newest}
                  live={live}
                  ended={ended}
                  working={working}
                  refusal={modelRefusal && `The model was not changed: ${modelRefusal}`}
                  settings={state ? <ModelSelect root={root} act={actOnModel} /> : null}
                />
                {ended ? <SessionEnd root={root} next={log.next} /> : null}
              </div>
              {selected?.kind === "subagent" ? (
                <div key={selected.id} className={css.view}>
                  <SubagentView id={selected.id} error={subagentsError} />
                </div>
              ) : null}
              {selected?.kind === "process" ? (
                <div key={selected.id} className={css.view}>
                  <ProcessOutput sessionId={sessionId} id={selected.id} live={live} ended={ended} />
                </div>
              ) : null}
            </OpenCalls>
          </Card>
        </div>
      </div>
    </RunContext>
  );
}
