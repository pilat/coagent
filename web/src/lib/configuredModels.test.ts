import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import {
  ConfigurationDifference_Change as Change,
  ConfigurationDifference_Kind as Kind,
  GetConfigurationResponseSchema,
} from "../gen/coagent/v1/coagent_pb";
import { C } from "./configuration";
import { modelRows, nearest } from "./configuredModels";

afterEach(() => {
  C.value = null;
});

it("tells the default in use from the saved one, and keeps a removed model that is still in use", () => {
  const [one, two, gone] = ["one", "two", "gone"].map((id) => ({ id, provider: "main" }));
  C.value = create(GetConfigurationResponseSchema, {
    saved: { models: [two, one], defaultModel: "two" },
    inUse: { models: [one, two, gone], defaultModel: "one" },
    pending: [{ kind: Kind.MODEL, name: "gone", change: Change.REMOVED }, { kind: Kind.DEFAULT_MODEL, change: Change.CHANGED }],
  });
  expect(modelRows().map(({ model, isDefault, becomesDefault, change }) => [model.id, isDefault, becomesDefault, change])).toEqual([
    ["two", false, true, undefined],
    ["one", true, false, undefined],
    ["gone", false, false, Change.REMOVED],
  ]);
});

it("suggests the id that was probably meant, and nothing when none is close", () => {
  const offered = ["openai/gpt-5.5", "google/gemini-pro"];
  expect(nearest("openai/gpt-55", offered)).toBe("openai/gpt-5.5");
  expect(nearest("mistral-large", offered)).toBe("");
});
