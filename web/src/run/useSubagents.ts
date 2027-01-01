import { equals } from "@bufbuild/protobuf";
import { useState } from "react";
import { SubagentSchema, SubagentState, type Subagent } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { useRunRead } from "./useRunRead";

const NOT_READ: Subagent[] = [];

/** Tells a run without subagents from a list that has not arrived. */
export const wasRead = (subagents: Subagent[]) => subagents !== NOT_READ;

/** Queued and running subagents can still change their conversation. */
export const isActive = (subagent: Subagent) =>
  subagent.state === SubagentState.RUNNING || subagent.state === SubagentState.QUEUED;

/** The subagent that a tool call started. Call ids repeat between sessions, so the caller counts too. */
export const spawnedBy = (subagents: Subagent[], owner: bigint, callId: string) =>
  subagents.find((s) => s.parentId === owner && s.taskCallId === callId);

export function inTreeOrder(subagents: Subagent[]): Subagent[] {
  const withChildren = (subagent: Subagent): Subagent[] => [
    subagent,
    ...subagents.filter((s) => s.parentId === subagent.sessionId).flatMap(withChildren),
  ];
  const known = new Set(subagents.map((s) => s.sessionId));
  return subagents.filter((s) => !known.has(s.parentId)).flatMap(withChildren);
}

/** The subagents above this one, outermost first. */
export function ancestorsOf(subagents: Subagent[], subagent: Subagent): Subagent[] {
  const parent = subagents.find((s) => s.sessionId === subagent.parentId);
  return parent ? [...ancestorsOf(subagents, parent), parent] : [];
}

/** The list just read, with every unchanged subagent as the object already held, so what shows it is not redrawn. */
export function withUnchanged(held: Subagent[], read: Subagent[]): Subagent[] {
  const known = new Map(held.map((s) => [s.sessionId, s]));
  return read.map((s) => {
    const old = known.get(s.sessionId);
    return old && equals(SubagentSchema, old, s) ? old : s;
  });
}

/** Every subagent, refreshed while work continues and on ending. A zero ID leaves them unread. */
export function useSubagents(
  sessionId: bigint,
  busy: boolean,
  live: boolean,
  ended: boolean,
): {
  subagents: Subagent[];
  error: string;
} {
  const [subagents, setSubagents] = useState(NOT_READ);
  const error = useRunRead(
    async (signal) => {
      if (!sessionId) return false;
      const got = await sessions.listSubagents({ sessionId }, { signal });
      if (signal.aborted) return false;
      setSubagents((held) => withUnchanged(held, got.subagents));
      return busy || got.subagents.some(isActive);
    },
    [sessionId, live && busy, ended],
    live,
  );
  return { subagents, error };
}
