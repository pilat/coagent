import { Anchor, Text } from "@mantine/core";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import type { Sort } from "../lib/listView";
import { runStatus } from "../lib/pipelineRuns";
import { P } from "../lib/pipelines";
import { projectName } from "../lib/projects";
import { hrefOf } from "../lib/route";
import { tsDate } from "../lib/store";
import { BlockStrip } from "../pipeline/BlockStrip";
import { RemovePipelineButton } from "../pipeline/RemovePipeline";
import { DataTable, sortRows, type Column } from "../ui/DataTable";
import { ProjectLink } from "../ui/ProjectLink";
import { StatusBadge } from "../ui/StatusBadge";
import ui from "../ui/ui.module.css";
import css from "./pages.module.css";
import { When } from "./When";

const pageOf = ({ workDir, id }: Pipeline) => hrefOf({ page: "pipeline", workDir, id: String(id) });

const NAME: Column<Pipeline> = {
  title: "Pipeline",
  sort: ({ name }) => name.toLowerCase(),
  cell: (pipeline) => (
    <Anchor
      className={ui.opensRow}
      href={pageOf(pipeline)}
      title={pipeline.name}
      c="var(--ui-text)"
      fw={500}
      size="sm"
      display="block"
      truncate
    >
      {pipeline.name}
    </Anchor>
  ),
};

const PROJECT: Column<Pipeline> = {
  title: "Project",
  width: "17%",
  sort: ({ workDir }) => projectName(workDir).toLowerCase(),
  cell: ({ workDir }) => <ProjectLink workDir={workDir} name={projectName(workDir)} />,
};

function LastRun({ lastRun }: Pipeline) {
  if (!lastRun) return <Text size="sm" c="dimmed">Never</Text>;
  return (
    <span className={css.lastRun}>
      <StatusBadge {...runStatus(lastRun)} />
      <When at={tsDate(lastRun.startedAt)} />
    </span>
  );
}

const FACTS: Column<Pipeline>[] = [
  {
    title: "Blocks",
    width: 262,
    wide: true,
    sort: ({ blocks }) => blocks.length,
    cell: (pipeline) => <BlockStrip pipeline={pipeline} />,
  },
  {
    title: "Last run",
    width: 224,
    sort: ({ lastRun }) => tsDate(lastRun?.startedAt)?.getTime() ?? 0,
    cell: (pipeline) => <LastRun {...pipeline} />,
  },
];

type Props = {
  pipelines: Pipeline[];
  withProject?: boolean;
  page?: { at: number; size: number };
  sort: Sort;
  onSort: (sort: Sort) => void;
  view?: unknown;
  onRefresh?: () => void;
};

/** Pipelines with their blocks and the outcome of the last run. */
export function PipelinesTable({ pipelines, withProject, page, sort, onSort, view, onRefresh }: Props) {
  const actions: Column<Pipeline> = {
    title: "Actions",
    hideTitle: true,
    right: true,
    width: 84,
    cell: (pipeline) => <RemovePipelineButton pipeline={pipeline} onRefresh={onRefresh} />,
  };
  const columns = [NAME, ...(withProject ? [PROJECT] : []), ...FACTS, actions];
  const sorted = sortRows(pipelines, columns, sort);
  return (
    <DataTable
      rows={page ? sorted.slice((page.at - 1) * page.size, page.at * page.size) : sorted}
      rowKey={({ id }) => String(id)}
      rowHref={pageOf}
      sort={sort}
      onSort={onSort}
      hold={{ view, current: (row) => P.pipelines.find(({ id }) => id === row.id) ?? row }}
      minWidth={740}
      columns={columns}
    />
  );
}
