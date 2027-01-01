import { Button, Group, Text } from "@mantine/core";
import { IconFolders } from "@tabler/icons-react";
import type { ReactNode } from "react";
import type { Project } from "../gen/coagent/v1/coagent_pb";
import { useListView } from "../lib/listView";
import { projectList, runsOfProject, type ProjectRuns } from "../lib/projects";
import { hrefOf } from "../lib/route";
import { S, loadAll, tsDate } from "../lib/store";
import { Card } from "../ui/Card";
import { DataTable, sortRows, type Column } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { Empty, Loading } from "../ui/States";
import { FolderPath, Tag } from "../ui/Values";
import { Ago } from "./Ago";
import { useNewProject } from "./NewProject";
import { PlusButton, useNewSession } from "./NewSession";
import css from "./pages.module.css";
import { ProjectState } from "./ProjectState";

type Filter = "all" | keyof ProjectRuns;
type Row = { project: Project; runs: ProjectRuns };

const FILTERS: { value: Filter; label: string; none: string }[] = [
  { value: "all", label: "All", none: "No projects yet. Start a run in a folder and it becomes a project." },
  { value: "live", label: "Live", none: "No project has live runs." },
  { value: "working", label: "Working", none: "No project has a working run." },
  { value: "needs", label: "Needs you", none: "No project needs you." },
];

const COLUMNS: Column<Row>[] = [
  {
    title: "Project",
    sort: ({ project }) => project.name.toLowerCase(),
    cell: ({ project }) => (
      <>
        <Group gap="sm" wrap="nowrap" miw={0}>
          <ProjectLink workDir={project.workDir} name={project.name} opensRow />
          {project.temporary ? <Tag>temporary</Tag> : null}
        </Group>
        <Text component="div" className={css.folder}>
          <FolderPath>{project.workDir}</FolderPath>
        </Text>
      </>
    ),
  },
  {
    title: "State",
    width: 200,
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

const actions = (onNewSession: (workDir: string) => void): Column<Row> => ({
  title: "Actions",
  hideTitle: true,
  right: true,
  width: 104,
  cell: ({ project }) => (
    <Button
      variant="subtle"
      size="compact-xs"
      aria-label={`New run in ${project.name}`}
      onClick={() => onNewSession(project.workDir)}
    >
      New run
    </Button>
  ),
});

const current = ({ project }: Row): Row => ({ project, runs: runsOfProject(project.workDir) });

type NoProjectsProps = {
  filter: Filter;
  text: string;
  count: number;
  onNewProject: () => void;
  onShow: (change: { filter: Filter } | { text: string }) => void;
};

function NoProjects({ filter, text, count, onNewProject, onShow }: NoProjectsProps) {
  const elsewhere = filter !== "all" && count > 0;
  const noMatch = elsewhere ? "No projects under this filter match" : "No projects match";
  const none = FILTERS.find(({ value }) => value === filter)?.none ?? "";
  const words = text ? `${noMatch} “${text}”.` : none;
  let action: ReactNode = <PlusButton label="New project" onClick={onNewProject} />;
  if (elsewhere) {
    action = (
      <Button variant="default" onClick={() => onShow({ filter: "all" })}>
        {count === 1 ? "Show 1 project" : `Show ${count} projects`}
      </Button>
    );
  } else if (text) {
    action = (
      <Button variant="default" onClick={() => onShow({ text: "" })}>
        Clear the search
      </Button>
    );
  }
  return (
    <Empty icon={IconFolders} action={action}>
      {words}
    </Empty>
  );
}

export function ProjectsPage() {
  const [view, show] = useListView<Filter>("projects", {
    filter: "all",
    text: "",
    sort: { by: "Last activity", desc: true },
    page: 1,
  });
  const { filter, text, sort } = view;
  const newSession = useNewSession({ kind: "project", value: "" });
  const newProject = useNewProject();
  const wanted = text.trim().toLowerCase();
  const found: Row[] = projectList()
    .filter((project) => `${project.name} ${project.workDir}`.toLowerCase().includes(wanted))
    .map((project) => ({ project, runs: runsOfProject(project.workDir) }));
  const rowsOf = (value: Filter) => (value === "all" ? found : found.filter(({ runs }) => runs[value] > 0));
  const rows = rowsOf(filter);
  const known = S.loaded || found.length > 0;
  const newProjectButton = <PlusButton label="New project" onClick={() => newProject.open()} />;
  return (
    <Page
      title="Projects"
      description="Folders the agent has worked in. Open one for its runs and environment."
      failed={S.error ? { what: "the projects", reason: S.error, onRetry: () => void loadAll() } : null}
      actions={newProjectButton}
    >
      {S.loaded || !S.error ? (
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
          <DataTable
            rows={sortRows(rows, COLUMNS, sort)}
            rowKey={({ project }) => project.workDir}
            rowHref={({ project }) => hrefOf({ page: "project", workDir: project.workDir, tab: "runs" })}
            sort={sort}
            onSort={(order) => show({ sort: order })}
            hold={{ view, current }}
            empty={known ? (
              <NoProjects
                filter={filter}
                text={text.trim()}
                count={found.length}
                onNewProject={() => newProject.open()}
                onShow={show}
              />
            ) : <Loading />}
            minWidth={700}
            columns={[...COLUMNS, actions((workDir) => newSession.open({ kind: "project", value: workDir }))]}
          />
        </Card>
      ) : null}
      {newSession.form}
      {newProject.form}
    </Page>
  );
}
