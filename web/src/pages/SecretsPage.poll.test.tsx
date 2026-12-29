import { create } from "@bufbuild/protobuf";
import { useEffect, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ListSecretsResponseSchema, type Secret } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "../lib/client";
import { render } from "../test/render";
import { SecretsPage } from "./SecretsPage";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useEffect: vi.fn(), useState: vi.fn(react.useState) };
});

const effects: (() => void | (() => void))[] = [];
let cleanup: (() => void) | void;
let shown: Secret[] | null = null;

function hosts() {
  vi.mocked(useState).mockReturnValueOnce([shown, (next: unknown) => {
    shown = next as Secret[] | null;
  }]);
  return render(<SecretsPage />).match(/\b(?:first|second|another)\.example\b/g) ?? [];
}

afterEach(() => {
  cleanup?.();
  cleanup = undefined;
  effects.length = 0;
  shown = null;
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("replaces the secret hosts after four seconds while the page stays open", async () => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((effect, deps) => {
    if (deps?.length === 0) effects.push(effect);
  });
  const read = vi.spyOn(discovery, "listSecrets").mockResolvedValueOnce(create(ListSecretsResponseSchema, {
    secrets: [{ name: "FORGE", hosts: ["first.example"] }],
  })).mockResolvedValue(create(ListSecretsResponseSchema, {
    secrets: [{ name: "FORGE", hosts: ["second.example", "another.example"] }],
  }));
  hosts();
  expect(effects).toHaveLength(1);
  cleanup = effects.shift()!();
  await vi.advanceTimersByTimeAsync(0);
  expect(hosts()).toEqual(["first.example"]);
  await vi.advanceTimersByTimeAsync(3999);
  expect(read).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1);
  expect.soft(read).toHaveBeenCalledTimes(2);
  expect.soft(hosts()).toEqual(["second.example", "another.example"]);
});
