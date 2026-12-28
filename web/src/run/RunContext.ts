import { createContext, useContext } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { hrefOf } from "../lib/route";
import { spawnedBy } from "./useSubagents";

/** The run whose page is open: the id in its address, and every subagent of its tree. */
export const RunContext = createContext<{ id: string; subagents: Subagent[] }>({ id: "", subagents: [] });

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
