import { createContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import type { RunPane } from "../lib/route";

/** The addressed run, its live state, every subagent of its tree, and what is chosen in the tree. */
export const RunContext = createContext<{
  id: string;
  live: boolean;
  subagents: Subagent[];
  /** Null or absent is the run's own conversation. */
  selected?: RunPane | null;
}>({
  id: "",
  live: false,
  subagents: [],
});
