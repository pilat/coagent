import { createContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import type { Route, RunPane } from "../lib/route";

/** The addressed run, its live state, every subagent of its tree, and what is chosen in the tree. */
type Shown = {
  id: string;
  /** Set in a project's chat: the project whose page shows it. */
  chatDir?: string;
  live: boolean;
  subagents: Subagent[];
  /** Null or absent is the run's own conversation. */
  selected?: RunPane | null;
};

export const RunContext = createContext<Shown>({
  id: "",
  live: false,
  subagents: [],
});

/** Where a view of the conversation is: on the session's page, or in the Chat tab of its project. */
export function viewRoute({ id, chatDir }: Pick<Shown, "id" | "chatDir">, pane: RunPane | null): Route {
  return chatDir ? { page: "project", workDir: chatDir, tab: "chat", chatSession: id, pane } : { page: "session", id, pane };
}
