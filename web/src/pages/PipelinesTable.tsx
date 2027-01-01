import { Anchor, Text } from "@mantine/core";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { dayWords, fullDate } from "../lib/format";
import type { Sort } from "../lib/listView";
import { runStatus } from "../lib/pipelineRuns";
import { P } from "../lib/pipelines";
import { projectName } from "../lib/projects";
import { hrefOf } from "../lib/route";
import { tsDate } from "../lib/store";
import { BlockStrip } from "../pipeline/BlockStrip";
import { RemovePipelineButton } from "../pipeline/RemovePipeline";
import { ScheduleNote } from "../pipeline/ScheduleFacts";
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
  const local = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const notes = schedules.flatMap(({ note, timeZone }) => {
    if (!note) return [];
    const zone = timeZone || "UTC";
    return zone === local ? note : `${zone}: ${note}`;
  });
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
      <ScheduleNote note={notes.join("\n")} truncate />
    </>
  );
}

const FACTS: Column<Pipeline>[] = [
  {
    title: "Blocks",
    width: 262,
    wide: "xl",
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
    width: 56,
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
      hold={{ view, current: (row) => listed.find(({ id }) => id === row.id) ?? row }}
      minWidth={740}
      columns={columns}
    />
  );
}
