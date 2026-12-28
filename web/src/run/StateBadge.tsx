import { Badge } from "@mantine/core";
import type { RootState, StateKind } from "../lib/store";

const STATE_COLOR: Record<StateKind, string> = {
  working: "yellow",
  replied: "teal",
  blocked: "red",
  later: "violet",
  quiet: "gray",
};

/** What a run is doing; "Ended" when no live session is behind it. */
export function StateBadge({ state }: { state: RootState | null }) {
  return (
    <Badge variant="light" color={state ? STATE_COLOR[state.k] : "gray"}>
      {state?.word ?? "Ended"}
    </Badge>
  );
}
