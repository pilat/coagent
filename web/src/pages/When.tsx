import { Text } from "@mantine/core";
import { fullDate, pastWords } from "../lib/format";

/** A past moment, with its full date available on hover. */
export function When({ at }: { at: Date | null }) {
  return <Text span size="sm" c="dimmed" title={at ? fullDate(at) : undefined}>{at ? pastWords(at) : "–"}</Text>;
}
