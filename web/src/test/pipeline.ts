import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
  BlockKind,
  ConnectionOutcome,
  PipelineSchema,
  SavePipelineResponseSchema,
  type Pipeline,
} from "../gen/coagent/v1/coagent_pb";

const { AI, BASH } = BlockKind;

/** Implement, then Lint; Lint leads to Push, or at most three times to Fix, which leads back to it. */
export const checkedChange = (): Pipeline =>
  create(PipelineSchema, {
    id: 7n,
    workDir: "/work/shop",
    name: "Checked change",
    revision: 3n,
    inputs: [{ name: "task", required: true, multiline: true }, { name: "base" }],
    schedules: [{ cron: "0 9 * * 1-5", timeZone: "UTC", inputs: { task: "Solve one issue" } }],
    blocks: [
      { name: "Implement", kind: AI, ai: { message: "{{input.task}}" } },
      { name: "Lint", kind: BASH, script: "make lint BASE=$COAGENT_INPUT_BASE" },
      { name: "Push", kind: BASH, script: 'git push\necho "$COAGENT_BLOCK_LINT $COAGENT_BLOCK_LINT_STATUS"' },
      { name: "Fix", kind: AI, ai: { message: "{{Lint.errors}} {{ Lint }}" } },
    ],
    connections: [
      { to: "Implement", on: ConnectionOutcome.SUCCESS },
      { from: "Implement", to: "Lint", on: ConnectionOutcome.SUCCESS },
      { from: "Lint", to: "Push", on: ConnectionOutcome.SUCCESS },
      { from: "Lint", to: "Fix", on: ConnectionOutcome.FAILURE, limit: 3 },
      { from: "Fix", to: "Lint", on: ConnectionOutcome.SUCCESS },
    ],
  });

export function savedPipelineResponse(
  init: MessageInitShape<typeof PipelineSchema> | undefined,
  id: bigint,
  revision: bigint,
) {
  if (!init) throw new Error("Missing pipeline in Save request");
  const pipeline = create(PipelineSchema, init);
  const nextAt = timestampFromDate(new Date("2027-01-02T09:00Z"));
  const schedules = pipeline.schedules.map((schedule) => schedule.paused ? schedule : { ...schedule, nextAt });
  return create(SavePipelineResponseSchema, { pipeline: { ...pipeline, id, revision, schedules } });
}
