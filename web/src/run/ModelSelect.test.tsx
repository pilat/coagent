import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { Select } from "@mantine/core";
import { ModelSchema } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { render } from "../test/render";
import { ModelSelect } from "./ModelSelect";

vi.mock("@mantine/core", async (original) => ({
  ...await original<typeof import("@mantine/core")>(), Select: vi.fn(() => null),
}));

afterEach(() => {
  S.models = [];
  vi.restoreAllMocks();
});

it("keeps the effort that a new model accepts and otherwise takes the model's default", async () => {
  S.models = [
    create(ModelSchema, { id: "one", effortLevels: ["low", "high"], defaultEffort: "low" }),
    create(ModelSchema, { id: "two", effortLevels: ["low", "high"], defaultEffort: "low" }),
    create(ModelSchema, { id: "three", effortLevels: ["max"], defaultEffort: "max" }),
  ];
  const set = vi.spyOn(sessions, "setSessionModel").mockResolvedValue({ $typeName: "coagent.v1.SetSessionModelResponse" });
  const root = { ...storedRoot(7n), model: "one", effort: "high" };
  render(<ModelSelect root={root} act={async (call) => { await call(); return true; }} />);
  const picker = vi.mocked(Select).mock.calls.find(([props]) => props["aria-label"] === "Model")![0];
  const effort = vi.mocked(Select).mock.calls.find(([props]) => props["aria-label"] === "Effort")![0];
  expect(effort.data).toEqual([{ value: "low", label: "Low effort" }, { value: "high", label: "High effort" }]);
  expect(effort.title).toBe("Applies from the next answer.");
  picker.onChange!("two", {} as never);
  await vi.waitFor(() => expect(root.model).toBe("two"));
  expect(set).toHaveBeenLastCalledWith({ sessionId: 7n, model: "two", effort: "high" });
  picker.onChange!("three", {} as never);
  await vi.waitFor(() => expect(root.model).toBe("three"));
  expect(set).toHaveBeenLastCalledWith({ sessionId: 7n, model: "three", effort: "max" });
});
