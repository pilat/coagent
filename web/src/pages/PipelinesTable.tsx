import { Anchor, Text } from "@mantine/core";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { dayWords, fullDate } from "../lib/format";
import type { Sort } from "../lib/listView";
import { runStatus } from "../lib/pipelineRuns";
import { chatChange, P } from "../lib/pipelines";
import { projectName } from "../lib/projects";
import { hrefOf } from "../lib/route";
import { tsDate } from "../lib/store";
import { BlockStrip } from "../pipeline/BlockStrip";
import { RemovePipelineButton } from "../pipeline/RemovePipeline";
import { ScheduleNote } from "../pipeline/ScheduleFacts";
import { DataTable, RowName, sortRows, type Column } from "../ui/DataTable";
import { ProjectLink } from "../ui/ProjectLink";
import { StatusBadge } from "../ui/StatusBadge";
import { NewRunButton } from "../pipeline/run/NewRun";
import css from "./pages.module.css";
import { When } from "./When";

const pageOf = ({ workDir, id }: Pipeline) => hrefOf({ page: "pipeline", workDir, id: String(id) });

const NAME: Column<Pipeline> = {
  title: "Pipeline",
  sort: ({ name }) => name.toLowerCase(),
  cell: (pipeline) => {
    const change = chatChange(pipeline);
    return (
      <>
        <RowName href={pageOf(pipeline)} name={pipeline.name} />
        {change ? <Text className={css.preview}>{change.did} by the project's chat{change.when ? `, ${change.when}` : ""}</Text> : null}
      </>
    );
  },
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
    <Anchor className={css.lastRun} href={hrefOf({ page: "run", id: String(lastRun.id), pane: null })} c="inherit">
      <StatusBadge {...runStatus(lastRun)} />
      <When at={tsDate(lastRun.startedAt)} />
    </Anchor>
  );
}

function nextStart({ schedules }: Pipeline): number | undefined {
  const times = schedules.flatMap(({ nextAt, paused }) =>
    paused ? [] : tsDate(nextAt)?.getTime() ?? [],
  );
  return times.length ? Math.min(...times) : undefined;
}

function NextStart(pipeline: Pipeline) {
  const { schedules } = pipeline;
  const at = nextStart(pipeline);
  const next = at === undefined ? null : new Date(at);
  const none = !schedules.length ? "By hand"
    : schedules.every(({ paused }) => paused) ? "Paused" : "Next start not known yet";
  const notes = schedules.map(({ note }) => note).filter(Boolean);
  return (
    <>
      <Text size="sm" c={next ? undefined : "dimmed"} title={next ? fullDate(next) : undefined}>
        {next ? (
          <>
            <span className={css.nextTime}>{dayWords(next)}</span>{" "}
            <small className={css.timeZone}>your time</small>
          </>
        ) : (
          none
        )}
      </Text>
      <ScheduleNote note={notes.join("\n")} />
    </>
  );
}

const FACTS: Column<Pipeline>[] = [
  {
    title: "Blocks",
    width: 262,
    className: css.pipelineBlocks,
    sort: ({ blocks }) => blocks.length,
    cell: (pipeline) => <BlockStrip pipeline={pipeline} />,
  },
  {
    title: "Last run",
    width: 216,
    sort: ({ lastRun }) => tsDate(lastRun?.startedAt)?.getTime() ?? 0,
    cell: (pipeline) => <LastRun {...pipeline} />,
  },
  {
    title: "Next start",
    width: 184,
    sort: nextStart,
    firstDesc: false,
    cell: (pipeline) => <NextStart {...pipeline} />,
  },
];

type Props = {
  pipelines: Pipeline[];
  withProject?: boolean;
  page?: { at: number; size: number };
  sort: Sort;
  onSort: (sort: Sort) => void;
  view?: unknown;
  listed?: Pipeline[];
  onRefresh?: () => void;
};

/** Pipelines with their blocks and the outcome of the last run. */
export function PipelinesTable(props: Props) {
  const { pipelines, withProject, page, sort, onSort, view, listed = P.pipelines, onRefresh } = props;
  const actions: Column<Pipeline> = {
    title: "Actions",
    hideTitle: true,
    right: true,
    width: 82,
    cell: (pipeline) => (
      <div className={css.pipelineActions}>
        <NewRunButton only={pipeline} inRow />
        <RemovePipelineButton pipeline={pipeline} onRefresh={onRefresh} />
      </div>
    ),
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
      hold={{ view, current: (row) => listed.find(({ id }) => id === row.id) ?? row }}
      minWidth={762}
      columns={columns}
    />
  );
}
