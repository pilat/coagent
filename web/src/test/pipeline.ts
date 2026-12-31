import { create } from "@bufbuild/protobuf";
import { BlockKind, ConnectionOutcome, PipelineSchema, type Pipeline } from "../gen/coagent/v1/coagent_pb";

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
