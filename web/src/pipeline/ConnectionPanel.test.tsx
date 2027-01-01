import { create } from "@bufbuild/protobuf";
import { Select, TextInput, type SelectProps, type TextInputProps } from "@mantine/core";
import { afterEach, expect, it, vi } from "vitest";
import { ConnectionTestSchema, TestOperator } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { ConnectionPanel } from "./ConnectionPanel";

vi.mock("@mantine/core", async (original) => ({
  ...(await original<typeof import("@mantine/core")>()),
  Select: vi.fn(() => null),
  TextInput: vi.fn(() => null),
}));

afterEach(() => vi.clearAllMocks());

it("keeps comparison picks separate and groups typing only within the same field", () => {
  const pipeline = checkedChange();
  const test = create(ConnectionTestSchema, { value: "{{Lint}}", against: "old", operator: TestOperator.IS });
  const onChange = vi.fn();
  render(
    <ConnectionPanel
      pipeline={pipeline}
      connection={{ ...pipeline.connections[2], test }}
      problems={[]}
      onChange={onChange}
      onInsert={vi.fn()}
      onRemove={vi.fn()}
      onClose={vi.fn()}
    />,
  );
  const comparison = vi.mocked(Select).mock.calls[0][0] as SelectProps;
  const inputs = vi.mocked(TextInput).mock.calls.map(([props]) => props as TextInputProps);
  inputs.find((input) => input.type === "number")!.onChange?.({ currentTarget: { value: "2" } } as never);
  const limitKind = onChange.mock.calls.at(-1)?.[1];
  comparison.onChange?.(String(TestOperator.CONTAINS), { value: "3", label: "contains" });
  expect(onChange.mock.calls.at(-1)?.[1]).toBeUndefined();
  const type = (input: TextInputProps) => input.onChange?.({ currentTarget: { value: "typed" } } as never);
  type(inputs.find((input) => input.label === "Value")!);
  const valueKind = onChange.mock.calls.at(-1)?.[1];
  type(inputs.find((input) => input["aria-label"] === "Text to compare with")!);
  const againstKind = onChange.mock.calls.at(-1)?.[1];
  expect(valueKind).toBeTruthy();
  expect(againstKind).toBeTruthy();
  expect(limitKind).toBeTruthy();
  expect(new Set([limitKind, valueKind, againstKind]).size).toBe(3);
});
