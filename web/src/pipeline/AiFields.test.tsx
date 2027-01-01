import { create } from "@bufbuild/protobuf";
import { Select, type SelectProps } from "@mantine/core";
import { afterEach, expect, it, vi } from "vitest";
import { BlockKind, BlockSchema, GetConfigurationResponseSchema, ModelSchema } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { S } from "../lib/store";
import { render } from "../test/render";
import { AiFields } from "./AiFields";

vi.mock("@mantine/core", async (original) => ({
  ...(await original<typeof import("@mantine/core")>()),
  Select: vi.fn(() => null),
}));

afterEach(() => {
  S.models = [];
  C.value = null;
  vi.clearAllMocks();
});

it.each(["default", "value:default", "a b"])("round trips the model id %s independently of inheritance", (id) => {
  S.models = [create(ModelSchema, { id, effortLevels: ["high"] })];
  const block = create(BlockSchema, { name: "Work", kind: BlockKind.AI, ai: { message: "Work" } });
  const change = vi.fn();
  render(<AiFields block={block} before={[]} onChange={change} />);
  const model = vi.mocked(Select).mock.calls[0][0] as SelectProps;
  const option = (model.data as { value: string; label: string }[]).find((option) => option.label === id)!;
  model.onChange?.(option.value, option);
  expect(change.mock.calls.at(-1)?.[0]).toMatchObject({ ai: { model: id } });
  model.onChange?.("default", { value: "default", label: "Default" });
  expect(change.mock.calls.at(-1)?.[0]).toMatchObject({ ai: { model: "" } });
});

it("offers configured models and the actual default model's effort choices", () => {
  S.models = ["one", "two", "old"].map((id) =>
    create(ModelSchema, {
      id,
      effortLevels: id === "two" ? ["low", "high"] : [],
      defaultEffort: "high",
    }),
  );
  C.value = create(GetConfigurationResponseSchema, {
    saved: { models: [{ id: "two" }], defaultModel: "two" },
    inUse: { models: [{ id: "two" }], defaultModel: "two" },
  });
  const block = create(BlockSchema, { name: "Work", kind: BlockKind.AI, ai: { message: "Work" } });
  render(<AiFields block={block} before={[]} onChange={vi.fn()} />);
  const props = vi.mocked(Select).mock.calls.map(([props]) => props as SelectProps);
  expect(props[0].data).toEqual([
    { value: "default", label: "Default (two)" },
    { value: "value:two", label: "two" },
  ]);
  expect(props[1].data).toEqual([
    { value: "default", label: "Its own (high)" },
    { value: "value:low", label: "low" },
    { value: "value:high", label: "high" },
  ]);
});

it.each([{ levels: ["low"] }, { levels: [] }])(
  "shows a stored unsupported effort as written and lets the operator clear it: $levels",
  ({ levels }) => {
    S.models = [create(ModelSchema, { id: "one", effortLevels: levels })];
    const block = create(BlockSchema, {
      name: "Work",
      kind: BlockKind.AI,
      ai: { model: "one", effort: "high", message: "Work" },
    });
    const change = vi.fn();
    render(<AiFields block={block} before={[]} onChange={change} />);
    const effort = vi.mocked(Select).mock.calls.map(([props]) => props as SelectProps)[1];
    expect(effort.value).toBe("value:high");
    expect(effort.data).toContainEqual({ value: "value:high", label: "high (not available)" });
    expect(effort.disabled).toBe(false);
    effort.onChange?.("default", { value: "default", label: "No choice" });
    expect(change.mock.calls.at(-1)?.[0]).toMatchObject({ ai: { effort: "" } });
  },
);

it("keeps a configured model available while its catalog facts are still being read", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { models: [{ id: "one" }], defaultModel: "one" },
    inUse: { models: [{ id: "one" }], defaultModel: "one" },
  });
  const block = create(BlockSchema, {
    name: "Work",
    kind: BlockKind.AI,
    ai: { model: "one", message: "Work" },
  });
  render(<AiFields block={block} before={[]} onChange={vi.fn()} />);
  const model = vi.mocked(Select).mock.calls.map(([props]) => props as SelectProps)[0];
  expect(model.value).toBe("value:one");
  expect(model.error).toBeUndefined();
  expect(model.data).toContainEqual({ value: "value:one", label: "one" });
});

it.each(["one", ""])(
  "does not repeat the saved running model when the choice is configured or default: %s",
  (model) => {
    S.models = [create(ModelSchema, { id: "one", displayName: "Working model", effortLevels: ["high"] })];
    const block = create(BlockSchema, {
      name: "Work",
      kind: BlockKind.AI,
      ai: { model, effort: "high", message: "Work" },
      runningModel: "one",
      runningEffort: "high",
    });
    const html = render(<AiFields block={block} stored={block} before={[]} onChange={vi.fn()} />);
    expect(html).not.toContain("Runs on:");
  },
);

it("names a fallback model by its client label only while the draft keeps the saved choice", () => {
  S.models = [create(ModelSchema, { id: "router/one", displayName: "Working model", effortLevels: ["high"] })];
  const stored = create(BlockSchema, {
    name: "Work",
    kind: BlockKind.AI,
    ai: { model: "removed/model", message: "Work" },
    runningModel: "router/one",
    runningEffort: "high",
  });
  const show = (model: string, effort = stored.ai!.effort) =>
    render(
      <AiFields
        block={{ ...stored, ai: { ...stored.ai!, model, effort } }}
        stored={stored}
        before={[]}
        onChange={vi.fn()}
      />,
    );
  const unchanged = show("removed/model");
  expect(unchanged).toContain("Runs on: Working model, high");
  expect(unchanged).not.toContain("router/one");
  expect(show("router/one")).not.toContain("Runs on:");
  expect(show("")).not.toContain("Runs on:");
  expect(show("another/removed")).not.toContain("Runs on:");
  expect(show("removed/model", "low")).not.toContain("Runs on:");
});

it("calls a model missing only when the configured models are known", () => {
  const block = create(BlockSchema, { name: "Work", kind: BlockKind.AI, ai: { model: "one", message: "Work" } });
  const model = () => {
    vi.mocked(Select).mockClear();
    render(<AiFields block={block} before={[]} onChange={vi.fn()} />);
    return vi.mocked(Select).mock.calls[0][0] as SelectProps;
  };
  expect(model().error).toBeUndefined();
  expect(model().data).toContainEqual({ value: "value:one", label: "one" });
  S.models = [create(ModelSchema, { id: "two" })];
  expect(model().error).toBe("one is not configured any more.");
});
