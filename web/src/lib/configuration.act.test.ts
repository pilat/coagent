import { create } from "@bufbuild/protobuf";
import { useRef, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { C, useConfigurationAct, type Refusal } from "./configuration";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(), useRef: vi.fn(),
}));

afterEach(() => {
  C.value = null;
  vi.restoreAllMocks();
});

it("pins a form to its first revision until a stale refusal, retaining another refusal's revision", async () => {
  const state: unknown[] = [];
  const refs: unknown[] = [];
  const done = vi.fn();
  const act = vi.fn<(revision?: string) => Promise<Refusal | null>>()
    .mockResolvedValueOnce({ text: "Refused", stale: false })
    .mockResolvedValueOnce({ text: "Changed", stale: true })
    .mockResolvedValueOnce(null);
  const draw = () => {
    let field = 0;
    let ref = 0;
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const index = field++;
      if (!(index in state)) state[index] = initial;
      return [state[index], (next: unknown) => { state[index] = next; }] as never;
    });
    vi.mocked(useRef).mockImplementation((initial?: unknown) => {
      const index = ref++;
      refs[index] ??= { current: initial };
      return refs[index] as never;
    });
    return useConfigurationAct(act, done);
  };
  C.value = create(GetConfigurationResponseSchema, { revision: "opened" });
  draw();
  C.value = create(GetConfigurationResponseSchema, { revision: "polled" });
  await draw().run();
  expect(draw().refusal?.text).toBe("Refused");
  await draw().run();
  await draw().run();
  expect(act.mock.calls.map(([revision]) => revision)).toEqual(["opened", "opened", "polled"]);
  expect(done).toHaveBeenCalledOnce();
});
