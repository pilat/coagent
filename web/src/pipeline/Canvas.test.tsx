import { expect, it } from "vitest";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { placed } from "../lib/pipelineLayout";
import { create } from "@bufbuild/protobuf";
import { ConnectionOutcome, ConnectionSchema, TestOperator } from "../gen/coagent/v1/coagent_pb";
import { Canvas } from "./Canvas";
import { FactsPanel } from "./Facts";
import { drawnConnections } from "./drawing";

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
  pipeline.blocks[1].script = "echo '<b>literal</b>'\n  printf done";
  const ai = render(<FactsPanel pipeline={pipeline} id="Implement" onClose={() => {}} />);
  expect(ai).toContain("&lt;img");
  expect(ai).toContain("**not markdown**");
  expect(ai).toContain("&lt;script&gt;");
  expect(ai).toContain("removed/model");
  expect(ai).toContain("current/model");
  expect(ai).not.toContain("<img");
  expect(
    render(<FactsPanel pipeline={pipeline} id="Lint" onClose={() => {}} />),
  ).toContain("&lt;b&gt;literal&lt;/b&gt;");
});

it("uses the client's monospace font only for script facts", () => {
  const pipeline = checkedChange();
  const script = render(<FactsPanel pipeline={pipeline} id="Lint" onClose={() => {}} />);
  expect(script).toMatch(/<pre[^>]*font-family:var\(--mantine-font-family-monospace\)[^>]*>make lint/);
  pipeline.blocks[0].ai!.message = "Message";
  pipeline.blocks[0].ai!.instructions = "Instructions";
  const ai = render(<FactsPanel pipeline={pipeline} id="Implement" onClose={() => {}} />);
  expect(ai).not.toMatch(/<pre[^>]*font-family/);
});

it("shows the image and all stored input and schedule settings", () => {
  const pipeline = checkedChange();
  pipeline.image = "node:22";
  pipeline.schedules[0].paused = true;
  pipeline.schedules[0].note = "The previous run is still running";
  const html = render(<FactsPanel pipeline={pipeline} id=":start" onClose={() => {}} />);
  for (const text of [
    "Image",
    "node:22",
    "Required",
    "Multiline",
    "0 9 * * 1-5",
    "UTC",
    "Paused",
    "Solve one issue",
    "The previous run",
  ]) {
    expect(html).toContain(text);
  }
});
