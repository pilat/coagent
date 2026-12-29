import { Group, Text } from "@mantine/core";
import { IconSparkles } from "@tabler/icons-react";
import { BlockKind, StartCondition, type Block, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { MonoValue, Tag } from "../ui/Values";
import css from "./pages.module.css";

function BlockLine({ block }: { block: Block }) {
  const ai = block.kind === BlockKind.AI;
  return (
    <Group gap="sm">
      <Tag icon={ai ? IconSparkles : undefined}>{ai ? "AI" : `Unknown block ${block.kind}`}</Tag>
      <Text size="sm">
        {block.startCondition === StartCondition.RUN_STARTED
          ? "starts with the run"
          : `unknown start ${block.startCondition}`}
      </Text>
      {ai && block.model ? (
        <Text size="sm" c="dimmed">
          default model <MonoValue>{block.model}</MonoValue>
        </Text>
      ) : null}
      {ai && !block.model ? (
        <Text size="sm" c="dimmed">
          no model configured
        </Text>
      ) : null}
    </Group>
  );
}

/** A pipeline's blocks in the order they run. */
export function BlockList({ pipeline }: { pipeline?: Pipeline }) {
  return (
    <ol className={css.blocks}>
      {pipeline?.blocks.map((block, index) => (
        <li key={index}>
          <BlockLine block={block} />
        </li>
      ))}
    </ol>
  );
}
