import { create } from "@bufbuild/protobuf";
import { BlockKind, ConnectionOutcome, PipelineSchema, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { arranged } from "./pipelineLayout";

const TASK = { name: "task", required: true, multiline: true, help: "What should be different afterwards" };

const IMPLEMENT = `{{input.task}}

Work on a branch of its own and commit your work. Do not push.`;

const FIX = `The check ended with status {{Check.status}} and wrote:

{{Check.log}}

Find the cause, repair it and commit.`;

const HINTS: Record<string, string> = {
  Check: "# The command that checks this project,\n# for example: make lint",
  Push: "# How the branch leaves this folder,\n# for example: git push -u origin HEAD",
};

export const scriptHint = (block: string) => HINTS[block] ?? "What this block runs";

export const blankPipeline = (workDir: string): Pipeline =>
  create(PipelineSchema, { workDir, name: "New pipeline", inputs: [TASK] });

export function examplePipeline(workDir: string): Pipeline {
  const pipeline = create(PipelineSchema, {
    workDir,
    name: "Implement check push",
    inputs: [TASK],
    blocks: [
      { name: "Implement", kind: BlockKind.AI, ai: { message: IMPLEMENT } },
      { name: "Check", kind: BlockKind.BASH },
      { name: "Push", kind: BlockKind.BASH },
      { name: "Fix", kind: BlockKind.AI, ai: { message: FIX } },
    ],
    connections: [
      { to: "Implement" },
      { from: "Implement", to: "Check" },
      { from: "Check", to: "Push" },
      { from: "Check", to: "Fix", on: ConnectionOutcome.FAILURE, limit: 3 },
      { from: "Fix", to: "Check" },
    ],
  });
  return arranged(pipeline);
}
