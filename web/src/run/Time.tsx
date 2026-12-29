import { Text } from "@mantine/core";

/** A block's clock time; at is empty where the block above already shows that minute. */
export function Time({ at }: { at?: string }) {
  if (!at) return null;
  return (
    <Text component="time" size="xs" c="var(--ui-text-tertiary)">
      {at}
    </Text>
  );
}
