import { Alert, Box, Drawer, Stack, Tabs, Text } from "@mantine/core";
import { useMemo, useRef, useState } from "react";
import { go, type RunPane } from "../lib/route";
import { storedRoot, useDetails } from "../lib/runs";
import { S, stateOf } from "../lib/store";
import { CallView } from "../run/CallView";
import { Composer } from "../run/Composer";
import { ProcessList } from "../run/ProcessList";
import { ProcessOutput } from "../run/ProcessOutput";
import css from "../run/run.module.css";
import { RunContext } from "../run/RunContext";
import { RunFacts, useRunStatus } from "../run/RunFacts";
import { RunHead } from "../run/RunHead";
import { SubagentList } from "../run/SubagentList";
import { SubagentView } from "../run/SubagentView";
import { Timeline } from "../run/Timeline";
import { useLog } from "../run/useLog";
import { useItems, useReadMark, useReplacement, useRuntime } from "../run/useRunPage";
import { isActive, useSubagents } from "../run/useSubagents";

const PANE_TITLE = {
  subagent: "Subagent",
  process: "Background process",
  call: "Tool call",
};

type PaneProps = {
  sessionId: bigint;
  pane: RunPane;
  live: boolean;
  ended: boolean;
  subagentsError: string;
};

function Pane({ sessionId, pane, live, ended, subagentsError }: PaneProps) {
  let subagentId = "";
  if (pane.kind === "subagent") subagentId = pane.id;
  if (pane.kind === "call" && BigInt(pane.owner) !== sessionId) subagentId = pane.owner;
  return (
    <div className={css.paneLayers}>
      {subagentId ? (
        <div key={subagentId} className={css.paneLayer} inert={pane.kind === "call"}>
          <SubagentView id={subagentId} error={subagentsError} />
        </div>
      ) : null}
      {pane.kind === "process" ? (
        <div className={css.paneLayer}>
          <ProcessOutput
            key={pane.id}
            sessionId={sessionId}
            id={pane.id}
            live={live}
            ended={ended}
          />
        </div>
      ) : null}
      {pane.kind === "call" ? (
        <div className={css.paneLayer}>
          <CallView
            key={`${pane.owner}/${pane.id}`}
            owner={BigInt(pane.owner)}
            id={pane.id}
            live={live}
          />
        </div>
      ) : null}
    </div>
  );
}

type Props = {
  id: string;
  pane?: RunPane | null;
};

/** Keeping shown content mounted preserves its draft, focus and knowledge that the run was live. */
export function RunPage({ id, pane = null }: Props) {
  const log = useLog(BigInt(id));
  const shown = useRef(false);
  const unknown = !shown.current && !S.roots.has(id);
  if (log.loading && unknown) return <Text c="dimmed">Loading the conversation…</Text>;
  if (log.error && !log.rows.length && unknown) {
    return <Alert color="red" className={css.plain}>{log.error}</Alert>;
  }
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
  const [tab, setTab] = useState<string | null>("facts");
  const newest = log.rows.at(-1)?.id ?? 0n;
  const unreadAfter = useReadMark(id, newest, atEnd, log.loading);
  const items = useItems(id, log, unreadAfter);
  // Final inputs must settle accepted sends before unsent work moves to the replacement.
  useReplacement(id, log.next, live);
  const { status, error, busy } = useRunStatus(sessionId, working, live);
  const { subagents, error: subagentsError } = useSubagents(sessionId, busy, live, ended);
  const run = useMemo(() => ({ id, subagents, live }), [id, subagents, live]);

  const closePane = () => {
    const owner = pane?.kind === "call" ? pane.owner : "";
    const bySubagent = !!owner && BigInt(owner) !== sessionId;
    go({ page: "run", id, pane: bySubagent ? { kind: "subagent", id: owner } : null });
  };

  const active = subagents.filter(isActive).length;
  const processes = status?.backgroundProcesses.length ?? 0;
  return (
    <RunContext value={run}>
      <div className={css.page} data-beside={pane ? true : undefined}>
        <Stack flex={1} miw={0} gap="xs" className={css.conversation}>
          <RunHead root={root} state={state} ended={ended} />
          <Timeline
            items={items}
            log={log}
            working={working}
            onAtEnd={setAtEnd}
          />
          <Composer
            runId={id}
            newest={newest}
            live={live}
            ended={ended}
          />
        </Stack>
        <Box w={320} visibleFrom="md" className={css.facts}>
          <Tabs value={tab} onChange={setTab} keepMounted={false}>
            <Tabs.List>
              <Tabs.Tab value="facts">Status</Tabs.Tab>
              <Tabs.Tab value="subagents">Subagents{active ? ` ${active}` : ""}</Tabs.Tab>
              <Tabs.Tab value="processes">Processes{processes ? ` ${processes}` : ""}</Tabs.Tab>
            </Tabs.List>
            <Tabs.Panel pt="sm" value="facts">
              <RunFacts
                status={status}
                error={live ? error : detailsError ?? ""}
                live={live}
                ended={ended}
                details={stored}
              />
            </Tabs.Panel>
            <Tabs.Panel pt="sm" value="subagents">
              <SubagentList error={subagentsError} />
            </Tabs.Panel>
            <Tabs.Panel pt="sm" value="processes">
              <ProcessList sessionId={sessionId} status={status} ended={ended} />
            </Tabs.Panel>
          </Tabs>
        </Box>
      </div>
      <Drawer
        opened={!!pane}
        onClose={closePane}
        title={pane ? PANE_TITLE[pane.kind] : ""}
        position="right"
        size="30rem"
        withOverlay={false}
        lockScroll={false}
        trapFocus={false}
        classNames={{ content: css.pane, body: css.paneBody }}
      >
        {pane ? (
          <Pane
            sessionId={sessionId}
            pane={pane}
            live={live}
            ended={ended}
            subagentsError={subagentsError}
          />
        ) : null}
      </Drawer>
    </RunContext>
  );
}
