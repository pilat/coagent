import type { RootState, StateKind } from "../lib/store";
import { StatusBadge, type Tone } from "../ui/StatusBadge";

const TONE: Record<StateKind, Tone> = {
  working: "busy",
  replied: "attention",
  blocked: "error",
  later: "idle",
  quiet: "idle",
};

/** What a run is doing; "Ended" when no live session is behind it. */
export function StateBadge({ state, plain }: { state: RootState | null; plain?: boolean }) {
  if (!state) return <StatusBadge word="Ended" tone="idle" plain={plain} />;
  return <StatusBadge word={state.word} tone={TONE[state.k]} plain={plain} />;
}
