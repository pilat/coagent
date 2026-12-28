import { Anchor, Badge, Group, Pagination, Table, Text } from "@mantine/core";
import { useState } from "react";
import { hrefOf } from "../lib/route";
import type { Run } from "../lib/runs";
import { previewLine, stateOf, type StateKind } from "../lib/store";
import { Ago } from "./Ago";

const PAGE = 50;
const STATE_COLOR: Record<StateKind, string> = {
  working: "yellow",
  replied: "teal",
  blocked: "red",
  later: "violet",
  quiet: "gray",
};

function RunState({ run }: { run: Run }) {
  const state = run.root ? stateOf(run.root) : { k: "quiet" as const, word: "Ended" };
  return (
    <Badge variant="light" color={STATE_COLOR[state.k]}>
      {state.word}
    </Badge>
  );
}

function RunRow({ run, withProject }: { run: Run; withProject: boolean }) {
  return (
    <Table.Tr>
      <Table.Td>
        <Group gap="xs">
          <Anchor href={hrefOf({ page: "run", id: run.id, pane: null })}>{run.title || `Untitled #${run.id}`}</Anchor>
          {run.root?.scheduled ? <Badge variant="outline" color="gray">scheduled</Badge> : null}
          {run.root?.orch ? <Badge variant="outline" color="violet">orchestrator</Badge> : null}
        </Group>
        <Text size="sm" c="dimmed" lineClamp={1}>
          {previewLine(run.root?.latest)}
        </Text>
      </Table.Td>
      {withProject ? (
        <Table.Td>
          <Anchor href={hrefOf({ page: "project", workDir: run.workDir })} title={run.workDir}>
            {run.project}
          </Anchor>
        </Table.Td>
      ) : null}
      <Table.Td>
        <RunState run={run} />
      </Table.Td>
      <Table.Td>{run.model}</Table.Td>
      <Table.Td>
        <Ago at={run.started} />
      </Table.Td>
      <Table.Td>
        <Ago at={run.last} />
      </Table.Td>
    </Table.Tr>
  );
}

export function RunsTable({ runs, withProject = false, page, onPageChange }: {
  runs: Run[];
  withProject?: boolean;
  page?: number;
  onPageChange?: (page: number) => void;
}) {
  const [local, setLocal] = useState(1);
  const pages = Math.max(1, Math.ceil(runs.length / PAGE));
  const shown = Math.min(page ?? local, pages);
  return (
    <>
      <Table.ScrollContainer minWidth={700}>
        <Table highlightOnHover>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Run</Table.Th>
              {withProject ? <Table.Th>Project</Table.Th> : null}
              <Table.Th>State</Table.Th>
              <Table.Th>Model</Table.Th>
              <Table.Th>Started</Table.Th>
              <Table.Th>Last activity</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {runs.slice((shown - 1) * PAGE, shown * PAGE).map((run) => (
              <RunRow key={run.id} run={run} withProject={withProject} />
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {pages > 1 ? <Pagination total={pages} value={shown} onChange={onPageChange ?? setLocal} /> : null}
    </>
  );
}
