import { Anchor, Group, Text } from "@mantine/core";
import { IconActivity } from "@tabler/icons-react";
import { useState } from "react";
import { previewLine } from "../lib/preview";
import { hrefOf } from "../lib/route";
import { runName, type Run } from "../lib/runs";
import { stateOf } from "../lib/store";
import { StateBadge } from "../run/StateBadge";
import { DataTable, Pager, type Column } from "../ui/DataTable";
import { ProjectLink } from "../ui/ProjectLink";
import { Empty } from "../ui/States";
import { Tag } from "../ui/Values";
import { Ago } from "./Ago";
import css from "./pages.module.css";

const PAGE = 50;

function RunName({ run }: { run: Run }) {
  const preview = previewLine(run.root?.latest);
  return (
    <>
      <Group gap="sm">
        <Anchor href={hrefOf({ page: "run", id: run.id, pane: null })} c="var(--ui-text)" fw={500} size="sm">
          {runName(run.id, run.title)}
        </Anchor>
        {run.root?.scheduled ? <Tag>scheduled</Tag> : null}
        {run.root?.orch ? <Tag>orchestrator</Tag> : null}
      </Group>
      {preview ? (
        <Text className={css.preview} lineClamp={1}>
          {preview}
        </Text>
      ) : null}
    </>
  );
}

const PROJECT: Column<Run> = {
  title: "Project",
  cell: (run) => <ProjectLink workDir={run.workDir} name={run.project} />,
};

const COLUMNS: Column<Run>[] = [
  { title: "State", width: 130, cell: (run) => <StateBadge state={run.root ? stateOf(run.root) : null} /> },
  {
    title: "Model",
    cell: (run) => (
      <Text span size="xs" ff="monospace" c="dimmed">
        {run.model}
      </Text>
    ),
  },
  { title: "Started", right: true, width: 90, cell: (run) => <Ago at={run.started} /> },
  { title: "Last activity", right: true, width: 120, cell: (run) => <Ago at={run.last} /> },
];

type Props = {
  runs: Run[];
  /** Whether an empty list means there are no runs, not that they are still being read. */
  known?: boolean;
  withProject?: boolean;
  page?: number;
  onPageChange?: (page: number) => void;
};

export function RunsTable({ runs, known = true, withProject = false, page, onPageChange }: Props) {
  const [local, setLocal] = useState(1);
  const pages = Math.max(1, Math.ceil(runs.length / PAGE));
  const shown = Math.min(page ?? local, pages);
  if (!runs.length) return known ? <Empty icon={IconActivity}>No runs here.</Empty> : null;
  return (
    <>
      <DataTable
        rows={runs.slice((shown - 1) * PAGE, shown * PAGE)}
        rowKey={(run) => run.id}
        minWidth={900}
        columns={[{ title: "Run", width: "34%", cell: (run) => <RunName run={run} /> }, ...(withProject ? [PROJECT] : []), ...COLUMNS]}
      />
      <Pager page={shown} size={PAGE} total={runs.length} onChange={onPageChange ?? setLocal} />
    </>
  );
}
