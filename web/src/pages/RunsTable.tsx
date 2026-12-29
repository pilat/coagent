import { ActionIcon, Anchor, Group, Text, Tooltip } from "@mantine/core";
import { IconActivity, IconPlayerStopFilled } from "@tabler/icons-react";
import type { ReactNode } from "react";
import type { Sort } from "../lib/listView";
import { modelName } from "../lib/models";
import { previewLine } from "../lib/preview";
import { hrefOf } from "../lib/route";
import { runName, type Run } from "../lib/runs";
import { needs, stateOf, type StateKind } from "../lib/store";
import { RunDialogs, RunMenu, stopRun, useAct, useRunQuestion, type Act } from "../run/RunActions";
import { StateBadge } from "../run/StateBadge";
import { DataTable, Pager, sortRows, type Column } from "../ui/DataTable";
import { ProjectLink } from "../ui/ProjectLink";
import { Empty, ErrorNote } from "../ui/States";
import { Tag } from "../ui/Values";
import { Ago } from "./Ago";
import css from "./pages.module.css";

const PAGE = 50;

// What waits for the operator stands above what works, and that above what rests.
const URGENCY: Record<StateKind, number> = { blocked: 4, replied: 4, working: 3, later: 2, quiet: 1 };

function urgency({ root }: Run): number {
  if (!root) return 0;
  return needs(root) ? URGENCY.blocked : URGENCY[stateOf(root).k];
}

function RunName({ run }: { run: Run }) {
  const preview = previewLine(run.root?.latest);
  return (
    <>
      <Group gap="sm" wrap="nowrap">
        <Anchor
          href={hrefOf({ page: "run", id: run.id, pane: null })}
          title={runName(run.id, run.title)}
          c="var(--ui-text)"
          fw={500}
          size="sm"
          truncate
        >
          {runName(run.id, run.title)}
        </Anchor>
        {run.root?.scheduled && stateOf(run.root).k !== "later" ? <Tag>scheduled</Tag> : null}
        {run.root?.orch ? <Tag>orchestrator</Tag> : null}
      </Group>
      {preview ? (
        <Text className={css.preview} truncate>
          {preview}
        </Text>
      ) : null}
    </>
  );
}

type RowProps = { run: Run; act: Act; onAsk: ReturnType<typeof useRunQuestion>["ask"] };

function RowActions({ run, act, onAsk }: RowProps) {
  const { root } = run;
  if (!root) return null;
  return (
    <Group gap={2} wrap="nowrap" justify="flex-end">
      {stateOf(root).k === "working" ? (
        <Tooltip label="Stop">
          <ActionIcon
            c="red"
            size={26}
            aria-label="Stop"
            // The second click can hit the next run after the first leaves Working.
            onClick={(event) => event.detail <= 1 && void act(stopRun(root))}
          >
            <IconPlayerStopFilled size={14} />
          </ActionIcon>
        </Tooltip>
      ) : null}
      <RunMenu root={root} onAsk={onAsk} inRow />
    </Group>
  );
}

const PROJECT: Column<Run> = {
  title: "Project",
  width: "16%",
  sort: (run) => run.project.toLowerCase(),
  cell: (run) => <ProjectLink workDir={run.workDir} name={run.project} />,
};

// Without a date a run has just started or is still ending: it counts as newest.
const time = (at: Date | null) => at?.getTime() ?? Infinity;

const COLUMNS: Column<Run>[] = [
  {
    title: "State",
    width: 120,
    sort: urgency,
    cell: (run) => <StateBadge state={run.root ? stateOf(run.root) : null} />,
  },
  {
    title: "Model",
    width: "15%",
    wide: true,
    sort: (run) => modelName(run.model).toLowerCase(),
    cell: (run) => (
      <Text size="sm" c="dimmed" title={run.model} truncate>
        {modelName(run.model)}
      </Text>
    ),
  },
  {
    title: "Started",
    right: true,
    wide: true,
    width: 92,
    sort: (run) => time(run.started),
    cell: (run) => <Ago at={run.started} />,
  },
  {
    title: "Last activity",
    right: true,
    width: 124,
    sort: (run) => time(run.last),
    cell: (run) => <Ago at={run.last} />,
  },
];

type Props = {
  runs: Run[];
  empty?: ReactNode;
  withProject?: boolean;
  sort: Sort;
  onSort: (sort: Sort) => void;
  page: number;
  onPageChange: (page: number) => void;
};

export function RunsTable({ runs, empty, withProject = false, sort, onSort, page, onPageChange }: Props) {
  const { act, error } = useAct();
  const question = useRunQuestion();
  const columns: Column<Run>[] = [
    { title: "Run", sort: (run) => runName(run.id, run.title).toLowerCase(), cell: (run) => <RunName run={run} /> },
    ...(withProject ? [PROJECT] : []),
    ...COLUMNS,
  ];
  if (runs.some((run) => run.root)) {
    columns.push({
      title: "Actions",
      right: true,
      width: 88,
      cell: (run) => <RowActions run={run} act={act} onAsk={question.ask} />,
    });
  }
  const pages = Math.max(1, Math.ceil(runs.length / PAGE));
  const shown = Math.min(page, pages);
  return (
    <>
      {error ? <ErrorNote m={16}>{error}</ErrorNote> : null}
      {runs.length ? (
        <DataTable
          rows={sortRows(runs, columns, sort).slice((shown - 1) * PAGE, shown * PAGE)}
          rowKey={(run) => run.id}
          rowHref={(run) => hrefOf({ page: "run", id: run.id, pane: null })}
          sort={sort}
          onSort={onSort}
          minWidth={700}
          columns={columns}
        />
      ) : null}
      {!runs.length && empty ? <Empty icon={IconActivity}>{empty}</Empty> : null}
      <RunDialogs question={question} act={act} />
      <Pager page={shown} size={PAGE} total={runs.length} onChange={onPageChange} />
    </>
  );
}
