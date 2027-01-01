import { create } from "@bufbuild/protobuf";
import { Autocomplete, type AutocompleteProps } from "@mantine/core";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { StartPanel } from "./StartPanel";

vi.mock("@mantine/core", async (original) => ({
  ...(await original<typeof import("@mantine/core")>()),
  Autocomplete: vi.fn((props: AutocompleteProps) => <input aria-label="Image" value={props.value} readOnly />),
}));

afterEach(() => {
  P.pipelines = [];
  C.value = null;
  vi.clearAllMocks();
});

function show(pipeline = checkedChange(), change = vi.fn()) {
  const html = render(
    <StartPanel pipeline={pipeline} problems={[]} onChange={change} onClose={() => {}}>
      <span>What follows</span>
    </StartPanel>,
  );
  const field = vi.mocked(Autocomplete).mock.calls.at(-1)?.[0];
  expect(field).toBeDefined();
  return { html, field: field!, change };
}

it("offers the images that other pipelines name and takes any other", () => {
  P.pipelines = [
    { ...checkedChange(), image: "node:22" },
    { ...checkedChange(), id: 8n, image: "node:22" },
    { ...checkedChange(), id: 9n, image: "python:3" },
    { ...checkedChange(), id: 10n, image: "" },
  ];
  const view = show();
  expect(view.field.data).toHaveLength(2);
  expect(view.field.data).toEqual(expect.arrayContaining(["node:22", "python:3"]));
  const typed = 'registry.example/team/<image>{{literal}}:"tag"';
  view.field.onChange?.(typed);
  const next = view.change.mock.calls.at(-1)?.[0] as Pipeline;
  expect(next.image).toBe(typed);
});

it("keeps image picks separate while grouping continued typing", () => {
  const { field, change } = show();
  field.onChange?.("n");
  field.onChange?.("no");
  expect(change.mock.calls.map((call) => call[1])).toEqual(["image", "image"]);
  field.onOptionSubmit?.("node:22");
  field.onChange?.("node:22");
  expect(change.mock.calls.at(-1)?.[1]).toBeUndefined();
  field.onOptionSubmit?.("python:3");
  field.onChange?.("python:3");
  expect(change.mock.calls.at(-1)?.[1]).toBeUndefined();
});

it("shows the configured default as a placeholder and sends clearing as empty", () => {
  C.value = create(GetConfigurationResponseSchema, { inUse: { defaultBoxImage: "image:default" } });
  const empty = show();
  expect(empty.field.value).toBe("");
  expect(empty.field.placeholder).toBe("image:default");
  expect(empty.field.description).toBe("Runs work in the default image.");
  const named = show({ ...checkedChange(), image: "node:22" });
  expect(named.field.description).toBe(
    "The first run downloads it if the server does not have it. It must have bash and git.",
  );
  named.field.onChange?.("");
  expect(named.change.mock.calls.at(-1)?.[0].image).toBe("");
});

it("includes images read by folder without adding those pipelines to the global list", () => {
  P.pipelines = [{ ...checkedChange(), image: "node:22" }];
  render(
    <StartPanel
      pipeline={checkedChange()}
      images={["python:3", "python:3", "", "node:22"]}
      problems={[]}
      onChange={vi.fn()}
      onClose={vi.fn()}
    >
      What follows
    </StartPanel>,
  );
  const field = vi.mocked(Autocomplete).mock.calls.at(-1)![0];
  expect(field.data).toEqual(["node:22", "python:3"]);
  expect(P.pipelines).toHaveLength(1);
});

it("shows stored input and schedule settings beside the image without editable fields", () => {
  const pipeline = checkedChange();
  pipeline.inputs[0].help = "Write the requested change";
  pipeline.schedules[0].paused = true;
  pipeline.schedules[0].note = "The previous run is still running";
  const { html } = show(pipeline);
  for (const text of [
    "Image",
    "Required",
    "Multiline",
    "Write the requested change",
    "0 9 * * 1-5",
    "UTC",
    "Paused",
    "Solve one issue",
    "The previous run is still running",
  ])
    expect(html).toContain(text);
});

it("keeps image markup and template-looking text literal", () => {
  const image = '<img src=x onerror="work()">{{input.task}}';
  const { html, field } = show({ ...checkedChange(), image });
  expect(field.value).toBe(image);
  expect(html).toContain("&lt;img");
  expect(html).toContain("{{input.task}}");
  expect(html).not.toContain("<img");
});
