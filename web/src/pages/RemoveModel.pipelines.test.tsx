import { create } from "@bufbuild/protobuf";
import { useEffect, useRef, useState, type EffectCallback } from "react";
import { afterEach, expect, it, vi } from "vitest";
import {
  BlockKind,
  BlockSchema,
  ChangeConfigurationResponseSchema,
  GetConfigurationResponseSchema,
  ListPipelinesResponseSchema,
  PipelineSchema,
  ProjectSchema,
} from "../gen/coagent/v1/coagent_pb";
import { configuration, pipelines } from "../lib/client";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { RemoveModel } from "./RemoveModel";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(),
  useState: vi.fn(),
  useRef: vi.fn(),
  useEffect: vi.fn(),
}));
vi.mock("../lib/token", () => ({ getToken: () => "test" }));

const cleanups: (() => void)[] = [];

function hooks<T>(draw: () => T) {
  const state: unknown[] = [];
  const refs: unknown[] = [];
  let effects: EffectCallback[] = [];
  const render = () => {
    let index = 0;
    let ref = 0;
    effects = [];
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const field = index++;
      if (!(field in state)) state[field] = typeof initial === "function" ? initial() : initial;
      return [state[field], (next: unknown) => {
        state[field] = typeof next === "function" ? next(state[field]) : next;
      }] as never;
    });
    vi.mocked(useRef).mockImplementation((initial?: unknown) => {
      const field = ref++;
      refs[field] ??= { current: initial };
      return refs[field] as never;
    });
    vi.mocked(useEffect).mockImplementation((effect) => {
      effects.push(effect);
    });
    return draw();
  };
  return Object.assign(render, {
    startEffects: () => {
      for (const effect of effects) {
        const cleanup = effect();
        if (cleanup) cleanups.push(cleanup);
      }
    },
  });
}

function settings() {
  S.projects = [create(ProjectSchema, { workDir: "/work/shop", name: "shop" })];
  C.value = create(GetConfigurationResponseSchema, {
    revision: "opened",
    saved: {
      defaultModel: "one",
      models: [{ id: "one", provider: "main" }, { id: "two", provider: "main" }],
      providers: [{ name: "main", driver: "openai" }],
    },
  });
  vi.spyOn(configuration, "getConfiguration").mockImplementation(async () => C.value!);
  return vi.spyOn(configuration, "changeConfiguration").mockResolvedValue(create(ChangeConfigurationResponseSchema));
}

afterEach(() => {
  for (const cleanup of cleanups.splice(0)) cleanup();
  vi.useRealTimers();
  P.pipelines = [];
  P.ready = false;
  P.workDirs = [];
  Object.assign(P, { error: "" });
  S.error = null;
  S.projects = [];
  S.roots.clear();
  C.value = null;
  C.restart = { state: "no", since: 0, changes: [] };
  vi.restoreAllMocks();
});

it("names the pipelines and blocks that use a removed model", () => {
  settings();
  P.ready = true;
  P.workDirs = ["/work/shop"];
  const pipeline = checkedChange();
  pipeline.blocks.find((block) => block.name === "Fix")!.ai!.model = "two";
  P.pipelines = [pipeline];
  const draw = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  const html = render(draw().props.children);
  expect(html).toContain("Checked change of shop uses it; its block Fix will run on the default model.");
  expect(html).not.toContain("its block Implement will run");
  Object.assign(P, { error: "Pipeline refresh refused" });
  const failed = render(draw().props.children);
  expect(failed).toContain("Checked change of shop uses it; its block Fix will run on the default model.");
  expect(failed).toContain("Try again");
});

it("names an AI block inside a group that uses the removed model", () => {
  settings();
  P.ready = true;
  P.workDirs = ["/work/shop"];
  const pipeline = checkedChange();
  const block = pipeline.blocks.find((block) => block.name === "Fix")!;
  block.ai!.model = "two";
  pipeline.blocks = [
    ...pipeline.blocks.filter((other) => other !== block),
    create(BlockSchema, { name: "Each", kind: BlockKind.GROUP, group: { blocks: [block] } }),
  ];
  P.pipelines = [pipeline];
  const draw = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  expect(render(draw().props.children)).toContain(
    "Checked change of shop uses it; its block Fix will run on the default model.",
  );
});

it("waits for the first pipeline read and permits removal after its failure with retry", () => {
  settings();
  const draw = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  expect(draw().props.blocked).toBe(true);
  expect(render(draw().props.children)).toContain("Loading");
  Object.assign(P, { error: "Pipeline read refused" });
  expect(draw().props.blocked).toBe(false);
  expect(render(draw().props.children)).toContain("Try again");
  Object.assign(P, { error: "" });
  P.ready = true;
  P.workDirs = ["/work/shop"];
  expect(draw().props.blocked).toBe(false);
});

it("names unnamed AI blocks that use the removed default model", () => {
  settings();
  P.ready = true;
  P.workDirs = ["/work/shop"];
  const pipeline = checkedChange();
  pipeline.blocks.find((block) => block.name === "Implement")!.runningModel = "one";
  pipeline.blocks.find((block) => block.name === "Fix")!.ai!.model = "two";
  pipeline.blocks.find((block) => block.name === "Fix")!.runningModel = "two";
  pipeline.blocks.find((block) => block.name === "Lint")!.runningModel = "one";
  P.pipelines = [pipeline];
  const draw = hooks(() => RemoveModel({ id: "one", onClose: vi.fn() }));
  const html = render(draw().props.children);
  expect(html).toContain("Checked change of shop");
  expect(html).toMatch(/block Implement[^<]*uses the default model/);
  expect(html).not.toContain("its block Fix");
  expect(html).not.toContain("its block Lint");
});

