import { Badge, Code, Group, List, Text } from "@mantine/core";
import { BlockKind, StartCondition, type Block, type Pipeline } from "../gen/coagent/v1/coagent_pb";

const KIND: Record<BlockKind, string> = {
  [BlockKind.UNSPECIFIED]: "Unknown block",
  [BlockKind.AI]: "AI",
};
const START: Record<StartCondition, string> = {
  [StartCondition.UNSPECIFIED]: "unknown start",
  [StartCondition.RUN_STARTED]: "starts with the run",
};

function BlockLine({ block }: { block: Block }) {
  return (
    <Group gap="xs">
      <Badge variant="light">{KIND[block.kind]}</Badge>
      <Text size="sm">{START[block.startCondition]}</Text>
      {block.model ? <Code>{block.model}</Code> : <Text size="sm" c="dimmed">no model configured</Text>}
    </Group>
  );
}

/** A pipeline's blocks in the order they run. */
export function BlockList({ pipeline }: { pipeline?: Pipeline }) {
  return (
    <List type="ordered">
      {pipeline?.blocks.map((block, index) => (
        <List.Item key={index}>
          <BlockLine block={block} />
        </List.Item>
      ))}
    </List>
  );
}
