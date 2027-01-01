import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import {
  BlockKind,
  ConnectionOutcome,
  ConnectionTestSchema,
  TestOperator,
  type Pipeline,
} from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { blockNamed, connectionId } from "./pipeline";
import { BLOCK } from "./pipelineLayout";
import { examplePipeline } from "./pipelineNew";
import {
  addBlock,
  connect,
  disconnect,
  insertBlock,
  isSamePipeline,
  mistakes,
  nameProblem,
  removeBlock,
  renameBlock,
  updateConnection,
} from "./pipelineEdits";

const { ALWAYS, FAILURE, SUCCESS } = ConnectionOutcome;
const { CONTAINS, CONTAINS_NOT } = TestOperator;

const ways = ({ connections }: Pipeline) => connections.map(connectionId);
const limits = ({ connections }: Pipeline) =>
  connections.filter(({ limit }) => limit).map((c) => `${connectionId(c)} ${c.limit}`);
const covered = ({ blocks }: Pipeline) =>
  blocks.flatMap(({ name, position: a }, i) =>
    blocks.slice(i + 1).flatMap(({ name: other, position: b }) => {
      const apart = Math.abs(a!.x - b!.x) >= BLOCK.width || Math.abs(a!.y - b!.y) >= BLOCK.height;
      return apart ? [] : `${name} and ${other}`;
    }),
  );
const lintSays = (operator: TestOperator, against: string) =>
  create(ConnectionTestSchema, { value: "{{Lint}}", operator, against });

describe("adding a block", () => {
  it("connects it to the block it stands after, under a free name", () => {
    const first = addBlock(checkedChange(), BlockKind.BASH, "Push");
    expect(first.name).toBe("Bash");
    expect(ways(first.pipeline)).toContain("Push>Bash");
    expect(addBlock(first.pipeline, BlockKind.BASH, "Bash").name).toBe("Bash 2");
  });

  it("begins with the run without such a block, and asks an AI for the first input", () => {
    const { pipeline } = addBlock(checkedChange(), BlockKind.AI, "");
    expect(ways(pipeline)).toContain(">AI");
    expect(pipeline.blocks.at(-1)?.ai?.message).toBe("{{input.task}}");
  });

  it("puts it into a connection, which keeps what it asked", () => {
    const { pipeline, name } = insertBlock(checkedChange(), BlockKind.PYTHON, "Lint>Fix");
    expect(ways(pipeline)).toEqual([
      ">Implement",
      "Implement>Lint",
      "Lint>Push",
      `Lint>${name}`,
      "Fix>Lint",
      `${name}>Fix`,
    ]);
    expect(pipeline.connections[3]).toMatchObject({ on: FAILURE, limit: 3 });
    expect(pipeline.connections[5]).toMatchObject({ on: SUCCESS, limit: 0 });
  });

  it("makes room in a connection without covering a block beside it", () => {
    const beside = addBlock(examplePipeline("/work/shop"), BlockKind.BASH, "Implement");
    const { pipeline } = insertBlock(beside.pipeline, BlockKind.BASH, `Implement>${beside.name}`);
    expect(covered(pipeline)).toEqual([]);
    const still = ["Implement", "Check"].map((name) => blockNamed(pipeline, name)?.position);
    expect(still).toEqual(["Implement", "Check"].map((name) => blockNamed(beside.pipeline, name)?.position));
  });

  it("makes room in a circle that the start does not reach", () => {
    const cut = disconnect(examplePipeline("/work/shop"), "Implement>Check");
    const { pipeline, name } = insertBlock(cut, BlockKind.BASH, "Check>Fix");
    expect(covered(pipeline)).toEqual([]);
    expect(blockNamed(pipeline, "Check")?.position).toEqual(blockNamed(cut, "Check")?.position);
    expect(blockNamed(pipeline, name)?.position).toEqual(blockNamed(cut, "Fix")?.position);
  });
});

describe("a second connection from a block", () => {
  it("asks the opposite of the first", () => {
    const one = disconnect(disconnect(checkedChange(), "Lint>Fix"), "Fix>Lint");
    expect(connect(one, "Lint", "Fix").pipeline.connections.at(-1)?.on).toBe(FAILURE);
  });

  it("takes the opposite comparison of a condition", () => {
    const one = updateConnection(disconnect(checkedChange(), "Lint>Fix"), "Lint>Push", {
      test: lintSays(CONTAINS, "clean"),
    });
    expect(connect(one, "Lint", "Fix").pipeline.connections.at(-1)?.test).toMatchObject({
      value: "{{Lint}}",
      operator: CONTAINS_NOT,
      against: "clean",
    });
  });
});

