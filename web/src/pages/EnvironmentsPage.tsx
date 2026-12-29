import { Anchor, Code, Table, Text } from "@mantine/core";
import type { ListBoxesResponse } from "../gen/coagent/v1/coagent_pb";
import { projectBoxes, useBoxes } from "../lib/boxes";
import { projectList } from "../lib/projects";
import { hrefOf } from "../lib/route";
import { S } from "../lib/store";
import { BoxFacts } from "./BoxFacts";
import { PageFrame } from "./PageFrame";

export function BoxTable({ boxes }: { boxes: ListBoxesResponse }) {
  return (
    <Table.ScrollContainer minWidth={600}>
      <Table>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Project</Table.Th>
            <Table.Th>Box</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {projectBoxes(projectList(), boxes.boxes).map(({ workDir, name, box }) => (
            <Table.Tr key={workDir}>
              <Table.Td>
                <Anchor href={hrefOf({ page: "project", workDir })} title={workDir}>
                  {name}
                </Anchor>
              </Table.Td>
              <Table.Td>
                <BoxFacts box={box} newBoxImage={boxes.newBoxImage} />
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

export function EnvironmentsPage() {
  const { boxes, error } = useBoxes();
  return (
    <PageFrame
      title="Environments"
      error={error || S.error}
      loading={!boxes && !error}
      empty={null}
      actions={null}
    >
      {boxes ? (
        <>
          <Text>
            A project's runs work in its box, a Docker container. New boxes are created from{" "}
            <Code>{boxes.newBoxImage}</Code>; an existing box keeps its image.
          </Text>
          <BoxTable boxes={boxes} />
        </>
      ) : null}
    </PageFrame>
  );
}
