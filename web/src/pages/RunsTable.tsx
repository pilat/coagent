import { Group, Text } from "@mantine/core";
import type { ReactNode } from "react";
import { RunStarter, type Run } from "../gen/coagent/v1/coagent_pb";
import type { Sort } from "../lib/listView";
import { isLive, progressWords, runStatus, runTitle, took } from "../lib/pipelineRuns";
import { hrefOf } from "../lib/route";
import { runNeeds } from "../lib/runLists";
import { tsDate } from "../lib/store";
import { StopButton } from "../run/StopButton";
import { PagedTable, RowName, type Column } from "../ui/DataTable";
import { ProjectLink } from "../ui/ProjectLink";
import { StatusBadge } from "../ui/StatusBadge";
import walk from "../pipeline/run/walk.module.css";
import { Tag } from "../ui/Values";
import css from "./pages.module.css";
import { When } from "./When";

const PAGE = 50;
const addressOf = ({ id }: Run) => hrefOf({ page: "run", id: String(id), pane: null });
const time = (at: Run["startedAt"]) => tsDate(at)?.getTime();

const NAME: Column<Run> = {
  title: "Run",
  sort: (run) => runTitle(run),
  cell: (run) => (
    <>
      <Group gap="xs" wrap="nowrap">
        {runNeeds(run) ? <span className={walk.news} title="Needs you" /> : null}
        <RowName href={addressOf(run)} name={runTitle(run)} />
        {run.startedBy === RunStarter.SCHEDULE ? <Tag>scheduled</Tag> : null}
      </Group>
      <Text className={css.preview} truncate title={progressWords(run)}>{progressWords(run)}</Text>
    </>
  ),
};

const PROJECT: Column<Run> = {
  title: "Project",
  width: "16%",
  sort: (run) => run.projectName,
  cell: (run) => <ProjectLink workDir={run.workDir} name={run.projectName} quiet />,
};

const FACTS: Column<Run>[] = [
  {
    title: "Pipeline",
    width: "16%",
    sort: (run) => run.pipelineName,
    cell: (run) => <Text size="sm" truncate title={run.pipelineName}>{run.pipelineName}</Text>,
  },
  { title: "State", width: 108, sort: ({ state }) => -state, cell: (run) => <StatusBadge {...runStatus(run)} /> },
  {
    title: "Started",
    right: true,
    width: 120,
    sort: (run) => time(run.startedAt),
    firstDesc: true,
    cell: (run) => <When at={tsDate(run.startedAt)} />,
  },
  {
    title: "Took",
    right: true,
    width: 86,
    wide: true,
    sort: (run) => run.startedAt ? (time(run.endedAt) ?? Date.now()) - time(run.startedAt)! : undefined,
    firstDesc: true,
    cell: (run) => <Text span size="sm" c="dimmed">{took(run)}</Text>,
  },
];

type Props = {
  runs: Run[];
  view: unknown;
  empty?: ReactNode;
  withProject: boolean;
  sort: Sort;
  onSort: (sort: Sort) => void;
  page: number;
  onPageChange: (page: number) => void;
  current: (row: Run) => Run;
  readStopped: (id: bigint) => Promise<void>;
};

export function RunsTable({ runs, view, empty, withProject, sort, onSort, page, onPageChange, current, readStopped }: Props) {
  const known = new Set(runs.map(({ id }) => id));
  const columns: Column<Run>[] = [
    NAME, ...(withProject ? [PROJECT] : []), ...FACTS,
    {
      title: "Actions",
      hideTitle: true,
      right: true,
      width: 68,
      cell: (run) => isLive(run) ? (
        <StopButton inRow runId={run.id} blocked={!known.has(run.id)} onStopped={() => void readStopped(run.id)} />
      ) : null,
    },
  ];
  return (
    <PagedTable
      rows={runs}
      rowKey={(run) => String(run.id)}
      rowHref={addressOf}
      sort={sort}
      onSort={onSort}
      hold={{ view, current }}
      empty={empty}
      minWidth={720}
      columns={columns}
      page={page}
      size={PAGE}
      onPageChange={onPageChange}
    />
  );
}