describe("closing a circle", () => {
  const open = () => updateConnection(disconnect(checkedChange(), "Fix>Lint"), "Lint>Fix", { limit: 0 });

  it("limits the connection in it that asks something, not the one that was drawn", () => {
    const { pipeline, limited } = connect(open(), "Fix", "Lint");
    expect(limited).toBe("Lint>Fix");
    expect(limits(pipeline)).toEqual(["Lint>Fix 3"]);
  });

  it("limits the drawn one when nothing in the circle asks anything", () => {
    const plain = updateConnection(open(), "Lint>Fix", { on: SUCCESS });
    expect(connect(plain, "Fix", "Lint").limited).toBe("Fix>Lint");
  });

  it("adds no second limit, and limits a block that follows itself", () => {
    expect(connect(disconnect(checkedChange(), "Fix>Lint"), "Fix", "Lint").limited).toBe("");
    expect(connect(checkedChange(), "Push", "Push").limited).toBe("Push>Push");
  });
});

describe("removing a block", () => {
  it("joins the blocks around it and keeps what its connection asked", () => {
    const pipeline = updateConnection(checkedChange(), "Implement>Lint", { on: ALWAYS });
    const left = removeBlock(removeBlock(pipeline, "Fix"), "Lint");
    expect(ways(left)).toEqual([">Implement", "Implement>Push"]);
    expect(left.connections[1].on).toBe(ALWAYS);
  });

  it("does not count its own connection to itself", () => {
    const circling = connect(removeBlock(checkedChange(), "Fix"), "Lint", "Lint").pipeline;
    expect(ways(circling)).toContain("Lint>Lint");
    expect(ways(removeBlock(circling, "Lint"))).toEqual([">Implement", "Implement>Push"]);
  });

  it("invents no way when several lead to it", () => {
    expect(ways(removeBlock(checkedChange(), "Lint"))).toEqual([">Implement"]);
  });
});

it("follows a renamed block in connections, conditions, messages and scripts", () => {
  const test = create(ConnectionTestSchema, { value: "{{Lint.json.errors.0}}", operator: CONTAINS, against: "x" });
  const renamed = renameBlock(updateConnection(checkedChange(), "Lint>Push", { test }), "Lint", "Code check");
  expect(ways(renamed)).toEqual([
    ">Implement",
    "Implement>Code check",
    "Code check>Push",
    "Code check>Fix",
    "Fix>Code check",
  ]);
  expect(renamed.connections[2].test?.value).toBe("{{Code check.json.errors.0}}");
  expect(renamed.blocks[3].ai?.message).toBe("{{Code check.errors}} {{ Code check }}");
  expect(renamed.blocks[2].script).toContain("$COAGENT_BLOCK_CODE_CHECK $COAGENT_BLOCK_CODE_CHECK_STATUS");
});

it("refuses a name that is taken or that no reference could hold", () => {
  expect(nameProblem("lint", ["Lint"])).toContain("taken");
  expect(nameProblem("2nd", [])).not.toBe("");
  expect(nameProblem("a.b", [])).not.toBe("");
  expect(nameProblem("Code check-2", ["Lint"])).toBe("");
});

it("refuses the one word that the server keeps for a run's inputs", () => {
  expect(nameProblem("input", [])).toContain("inputs of a run");
  expect(nameProblem("Input", [])).toBe("");
  expect(nameProblem("inputs", [])).toBe("");
});

it("finds a condition that every text fulfils before the server is asked", () => {
  const empty = updateConnection(checkedChange(), "Lint>Push", { test: lintSays(CONTAINS, " ") });
  expect(mistakes(empty)).toMatchObject([{ block: "Lint", connectionTo: "Push" }]);
  expect(mistakes(updateConnection(empty, "Lint>Push", { test: lintSays(CONTAINS, "ok") }))).toEqual([]);
});

it("compares what the operator decides, not what the server adds", () => {
  const stored = checkedChange();
  stored.revision = 9n;
  stored.blocks[0].runningModel = "vendor/one";
  expect(isSamePipeline(stored, checkedChange())).toBe(true);
  expect(isSamePipeline(updateConnection(stored, "Lint>Fix", { limit: 4 }), checkedChange())).toBe(false);
});
