import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Autocomplete, TextInput, type AutocompleteProps } from "@mantine/core";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema, PipelineProblemSchema, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { InputItem } from "./InputItem";
import { ScheduleItem } from "./ScheduleItem";
import { StartPanel } from "./StartPanel";

vi.mock("@mantine/core", async (original) => {
  const core = await original<typeof import("@mantine/core")>();
  return {
    ...core,
    Autocomplete: vi.fn((props: AutocompleteProps) => <input aria-label="Image" value={props.value} readOnly />),
    TextInput: vi.fn((props: React.ComponentProps<typeof core.TextInput>) => <core.TextInput {...props} />),
  };
});

afterEach(() => {
  P.pipelines = [];
  C.value = null;
  vi.clearAllMocks();
});

function show(pipeline = checkedChange()) {
  const change = vi.fn();
  const html = render(
    <StartPanel pipeline={pipeline} stored={pipeline} problems={[]} onChange={change} onClose={() => {}}>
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
      stored={checkedChange()}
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

it("shows editable inputs and schedule facts beside the image in order", () => {
  const pipeline = checkedChange();
  pipeline.image = "node:22";
  pipeline.inputs[0].help = "Write the requested change";
  pipeline.schedules[0].paused = true;
  pipeline.schedules[0].timeZone = "Europe/Berlin";
  pipeline.schedules[0].note = "The previous run is still running";
  const { html } = show(pipeline);
  for (const text of [
    "Image",
    "Required",
    "several lines",
    "Weekdays at 09:00, Europe/Berlin",
    "Paused",
    "The previous run is still running",
  ])
    expect(html).toContain(text);
  expect(html).toContain("node:22");
  expect(html.indexOf("Image")).toBeLessThan(html.indexOf("Add input"));
  expect(html.indexOf("Add input")).toBeLessThan(html.indexOf("Add schedule"));
});

it("keeps an own expression and its zone together in the closed row", () => {
  const pipeline = checkedChange();
  pipeline.schedules[0].cron = "0  9 * * 1-5";
  pipeline.schedules[0].timeZone = "";
  pipeline.schedules[0].paused = true;
  const { html } = show(pipeline);
  const expression = html.match(/<code[^>]*>0  9 \* \* 1-5<\/code>, UTC/);
  expect(expression).not.toBeNull();
  expect(html.indexOf("Paused")).toBeLessThan(expression!.index!);
});

it("shows input names, help and schedule texts literally in the open fields", () => {
  const pipeline = checkedChange();
  const [input] = pipeline.inputs;
  const [schedule] = pipeline.schedules;
  input.name = "task <img>";
  input.help = "<b>help</b>";
  schedule.inputs[input.name] = "Solve one issue\n\t<script>**literal**</script>";
  schedule.note = "<mark>The previous run is still running</mark>";
  const actions = { onChange: vi.fn(), onToggle: vi.fn(), onRemove: vi.fn() };
  const html = render(
    <>
      <InputItem pipeline={pipeline} input={input} opened {...actions} />
      <ScheduleItem schedule={schedule} stored={schedule} inputs={[input]} problems={[]} opened {...actions} />
    </>,
  );
  for (const text of [
    "task &lt;img&gt;",
    "&lt;b&gt;help&lt;/b&gt;",
    "Solve one issue\n\t&lt;script&gt;**literal**&lt;/script&gt;",
    "&lt;mark&gt;The previous run is still running&lt;/mark&gt;",
  ]) {
    expect(html).toContain(text);
  }
  expect(html).not.toMatch(/<(img|b|script|mark)[\s>]/);
});

it("groups changes from typing the parts of a schedule time into one edit", () => {
  const [schedule] = checkedChange().schedules;
  const onChange = vi.fn();
  render(
    <ScheduleItem
      schedule={schedule}
      inputs={[]}
      problems={[]}
      opened
      onChange={onChange}
      onToggle={vi.fn()}
      onRemove={vi.fn()}
    />,
  );
  const field = vi.mocked(TextInput).mock.calls.find(([props]) => props.type === "time")?.[0];
  expect(field?.onChange).toBeDefined();
  field!.onChange!({ currentTarget: { value: "10:00" } } as never);
  field!.onChange!({ currentTarget: { value: "10:30" } } as never);
  expect(onChange.mock.calls).toEqual([[{ cron: "0 10 * * 1-5" }, "time"], [{ cron: "30 10 * * 1-5" }, "time"]]);
});

it("names blocks still using an input and puts a schedule refusal with its expression", () => {
  const pipeline = checkedChange();
  const cron = "*/15 * * * *";
  pipeline.schedules[0].cron = cron;
  pipeline.schedules[0].inputs.task = " \t";
  const message = `The schedule "${cron}" cannot start a run: the input "task" is required.`;
  const html = render(
    <StartPanel
      pipeline={pipeline}
      stored={pipeline}
      problems={[{ $typeName: "coagent.v1.PipelineProblem", block: "", connectionTo: "", text: message }]}
      onChange={vi.fn()}
      onClose={vi.fn()}
    >
      What follows
    </StartPanel>,
  );
  expect(html).toContain("Used by Implement");
  expect(html).toContain("Missing text for task");
  expect(html.indexOf("Add schedule")).toBeLessThan(html.indexOf("cannot start a run"));
  expect(html).toMatch(/<code[^>]*>\*\/15 \* \* \* \*<\/code>/);
});

it.each(["0 9 * * 1-5", "0\t 9  * * 1-5"])("shows no served facts on duplicate expressions (%s)", (cron) => {
  const stored = checkedChange();
  const nextAt = timestampFromDate(new Date("2027-01-02T09:00Z"));
  const note = "skipped 2 Jan 09:00 (Europe/Berlin): run #812 was still running";
  Object.assign(stored.schedules[0], { nextAt, lastRunId: 812n, note });
  const pipeline = { ...stored, schedules: [stored.schedules[0], { ...stored.schedules[0], cron }] };
  const text = `There is more than one schedule ${JSON.stringify(cron)}.`;
  const html = render(
    <StartPanel
      pipeline={pipeline}
      stored={stored}
      problems={[create(PipelineProblemSchema, { text })]}
      onChange={vi.fn()}
      onClose={vi.fn()}
    >
      What follows
    </StartPanel>,
  );
  expect(html).not.toContain("your time");
  expect(html).not.toContain("Last run #812");
  expect(html).not.toContain(note);
  expect(html.match(/There is more than one schedule/g)).toHaveLength(2);
});

it("keeps image markup and template-looking text literal", () => {
  const image = '<img src=x onerror="work()">{{input.task}}';
  const { html, field } = show({ ...checkedChange(), image });
  expect(field.value).toBe(image);
  expect(html).toContain("&lt;img");
  expect(html).toContain("{{input.task}}");
  expect(html).not.toContain("<img");
});
