import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration } from "./client";
import { C, retryConfiguration, useConfigurationReads } from "./configuration";

const auth = vi.hoisted(() => ({ signedIn: true }));
vi.mock("./token", () => ({ getToken: () => auth.signedIn ? "test" : null }));
vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));

const cleanups: (() => void)[] = [];

function Probe() {
  useConfigurationReads();
  return null;
}

function mount() {
  const effects: (() => void | (() => void))[] = [];
  vi.mocked(useEffect).mockImplementation((effect) => { effects.push(effect); });
  renderToStaticMarkup(<Probe />);
  for (const effect of effects) {
    const cleanup = effect();
    if (cleanup) cleanups.push(cleanup);
  }
}

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  auth.signedIn = true;
  C.value = null;
  C.error = "";
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("reads the configuration again after four seconds while the client is open", async () => {
  vi.useFakeTimers();
  const read = vi.spyOn(configuration, "getConfiguration")
    .mockResolvedValueOnce(create(GetConfigurationResponseSchema, { revision: "first" }))
    .mockResolvedValue(create(GetConfigurationResponseSchema, { revision: "second" }));
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(C.value?.revision).toBe("first");
  await vi.advanceTimersByTimeAsync(3999);
  expect(read).toHaveBeenCalledOnce();
  await vi.advanceTimersByTimeAsync(1);
  expect(read).toHaveBeenCalledTimes(2);
  expect(C.value?.revision).toBe("second");
});

it("starts no configuration read or retry without a token", async () => {
  vi.useFakeTimers();
  auth.signedIn = false;
  const read = vi.spyOn(configuration, "getConfiguration");
  mount();
  await vi.advanceTimersByTimeAsync(60000);
  expect(read).not.toHaveBeenCalled();
});

it("ends a pending read and retry with the mount, and clears the old sign-in's error", async () => {
  vi.useFakeTimers();
  let answer!: (value: ReturnType<typeof create<typeof GetConfigurationResponseSchema>>) => void;
  const read = vi.spyOn(configuration, "getConfiguration").mockImplementation(() => new Promise((resolve) => { answer = resolve; }));
  mount();
  const signal = read.mock.calls[0][1]?.signal;
  C.error = "Old refusal";
  cleanups.splice(0).forEach((cleanup) => cleanup());
  expect(signal?.aborted).toBe(true);
  answer(create(GetConfigurationResponseSchema, { revision: "late" }));
  await vi.advanceTimersByTimeAsync(60000);
  expect(C.value).toBeNull();
  expect(C.error).toBe("");
  expect(read).toHaveBeenCalledOnce();
  read.mockResolvedValue(create(GetConfigurationResponseSchema, { revision: "signed-in-again" }));
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(C.value?.revision).toBe("signed-in-again");
  expect(C.error).toBe("");
});

it("ends a manual retry with the mount and ignores its late refusal", async () => {
  vi.useFakeTimers();
  const read = vi.spyOn(configuration, "getConfiguration").mockResolvedValue(create(GetConfigurationResponseSchema));
  mount();
  await vi.advanceTimersByTimeAsync(0);
  let refuse!: (error: Error) => void;
  read.mockImplementationOnce(() => new Promise((_, reject) => { refuse = reject; }));
  const before = C.readRequest;
  retryConfiguration();
  expect(C.readRequest).toBe(before + 1);
  cleanups.splice(0).forEach((cleanup) => cleanup());
  mount();
  const signal = read.mock.calls[1][1]?.signal;
  cleanups.splice(0).forEach((cleanup) => cleanup());
  expect(signal?.aborted).toBe(true);
  refuse(new Error("Old refusal"));
  await vi.advanceTimersByTimeAsync(0);
  expect(C.error).toBe("");
});
