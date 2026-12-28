import { Anchor, Table, Text } from "@mantine/core";
import { hrefOf } from "../lib/route";
import { S } from "../lib/store";
import { BlockList } from "./BlockList";
import { PageFrame } from "./PageFrame";

export function PipelinesPage() {
  return (
    <PageFrame
      title="Pipelines"
      error={S.error}
      loading={!S.loaded && !S.error}
      empty={S.projects.length ? null : "No pipelines to show."}
      actions={null}
    >
      <Text>What a run of each project does. For now every project has the same pipeline, and it cannot be changed.</Text>
      <Table.ScrollContainer minWidth={600}>
        <Table>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Project</Table.Th>
              <Table.Th>Blocks</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {S.projects.map((project) => (
              <Table.Tr key={project.workDir}>
                <Table.Td>
                  <Anchor href={hrefOf({ page: "project", workDir: project.workDir })} title={project.workDir}>
                    {project.name}
                  </Anchor>
                </Table.Td>
                <Table.Td>
                  <BlockList pipeline={project.pipeline} />
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </PageFrame>
  );
}
