import { Badge, Code, Group, List, Text } from "@mantine/core";
import { BlockKind, StartCondition, type Block, type Pipeline } from "../gen/coagent/v1/coagent_pb";

function BlockLine({ block }: { block: Block }) {
  return (
    <Group gap="xs">
      <Badge variant="light">
        {block.kind === BlockKind.AI ? "AI" : `Unknown block ${block.kind}`}
      </Badge>
      <Text size="sm">
        {block.startCondition === StartCondition.RUN_STARTED
          ? "starts with the run"
          : `unknown start ${block.startCondition}`}
      </Text>
      {block.kind === BlockKind.AI ? (
        block.model ? (
          <Text size="sm">
            default model <Code>{block.model}</Code>
          </Text>
        ) : (
          <Text size="sm" c="dimmed">
            no model configured
          </Text>
        )
      ) : null}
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
