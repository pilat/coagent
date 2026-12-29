import { Badge, Code, Group, Text } from "@mantine/core";
import type { Box } from "../gen/coagent/v1/coagent_pb";

/** A project's box, or the image used to create a new one. */
export function BoxFacts({ box, newBoxImage }: { box?: Box; newBoxImage: string }) {
  if (!box) {
    return (
      <Text size="sm" c="dimmed">
        No box. New boxes are created from <Code>{newBoxImage}</Code>.
      </Text>
    );
  }
  return (
    <Group gap="xs">
      <Badge variant="light" color={box.running ? "green" : "gray"}>
        {box.running ? "Running" : "Stopped"}
      </Badge>
      <Code>{box.image}</Code>
    </Group>
  );
}
