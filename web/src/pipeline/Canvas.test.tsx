import { afterEach, expect, it } from "vitest";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { placed } from "../lib/pipelineLayout";
import { removeInput } from "../lib/pipelineStart";
import { create } from "@bufbuild/protobuf";
import { ConnectionOutcome, ConnectionSchema, ModelSchema, TestOperator } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { Canvas } from "./Canvas";
import { ChosenPanel } from "./ChosenPanel";
import type { PipelineDraft } from "./usePipelineDraft";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { drawnConnections } from "./drawing";

function facts(pipeline: Pipeline, id: string, stored = pipeline) {
  const work = {
    draft: pipeline,
    stored,
    problems: [],
    problemsOld: false,
    change: () => {},
  } as unknown as PipelineDraft;
  return render(<ChosenPanel
    work={work} selected={id} fresh={false}
    onSelect={() => {}} onRemove={() => {}} onAdd={() => {}} onInsert={() => {}} onConnect={() => {}}
  />);
}

afterEach(() => {
  S.models = [];
});

it("draws the pipeline without a React Flow attribution link", () => {
  const html = render(<Canvas pipeline={placed(checkedChange())} selected="" onSelect={() => {}} />);
  expect(html).toContain('aria-label="Pipeline"');
  expect(html).not.toContain("react-flow__attribution");
  expect(html).not.toContain("reactflow.dev");
});

it("keeps literal comparison case in a connection's accessible name", () => {
  const pipeline = checkedChange();
  pipeline.connections[2] = create(ConnectionSchema, {
    on: ConnectionOutcome.SUCCESS,
    from: "Lint", to: "Push", test: { value: "{{Lint}}", operator: TestOperator.CONTAINS, against: "APPROVED" },
  });
  const connection = drawnConnections(pipeline, "").find(
    ({ source, target }) => source === "Lint" && target === "Push",
  );
  expect(connection?.ariaLabel).toContain("APPROVED");
  expect(connection?.ariaLabel).toContain("{{Lint}}");
});

it("shows scripts, instructions and messages as literal text", () => {
  const pipeline = checkedChange();
  pipeline.blocks[0].ai!.message = "<img src=x onerror=alert(1)>\n**not markdown**";
  pipeline.blocks[0].ai!.instructions = "<script>doSomething()</script>";
  pipeline.blocks[0].ai!.model = "removed/model";
  pipeline.blocks[0].runningModel = "current/model";
  S.models = [create(ModelSchema, { id: "current/model", displayName: "Current model" })];
  pipeline.blocks[1].script = "echo '<b>literal</b>'\n  printf done";
  const ai = facts(pipeline, "Implement");
  expect(ai).toContain("&lt;img");
  expect(ai).toContain("**not markdown**");
  expect(ai).toContain("&lt;script&gt;");
  expect(ai).toContain("removed/model");
  expect(ai).toContain("Runs on: Current model");
  expect(ai).not.toContain("<img");
  expect(
    facts(pipeline, "Lint"),
  ).toContain("&lt;b&gt;literal&lt;/b&gt;");
});

it("uses the client's monospace script field while messages and instructions remain prose", () => {
  const pipeline = checkedChange();
  const script = facts(pipeline, "Lint");
  expect(script).toMatch(/<textarea[^>]*class="[^"]*script[^"]*"[^>]*>make lint/);
  pipeline.blocks[0].ai!.message = "Message";
  pipeline.blocks[0].ai!.instructions = "Instructions";
  const ai = facts(pipeline, "Implement");
  expect(ai).not.toMatch(/<textarea[^>]*class="[^"]*script/);
});

it("shows the named image at the start", () => {
  const pipeline = checkedChange();
  pipeline.image = "node:22";
  expect(facts(pipeline, ":start")).toContain("node:22");
});

it("keeps a removed input visible after opening its block and returning to Run starts", () => {
  const pipeline = checkedChange();
  const draft = removeInput(pipeline, "task");
  draft.blocks = draft.blocks.map((block) =>
    block.name === "Lint" ? { ...block, script: 'echo "$COAGENT_INPUT_LOCAL"' } : block,
  );
  const note = "No input task. Still used by Implement.";
  expect(facts(draft, ":start", pipeline)).toContain(note);
  expect(facts(draft, "Implement", pipeline)).toContain("{{input.task}}");
  const returned = facts(draft, ":start", pipeline);
  expect(returned).toContain(note);
  expect(returned).toContain("No input LOCAL. Still used by Lint.");
  expect(facts(pipeline, ":start")).not.toContain(note);
});
