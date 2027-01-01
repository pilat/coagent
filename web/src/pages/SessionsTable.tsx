import { Anchor, Group, Text } from "@mantine/core";
import type { ReactNode } from "react";
import type { Sort } from "../lib/listView";
import { modelName } from "../lib/models";
import { previewLine } from "../lib/preview";
import { hrefOf } from "../lib/route";
import { sessionName, type SessionRow } from "../lib/sessionRows";
import { S, needs, stateOf, type StateKind } from "../lib/store";
import { RunDialogs, RunMenu, useRunQuestion } from "../run/RunActions";
import { StateBadge } from "../run/StateBadge";
import { StopButton } from "../run/StopButton";
import { DataTable, Pager, sortRows, type Column } from "../ui/DataTable";
import { ProjectLink } from "../ui/ProjectLink";
import ui from "../ui/ui.module.css";
import { Tag } from "../ui/Values";
import { Ago } from "./Ago";
import css from "./pages.module.css";

const PAGE = 50;

// What waits for the operator stands above what works, and that above what rests.
const URGENCY: Record<StateKind, number> = { blocked: 4, replied: 4, working: 3, later: 2, quiet: 1 };

function urgency({ root }: SessionRow): number {
  if (!root) return 0;
  return needs(root) ? URGENCY.blocked : URGENCY[stateOf(root).k];
}

function RunName({ run }: { run: SessionRow }) {
  const facts = [`#${run.id}`, previewLine(run.root?.latest)].filter(Boolean).join(" · ");
  return (
    <>
      <Group gap="sm" wrap="nowrap">
        <Anchor
          className={ui.opensRow}
          href={hrefOf({ page: "run", id: run.id, pane: null })}
          title={sessionName(run.id, run.title)}
          c="var(--ui-text)"
          fw={500}
          size="sm"
          truncate
        >
          {run.title || "Untitled"}
        </Anchor>
        {run.root?.scheduled && stateOf(run.root).k !== "later" ? <Tag>scheduled</Tag> : null}
        {run.root?.orch ? <Tag>orchestrator</Tag> : null}
      </Group>
      <Text className={css.preview} truncate>
        {facts}
      </Text>
    </>
  );
}

type RowProps = { run: SessionRow; onAsk: ReturnType<typeof useRunQuestion>["ask"] };

function RowActions({ run, onAsk }: RowProps) {
  const { root } = run;
  if (!root) return null;
  return (
    <Group gap={2} wrap="nowrap" justify="flex-end">
      {stateOf(root).k === "working" ? <StopButton root={root} inRow /> : null}
      <RunMenu root={root} onAsk={onAsk} inRow />
    </Group>
  );
}

const PROJECT: Column<SessionRow> = {
  title: "Project",
  width: "16%",
  sort: (run) => run.project.toLowerCase(),
  cell: (run) => <ProjectLink workDir={run.workDir} name={run.project} quiet />,
};

// Without a date a run has just started or is still ending: it counts as newest.
const time = (at: Date | null) => at?.getTime() ?? Infinity;

const STATE: Column<SessionRow> = {
  title: "State",
  width: 120,
  sort: urgency,
  cell: (run) => <StateBadge state={run.root ? stateOf(run.root) : null} />,
};

const MODEL_AND_START: Column<SessionRow>[] = [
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
];

const lastDate = (title: string): Column<SessionRow> => ({
  title,
  right: true,
  width: 124,
  sort: (run) => time(run.last),
  cell: (run) => <Ago at={run.last} />,
});

// An order by a column absent from this list falls back to its default.
const orderOf = (columns: Column<SessionRow>[], sort: Sort, ended: boolean): Sort =>
  columns.some(({ title }) => title === sort.by) ? sort : { by: ended ? "Ended" : "State", desc: true };

const current = (run: SessionRow): SessionRow => {
  const root = S.roots.get(run.id);
  if (!root) return { ...run, root };
  return {
    ...run,
    root,
    title: root.title,
    model: root.model,
    last: root.at ? new Date(root.at) : run.last,
  };
};

type Props = {
  runs: SessionRow[];
  ended?: boolean;
  view?: unknown;
  empty?: ReactNode;
  withProject?: boolean;
  sort: Sort;
  onSort: (sort: Sort) => void;
  page: number;
  onPageChange: (page: number) => void;
};

export function SessionsTable(props: Props) {
  const { runs, ended = false, view, empty, withProject = false, sort, onSort, page, onPageChange } = props;
  const question = useRunQuestion();
  const columns: Column<SessionRow>[] = [
    { title: "Run", sort: (run) => sessionName(run.id, run.title).toLowerCase(), cell: (run) => <RunName run={run} /> },
    ...(withProject ? [PROJECT] : []),
    ...(ended ? [] : [STATE]),
    ...MODEL_AND_START,
    lastDate(ended ? "Ended" : "Last activity"),
  ];
  if (!ended) {
    columns.push({
      title: "Actions",
      hideTitle: true,
      right: true,
      width: 88,
      cell: (run) => <RowActions run={run} onAsk={question.ask} />,
    });
  }
  const pages = Math.max(1, Math.ceil(runs.length / PAGE));
  const shown = Math.min(page, pages);
  const order = orderOf(columns, sort, ended);
  return (
    <>
      <DataTable
        rows={sortRows(runs, columns, order).slice((shown - 1) * PAGE, shown * PAGE)}
        rowKey={(run) => run.id}
        rowHref={(run) => hrefOf({ page: "run", id: run.id, pane: null })}
        sort={order}
        onSort={onSort}
        hold={{ view, current }}
        empty={empty}
        minWidth={700}
        columns={columns}
      />
      <RunDialogs question={question} />
      <Pager page={shown} size={PAGE} total={runs.length} onChange={onPageChange} />
    </>
  );
}
