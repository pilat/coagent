import { Text } from "@mantine/core";

export function Time({ at }: { at?: string }) {
  if (!at) return null;
  return (
    <Text component="time" size="xs" c="dimmed">
      {at}
    </Text>
  );
}
