import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema, ListModelsResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration, discovery } from "./client";
import { S } from "./store";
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
  C.restart = { state: "no", since: 0, changes: [] };
  S.models = [];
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

it("reads catalog facts again when a mounted client sees the restart finish", async () => {
  vi.useFakeTimers();
  const read = vi.spyOn(configuration, "getConfiguration").mockResolvedValue(create(GetConfigurationResponseSchema, {
    revision: "applied", restartPending: true,
  }));
  const models = vi.spyOn(discovery, "listModels").mockResolvedValue(create(ListModelsResponseSchema, { models: [{ id: "new-model" }] }));
  C.restart = { state: "running", since: Date.now(), changes: ["model new-model"], revision: "applied" };
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(models).not.toHaveBeenCalled();
  read.mockResolvedValue(create(GetConfigurationResponseSchema, { revision: "applied" }));
  await vi.advanceTimersByTimeAsync(4000);
  expect(models).toHaveBeenCalledOnce();
  expect(S.models.map((model) => model.id)).toEqual(["new-model"]);
  expect(C.restart.state).toBe("done");
});

it.each(["ids", "tags", "default", "provider address", "provider catalog"])("refreshes models when another restart changes in-use %s, without refreshing for saved edits or unchanged reads", async (field) => {
  vi.useFakeTimers();
  const used = {
    providers: [{ name: "main", driver: "openai", baseUrl: "https://models.example.com", catalog: "old" }],
    models: [{ id: "one", provider: "main", tags: ["old"] }, { id: "two", provider: "main" }], defaultModel: "one",
  };
  const read = vi.spyOn(configuration, "getConfiguration").mockResolvedValue(create(GetConfigurationResponseSchema, {
    revision: "first", saved: used, inUse: used,
  }));
  const models = vi.spyOn(discovery, "listModels").mockResolvedValue(create(ListModelsResponseSchema, { models: [{ id: "fresh" }] }));
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(models).not.toHaveBeenCalled();
  read.mockResolvedValue(create(GetConfigurationResponseSchema, { revision: "saved", saved: { models: [{ id: "new" }] }, inUse: used }));
  await vi.advanceTimersByTimeAsync(4000);
  expect(models).not.toHaveBeenCalled();
  const changed = { ...used, providers: used.providers.map((provider) => ({ ...provider })), models: used.models.map((model) => ({ ...model })) };
  if (field === "ids") changed.models[0].id = "different";
  if (field === "tags") changed.models[0].tags = ["new"];
  if (field === "default") changed.defaultModel = "two";
  if (field === "provider address") changed.providers[0].baseUrl = "https://other.example.com";
  if (field === "provider catalog") changed.providers[0].catalog = "new";
  read.mockResolvedValue(create(GetConfigurationResponseSchema, { revision: "booted", saved: changed, inUse: changed }));
  await vi.advanceTimersByTimeAsync(4000);
  expect(models).toHaveBeenCalledOnce();
  expect(S.models.map((model) => model.id)).toEqual(["fresh"]);
  await vi.advanceTimersByTimeAsync(4000);
  expect(models).toHaveBeenCalledOnce();
});
