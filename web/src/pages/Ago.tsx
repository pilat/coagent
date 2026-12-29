import { Text } from "@mantine/core";
import { ago, fullDate } from "../lib/format";

export function Ago({ at }: { at: Date | null }) {
  return (
    <Text span size="sm" c="dimmed" title={at ? fullDate(at) : undefined}>
      {at ? ago(at.getTime()) : "–"}
    </Text>
  );
}
