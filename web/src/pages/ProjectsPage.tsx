import { Group, Text } from "@mantine/core";
import { IconFolders } from "@tabler/icons-react";
import { useState } from "react";
import type { Project } from "../gen/coagent/v1/coagent_pb";
import { projectList } from "../lib/projects";
import { listRuns } from "../lib/runs";
import { S, stateOf, tsDate } from "../lib/store";
import { Card } from "../ui/Card";
import { DataTable } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { SearchInput } from "../ui/SearchInput";
import { Empty, Loading } from "../ui/States";
import { Tag } from "../ui/Values";
import { Ago } from "./Ago";
import { NewRunButton } from "./NewRun";

type Row = { project: Project; live: number; working: number };

function rowOf(project: Project): Row {
  const live = listRuns([], "live", project.workDir);
  const working = live.filter((run) => run.root && stateOf(run.root).k === "working").length;
  return { project, live: live.length, working };
}

function ProjectTable({ projects }: { projects: Project[] }) {
  if (!projects.length) return <Empty icon={IconFolders}>No projects here. A run in a folder makes it one.</Empty>;
  return (
    <DataTable<Row>
      rows={projects.map(rowOf)}
      rowKey={({ project }) => project.workDir}
      minWidth={760}
      columns={[
        {
          title: "Project",
          cell: ({ project }) => (
            <Group gap="sm" wrap="nowrap">
              <ProjectLink workDir={project.workDir} name={project.name} />
              {project.temporary ? <Tag>temporary</Tag> : null}
            </Group>
          ),
        },
        {
          title: "Folder",
          cell: ({ project }) => (
            <Text span size="xs" ff="monospace" c="dimmed">
              {project.workDir}
            </Text>
          ),
        },
        { title: "Live runs", right: true, width: 110, cell: ({ live }) => live },
        { title: "Working", right: true, width: 110, cell: ({ working }) => working },
        {
          title: "Last activity",
          right: true,
          width: 130,
          cell: ({ project }) => <Ago at={tsDate(project.lastActivity)} />,
        },
      ]}
    />
  );
}

export function ProjectsPage() {
  const [text, setText] = useState("");
  const wanted = text.trim().toLowerCase();
  const shown = projectList().filter((p) => `${p.name} ${p.workDir}`.toLowerCase().includes(wanted));
  const known = shown.length > 0 || (S.loaded && !S.error);
  return (
    <Page
      title="Projects"
      description="Each folder a run has worked in, with its pipeline and its box."
      error={S.error}
      actions={<NewRunButton label="New project" place={{ kind: "new", value: "" }} />}
    >
      <Card
        flush
        toolbar={
          <SearchInput
            label="Filter by name or folder"
            placeholder="Filter by name or folder"
            value={text}
            onChange={setText}
          />
        }
      >
        {known ? <ProjectTable projects={shown} /> : null}
        {!known && !S.error ? <Loading /> : null}
      </Card>
    </Page>
  );
}
