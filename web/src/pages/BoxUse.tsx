import { Anchor, Group, Text } from "@mantine/core";
import type { ProjectBox } from "../lib/boxes";
import { pipelinesKnown, pipelinesOf } from "../lib/pipelines";
import { hrefOf } from "../lib/route";
import type { PipelinesRead } from "../lib/usePipelines";

export function BoxUse({ row, read }: { row: ProjectBox; read?: PipelinesRead }) {
  const known = read?.known(row.workDir) ?? pipelinesKnown(row.workDir);
  if (!known) return null;
  const pipelines = pipelinesOf(row.workDir, read?.pipelines).filter(({ image }) => image === row.image);
  if (row.image && !pipelines.length) return <Text size="sm" c="dimmed">No pipeline</Text>;
  const uses = pipelines.map(({ id, name, workDir }) => (
    <Anchor key={String(id)} size="sm" href={hrefOf({ page: "pipeline", workDir, id: String(id) })}>
      {name}
    </Anchor>
  ));
  if (!row.image) uses.unshift(<Text span size="sm" key="sessions">Sessions</Text>);
  return (
    <Group gap="0.3em">
      {uses.map((use, index) => (
        <Text span size="sm" key={use.key} style={{ minWidth: 0, overflowWrap: "anywhere" }}>
          {use}
          {index < uses.length - 1 ? <Text span size="sm" c="dimmed">,</Text> : null}
        </Text>
      ))}
    </Group>
  );
}
