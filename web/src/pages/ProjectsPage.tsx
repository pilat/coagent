import { ActionIcon, Group, Text, Tooltip } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconFolders, IconPlus } from "@tabler/icons-react";
import { useState } from "react";
import type { Project } from "../gen/coagent/v1/coagent_pb";
import { useListView } from "../lib/listView";
import { projectList, runsOfProject, type ProjectRuns } from "../lib/projects";
import { hrefOf } from "../lib/route";
import type { RunPlace } from "../lib/startRun";
import { S, tsDate } from "../lib/store";
import { Card } from "../ui/Card";
import { DataTable, sortRows, type Column } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { Empty, Loading } from "../ui/States";
import { Tag } from "../ui/Values";
import { Ago } from "./Ago";
import { NewRunButton, NewRunForm } from "./NewRun";
import css from "./pages.module.css";
import { ProjectState } from "./ProjectState";

type Filter = "all" | keyof ProjectRuns;
type Row = { project: Project; runs: ProjectRuns };

const FILTERS: { value: Filter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "live", label: "Live" },
  { value: "working", label: "Working" },
  { value: "needs", label: "Needs you" },
];

const COLUMNS: Column<Row>[] = [
  {
    title: "Project",
    sort: ({ project }) => project.name.toLowerCase(),
    cell: ({ project }) => (
      <>
        <Group gap="sm" wrap="nowrap" miw={0}>
          <ProjectLink workDir={project.workDir} name={project.name} />
          {project.temporary ? <Tag>temporary</Tag> : null}
        </Group>
        <Text className={css.folder} truncate>
          {project.workDir}
        </Text>
      </>
    ),
  },
  {
    title: "State",
    width: 230,
    // What waits for the operator stands above what works.
    sort: ({ runs }) => Number(runs.needs > 0) * 2 + Number(runs.working > 0),
    cell: ({ runs }) => (
      <Group gap={6} wrap="nowrap">
        <ProjectState runs={runs} />
        {!runs.needs && !runs.working ? <Text span size="sm" c="dimmed">–</Text> : null}
      </Group>
    ),
  },
  { title: "Live runs", right: true, width: 110, sort: ({ runs }) => runs.live, cell: ({ runs }) => runs.live },
  {
    title: "Last activity",
    right: true,
    width: 130,
    sort: ({ project }) => tsDate(project.lastActivity)?.getTime() ?? 0,
    cell: ({ project }) => <Ago at={tsDate(project.lastActivity)} />,
  },
];

const actions = (onNewRun: (workDir: string) => void): Column<Row> => ({
  title: "Actions",
  right: true,
  width: 88,
  cell: ({ project }) => (
    <Tooltip label={`New run in ${project.name}`}>
      <ActionIcon size={26} aria-label={`New run in ${project.name}`} onClick={() => onNewRun(project.workDir)}>
        <IconPlus size={16} stroke={1.5} />
      </ActionIcon>
    </Tooltip>
  ),
});

export function ProjectsPage() {
  const [{ filter, text, sort }, show] = useListView<Filter>("projects", {
    filter: "all",
    text: "",
    sort: { by: "Last activity", desc: true },
    page: 1,
  });
  // The form belongs to the page and not to a row, which can leave the list while it is open.
  const [place, setPlace] = useState<RunPlace>({ kind: "project", value: "" });
  const [opened, panel] = useDisclosure();
  const newRunIn = (workDir: string) => {
    setPlace({ kind: "project", value: workDir });
    panel.open();
  };
  const wanted = text.trim().toLowerCase();
  const found: Row[] = projectList()
    .filter((project) => `${project.name} ${project.workDir}`.toLowerCase().includes(wanted))
    .map((project) => ({ project, runs: runsOfProject(project.workDir) }));
  const rowsOf = (value: Filter) => (value === "all" ? found : found.filter(({ runs }) => runs[value] > 0));
  const rows = rowsOf(filter);
  const known = found.length > 0 || (S.loaded && !S.error);
  const none = wanted || filter !== "all" ? "No projects match." : "No projects here. A run in a folder makes it one.";
  return (
    <Page
      title="Projects"
      description="Each project's folder, state and live runs."
      error={S.error}
      actions={<NewRunButton label="New project" place={{ kind: "new", value: "" }} />}
    >
      <Card
        flush
        toolbar={
          <>
            <SearchInput
              label="Search by name or folder"
              placeholder="Search name or folder"
              value={text}
              onChange={(next) => show({ text: next })}
            />
            <StateFilter
              options={FILTERS.map((option) => ({ ...option, count: S.loaded ? rowsOf(option.value).length : undefined }))}
              value={filter}
              onChange={(next) => show({ filter: next })}
            />
          </>
        }
      >
        {rows.length ? (
          <DataTable
            rows={sortRows(rows, COLUMNS, sort)}
            rowKey={({ project }) => project.workDir}
            rowHref={({ project }) => hrefOf({ page: "project", workDir: project.workDir, tab: "runs" })}
            sort={sort}
            onSort={(next) => show({ sort: next })}
            minWidth={700}
            columns={[...COLUMNS, actions(newRunIn)]}
          />
        ) : null}
        {known && !rows.length ? <Empty icon={IconFolders}>{none}</Empty> : null}
        {!known && !S.error ? <Loading /> : null}
      </Card>
      <NewRunForm place={place} onPlace={setPlace} opened={opened} onClose={panel.close} />
    </Page>
  );
}
