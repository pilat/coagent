import { createContext, useContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { hrefOf } from "../lib/route";
import { spawnedBy } from "./useSubagents";

/** The addressed run, its live state, and every subagent of its tree. */
export const RunContext = createContext<{
  id: string;
  live: boolean;
  subagents: Subagent[];
}>({
  id: "",
  live: false,
  subagents: [],
});

/** The address of what a tool call opens: the subagent it started, otherwise the call itself. */
export function useCallHref() {
  const { id, subagents } = useContext(RunContext);
  return (owner: bigint, callId: string) => {
    const started = spawnedBy(subagents, owner, callId);
    return hrefOf({
      page: "run",
      id,
      pane: started
        ? { kind: "subagent", id: String(started.sessionId) }
        : { kind: "call", owner: String(owner), id: callId },
    });
  };
}
