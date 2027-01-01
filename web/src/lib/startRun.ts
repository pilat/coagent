import { equals } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { PipelineSchema, type Pipeline, type StartRunRequest } from "../gen/coagent/v1/coagent_pb";
import { isRefusal, pipelines } from "./client";
import { savedForm } from "./pipelineEdits";
import { newKey } from "./send";

export function runStart() {
  let key = newKey();
  let pending: Pick<StartRunRequest, "pipelineId" | "inputs" | "idempotencyKey"> | undefined;
  const change = () => {
    key = newKey();
    pending = undefined;
  };
  return {
    change,
    send: async (shown: Pipeline, inputs: Record<string, string>) => {
      let request = pending;
      if (!request) {
        const idempotencyKey = key;
        const { pipelines: listed } = await pipelines.listPipelines({ workDir: shown.workDir });
        const current = listed.find(({ id }) => id === shown.id);
        if (!current) return { remaining: listed };
        if (!equals(PipelineSchema, savedForm(current), savedForm(shown))) return { changed: current };
        request = { pipelineId: shown.id, inputs: { ...inputs }, idempotencyKey };
        if (key === idempotencyKey) pending = request;
      }
      try {
        const { runId } = await pipelines.startRun(request);
        if (pending === request) change();
        return { id: String(runId) };
      } catch (error) {
        if (pending === request && (isRefusal(error) || ConnectError.from(error).code === Code.InvalidArgument)) pending = undefined;
        throw error;
      }
    },
  };
}
