import { equals } from "@bufbuild/protobuf";
import { useState } from "react";
import { PipelineSchema, type GetRunResponse } from "../../gen/coagent/v1/coagent_pb";
import { isRefusal, pipelines } from "../../lib/client";
import { isLive } from "../../lib/pipelineRuns";
import { getToken } from "../../lib/token";
import { useReread } from "../../lib/useReread";

type Walk = { token: string | null; walk: GetRunResponse };
const held = new Map<string, Walk>();

export function runOfSession(id: string) {
  for (const [runId, entry] of held) {
    if (entry.token === getToken() && entry.walk.executions.some(({ sessionId }) => String(sessionId) === id)) return runId;
  }
  return "";
}

export function useRun(id: string, resolveSession = false) {
  const [turn, turnTo] = useState(0);
  const [missingId, setMissing] = useState("");
  const [, draw] = useState<GetRunResponse>();
  const token = getToken();
  const old = held.get(id);
  const walk = old?.token === token ? old?.walk ?? null : null;
  const error = useReread(async (signal) => {
    if (!id) return false;
    try {
      const got = await pipelines.getRun({ runId: BigInt(id) }, { signal });
      if (signal.aborted || getToken() !== token) return false;
      if (!got.run) throw new Error("The server did not return the run.");
      const previous = held.get(id);
      if (previous?.token === token && previous.walk.pipeline && got.pipeline &&
        equals(PipelineSchema, previous.walk.pipeline, got.pipeline)) {
        got.pipeline = previous.walk.pipeline;
      }
      held.set(id, { token, walk: got });
      draw(got);
      return isLive(got.run);
    } catch (error) {
      if (!signal.aborted && getToken() === token && resolveSession && isRefusal(error) && !walk) {
        setMissing(id);
        return false;
      }
      throw error;
    }
  }, [id, token, turn]);
  return { walk, error, missing: !!id && missingId === id, reread: () => turnTo((n) => n + 1) };
}
