import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import {
  BlockExecutionSchema,
  BlockState,
  GetRunResponseSchema,
  RunState,
  type GetRunResponse,
} from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "./pipeline";

const { DONE, FAILED, RUNNING, SKIPPED } = BlockState;
const at = (minute: number) => timestampFromMs(minute * 60_000);

function walk(state: RunState, fixes: number): GetRunResponse {
  const executions = [create(BlockExecutionSchema, {
    id: 1n,
    block: "Implement",
    state: DONE,
    sessionId: 40n,
    attempt: 1,
    startedAt: at(0),
    endedAt: at(4),
    held: ["Lint"],
  })];
  const add = (row: MessageInitShape<typeof BlockExecutionSchema>) =>
    executions.push(create(BlockExecutionSchema, { id: BigInt(executions.length + 1), ...row }));
  let minute = 4;
  for (let attempt = 1; attempt <= fixes; attempt++) {
    add({
      block: "Lint", state: FAILED, attempt, exitStatus: 1, startedAt: at(minute), endedAt: at(++minute),
      held: ["Fix"], earlier: true,
    });
    const duration = attempt === 3 ? 8 : 5;
    add({
      block: "Fix", state: DONE, attempt, sessionId: BigInt(40 + attempt), startedAt: at(minute),
      endedAt: at(minute + duration), held: ["Lint"], earlier: true,
    });
    minute += duration;
  }
  const live = state === RunState.RUNNING;
  const succeeded = state === RunState.SUCCEEDED;
  const end = live ? undefined : at(minute + 1);
  add({
    block: "Lint", state: live ? RUNNING : succeeded ? DONE : FAILED, attempt: fixes + 1,
    startedAt: at(minute), endedAt: end, exitStatus: live ? undefined : succeeded ? 0 : 1,
    held: succeeded ? ["Push"] : [], deadEnd: state === RunState.FAILED,
  });
  if (!live) {
    add({ block: "Fix", state: SKIPPED, attempt: fixes, startedAt: end, endedAt: end });
    add({
      block: "Push", state: succeeded ? DONE : SKIPPED, attempt: succeeded ? 1 : 0,
      exitStatus: succeeded ? 0 : undefined, startedAt: end, endedAt: end,
    });
  }
  return create(GetRunResponseSchema, {
    run: {
      id: 12n,
      pipelineId: 7n,
      pipelineName: "Checked change",
      workDir: "/work/shop",
      projectName: "shop",
      image: "python:example",
      title: "Add a date",
      state,
      startedAt: at(0),
      endedAt: end,
      executions: executions.filter(({ earlier }) => !earlier),
    },
    pipeline: checkedChange(),
    inputs: { task: "Add a date\nto the order" },
    executions,
  });
}

export const secondRound = () => walk(RunState.RUNNING, 1);
export const usedUp = () => walk(RunState.FAILED, 3);
export const successfulRound = () => walk(RunState.SUCCEEDED, 1);
