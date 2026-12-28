import { Anchor, Badge, Group, Table, Text, TextInput } from "@mantine/core";
import { useState } from "react";
import type { Project } from "../gen/coagent/v1/coagent_pb";
import { projectList } from "../lib/projects";
import { hrefOf } from "../lib/route";
import { listRuns } from "../lib/runs";
import { S, stateOf, tsDate } from "../lib/store";
import { Ago } from "./Ago";
import { NewRunButton } from "./NewRun";
import { PageFrame } from "./PageFrame";

function ProjectRow({ project }: { project: Project }) {
  const live = listRuns([], "live", project.workDir);
  const working = live.filter((run) => run.root && stateOf(run.root).k === "working").length;
  return (
    <Table.Tr>
      <Table.Td>
        <Group gap="xs">
          <Anchor href={hrefOf({ page: "project", workDir: project.workDir })}>{project.name}</Anchor>
          {project.temporary ? <Badge variant="light" color="gray">temporary</Badge> : null}
        </Group>
      </Table.Td>
      <Table.Td>
        <Text size="sm" ff="monospace" c="dimmed">
          {project.workDir}
        </Text>
      </Table.Td>
      <Table.Td>{live.length}</Table.Td>
      <Table.Td>{working}</Table.Td>
      <Table.Td>
        <Ago at={tsDate(project.lastActivity)} />
      </Table.Td>
    </Table.Tr>
  );
}

export function ProjectsPage() {
  const [text, setText] = useState("");
  const wanted = text.trim().toLowerCase();
  const shown = projectList().filter((p) => `${p.name} ${p.workDir}`.toLowerCase().includes(wanted));
  return (
    <PageFrame
      title="Projects"
      error={S.error}
      loading={!S.loaded && !S.error}
      empty={shown.length ? null : "No projects here. A run in a folder makes it one."}
      actions={
        <>
          <TextInput
            aria-label="Filter by name or folder"
            placeholder="Filter"
            value={text}
            onChange={(e) => setText(e.currentTarget.value)}
          />
          <NewRunButton label="New project" place={{ kind: "new", value: "" }} />
        </>
      }
    >
      <Table.ScrollContainer minWidth={600}>
        <Table highlightOnHover>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Project</Table.Th>
              <Table.Th>Folder</Table.Th>
              <Table.Th>Live runs</Table.Th>
              <Table.Th>Working</Table.Th>
              <Table.Th>Last activity</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {shown.map((p) => (
              <ProjectRow key={p.workDir} project={p} />
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </PageFrame>
  );
}