it("names blocks whose removed model selection falls back to the removed default", () => {
  settings();
  P.ready = true;
  P.workDirs = ["/work/shop"];
  const pipeline = checkedChange();
  const block = pipeline.blocks.find((block) => block.name === "Fix")!;
  block.ai!.model = "old-model";
  block.runningModel = "one";
  pipeline.blocks.find((block) => block.name === "Implement")!.ai!.model = "two";
  P.pipelines = [pipeline];
  const draw = hooks(() => RemoveModel({ id: "one", onClose: vi.fn() }));
  const html = render(draw().props.children);
  expect(html).toContain("Checked change of shop");
  expect(html).toContain("its block Fix uses the default model and will follow its replacement.");
  expect(html).not.toContain("its block Implement");
});

it("does not warn about a restored saved model when removing the former default", () => {
  settings();
  P.ready = true;
  P.workDirs = ["/work/shop"];
  C.value = create(GetConfigurationResponseSchema, {
    revision: "opened",
    saved: {
      defaultModel: "three",
      models: ["one", "two", "three"].map((id) => ({ id, provider: "main" })),
    },
    inUse: {
      defaultModel: "one",
      models: ["one", "three"].map((id) => ({ id, provider: "main" })),
    },
  });
  const pipeline = checkedChange();
  const block = pipeline.blocks.find((block) => block.name === "Fix")!;
  block.ai!.model = "two";
  block.runningModel = "one";
  P.pipelines = [pipeline];
  const previous = hooks(() => RemoveModel({ id: "one", onClose: vi.fn() }));
  expect(render(previous().props.children)).not.toContain("its block Fix");
  const restored = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  expect(render(restored().props.children)).toContain("its block Fix will run on the default model.");
});

it("uses the saved default for an unnamed block while the default in use differs", () => {
  settings();
  P.ready = true;
  P.workDirs = ["/work/shop"];
  C.value!.saved!.defaultModel = "two";
  C.value = create(GetConfigurationResponseSchema, {
    revision: C.value!.revision,
    saved: C.value!.saved,
    inUse: { defaultModel: "one", models: [{ id: "one", provider: "main" }] },
  });
  const pipeline = checkedChange();
  pipeline.blocks.find((block) => block.name === "Implement")!.runningModel = "one";
  pipeline.blocks.find((block) => block.name === "Fix")!.ai!.model = "one";
  pipeline.blocks.find((block) => block.name === "Fix")!.runningModel = "one";
  P.pipelines = [pipeline];
  const saved = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  const html = render(saved().props.children);
  expect(html).toContain("its block Implement uses the default model and will follow its replacement.");
  expect(html).not.toContain("its block Fix");
  const used = hooks(() => RemoveModel({ id: "one", onClose: vi.fn() }));
  expect(render(used().props.children)).not.toContain("its block Implement");
});

it("reads the scoped pipelines of a hidden project represented by a live session", async () => {
  vi.useFakeTimers();
  settings();
  P.ready = true;
  P.workDirs = ["/work/visible"];
  S.projects = [create(ProjectSchema, { workDir: "/work/visible", name: "visible" })];
  const root = { ...storedRoot(8n), project: "hidden", projectDir: "/work/hidden" };
  S.roots.set(root.key, root);
  const pipeline = { ...checkedChange(), workDir: "/work/hidden", name: "Hidden checks" };
  pipeline.blocks.find((block) => block.name === "Fix")!.ai!.model = "two";
  const call = vi.spyOn(pipelines, "listPipelines").mockResolvedValue(
    create(ListPipelinesResponseSchema, { pipelines: [pipeline] }),
  );
  const draw = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  draw();
  draw.startEffects();
  await vi.advanceTimersByTimeAsync(0);
  expect(call).toHaveBeenCalledExactlyOnceWith(
    { workDir: "/work/hidden" },
    { signal: expect.any(AbortSignal) },
  );
  const html = render(draw().props.children);
  expect(html).toContain("Hidden checks of hidden uses it; its block Fix will run on the default model.");
  expect(P.pipelines).toEqual([]);
});

it("keeps the replacement requirement when the first pipeline read fails for the sole default model", () => {
  settings();
  C.value!.saved!.models = C.value!.saved!.models.filter((model) => model.id === "one");
  Object.assign(P, { error: "Pipeline read refused" });
  const draw = hooks(() => RemoveModel({ id: "one", onClose: vi.fn() }));
  expect(draw().props.blocked).toBe(true);
  expect(render(draw().props.children)).toContain("Try again");
});

it("waits for the first global pipeline read before any project folders are known", () => {
  settings();
  S.projects = [];
  const draw = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  expect(draw().props.blocked).toBe(true);
  Object.assign(P, { error: "Pipeline read refused" });
  expect(draw().props.blocked).toBe(false);
  expect(render(draw().props.children)).toContain("Try again");
});

it("names pipelines already read when the project list is empty, once per pipeline", () => {
  settings();
  S.projects = [];
  S.error = "Sessions refused";
  P.ready = true;
  const pipeline = checkedChange();
  pipeline.blocks.find((block) => block.name === "Fix")!.ai!.model = "two";
  P.pipelines = [pipeline, create(PipelineSchema, { ...pipeline, id: 8n, name: "Other checks" })];
  const draw = hooks(() => RemoveModel({ id: "two", onClose: vi.fn() }));
  const html = render(draw().props.children);
  expect(html.match(/its block Fix will run on the default model/g)).toHaveLength(2);
  expect(html).toContain("Checked change");
  expect(html).toContain("Other checks");
});

