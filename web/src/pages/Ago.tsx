import { Text } from "@mantine/core";
import { ago } from "../lib/format";

export function Ago({ at }: { at: Date | null }) {
  return (
    <Text span size="sm" c="dimmed" title={at?.toLocaleString()}>
      {at ? ago(at.getTime()) : "–"}
    </Text>
  );
}
