import type { TextInputProps } from "@mantine/core";
import { afterEach, expect, it, vi } from "vitest";
import { nameProblem } from "../lib/pipelineEdits";
import { draftHook } from "../test/draftHook";
import { NameField } from "./fields";

vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: vi.fn(),
  useRef: vi.fn(),
  useMemo: vi.fn(),
  useEffect: vi.fn(),
}));

afterEach(() => vi.clearAllMocks());

function nameField(name: string) {
  const onRename = vi.fn();
  const view = draftHook(() => NameField({ name, problemOf: (typed) => nameProblem(typed, []), onRename }));
  const field = () => view.draw().props as TextInputProps;
  const type = (value: string) => {
    field().onChange?.({ currentTarget: { value } } as never);
    return field();
  };
  return { field, type, onRename };
}

it("drops the spaces around a name when it is committed", () => {
  const { field, type, onRename } = nameField("Bash");
  expect(type("Review ").error).toBeUndefined();
  expect(field().value).toBe("Review ");
  field().onBlur?.({} as never);
  expect(onRename).toHaveBeenCalledExactlyOnceWith("Review");
  expect(field().value).toBe("Review");
});

it("goes back to the name without a rename when only spaces were added", () => {
  const { field, type, onRename } = nameField("Bash");
  type("Bash ");
  field().onKeyDown?.({ key: "Enter" } as never);
  expect(onRename).not.toHaveBeenCalled();
  expect(field().value).toBe("Bash");
});

it("says at the field that the word for a run's inputs is taken and keeps it unsent", () => {
  const { field, type, onRename } = nameField("Bash");
  expect(type("input").error).toContain("inputs of a run");
  field().onBlur?.({} as never);
  expect(onRename).not.toHaveBeenCalled();
  expect(field().value).toBe("input");
});
