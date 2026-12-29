import { Group, Text } from "@mantine/core";
import type { Box } from "../gen/coagent/v1/coagent_pb";
import { StatusBadge } from "../ui/StatusBadge";
import { MonoValue } from "../ui/Values";

/** A project's box, or the image used to create a new one. */
export function BoxFacts({ box, newBoxImage }: { box?: Box; newBoxImage: string }) {
  if (!box) {
    return (
      <Text size="sm" c="dimmed">
        No box. New boxes are created from <MonoValue>{newBoxImage}</MonoValue>.
      </Text>
    );
  }
  return (
    <Group gap="md">
      {box.running ? <StatusBadge word="Running" tone="ok" /> : <StatusBadge word="Stopped" tone="idle" />}
      <MonoValue copy="Copy the image's name">{box.image}</MonoValue>
    </Group>
  );
}
