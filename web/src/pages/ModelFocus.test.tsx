import { clone, create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { ActionIcon, Button, Menu } from "@mantine/core";
import { Children, isValidElement, useEffect, useRef, useState, type DependencyList, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ChangeConfigurationResponseSchema, GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration } from "../lib/client";
import * as configurationState from "../lib/configuration";
import { C } from "../lib/configuration";
import { modelRows } from "../lib/configuredModels";
import { providerRows } from "../lib/providers";
import { ModelTable } from "./ModelTable";
import { ProviderCard } from "./ProvidersPage";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn(), useRef: vi.fn(), useEffect: vi.fn() }));
vi.mock("../lib/token", () => ({ getToken: () => "test" }));

type Node = ReactElement<Record<string, any>>;
const nodes = (node: ReactNode): Node[] => Children.toArray(node).flatMap((child) => isValidElement(child)
  ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);

function mounted<T>(draw: () => T) {
  const state: unknown[] = [];
  const refs: unknown[] = [];
  const deps: (DependencyList | undefined)[] = [];
  return (bind: (view: T) => void = () => {}) => {
    let field = 0, ref = 0, effect = 0;
    const effects: (() => unknown)[] = [];
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const index = field++;
      if (!(index in state)) state[index] = typeof initial === "function" ? initial() : initial;
      return [state[index], (next: unknown) => { state[index] = typeof next === "function" ? next(state[index]) : next; }] as never;
    });
    vi.mocked(useRef).mockImplementation((initial?: unknown) => {
      const index = ref++;
      refs[index] ??= { current: initial };
      return refs[index] as never;
    });
    vi.mocked(useEffect).mockImplementation((run, next) => {
      const index = effect++;
      const previous = deps[index];
      if (!next || !previous || next.length !== previous.length || next.some((value, i) => !Object.is(value, previous[i]))) effects.push(run);
      deps[index] = next;
    });
    const view = draw();
    bind(view);
    effects.forEach((run) => run());
    return view;
  };
}

function buttonRef(find: (view: Node) => Node | undefined) {
  const button = { disabled: false, focus: vi.fn(() => expect(button.disabled).toBe(false)) };
  let attached: { current: unknown } | undefined;
  const bind = (view: Node) => {
    if (attached) attached.current = null;
    const element = find(view);
    attached = element?.props.ref;
    button.disabled = !!element?.props.disabled;
    if (attached) attached.current = button;
  };
  return { button, bind };
}

function pendingRead(refused: boolean) {
  const send = vi.spyOn(configuration, "changeConfiguration");
  if (refused) send.mockRejectedValue(new ConnectError("catalog refused", Code.FailedPrecondition));
  else send.mockResolvedValue(create(ChangeConfigurationResponseSchema));
  let answer!: (value: NonNullable<typeof C.value>) => void;
  const read = vi.spyOn(configuration, "getConfiguration").mockImplementation(() => new Promise((resolve) => { answer = resolve; }));
  return { send, read, answer: (value: NonNullable<typeof C.value>) => answer(value) };
}

afterEach(() => {
  C.value = null;
  C.restart = { state: "no", since: 0, changes: [] };
  vi.restoreAllMocks();
});

it.each([
  ["Make default", false], ["Make default", true], ["Keep it", false], ["Keep it", true],
] as const)("returns focus to the acting model's menu after %s and its read finish: refused %s", async (label, refused) => {
  const models = [{ id: "one", provider: "main" }, { id: "two", provider: "main" }];
  C.value = create(GetConfigurationResponseSchema, {
    revision: "opened", saved: { defaultModel: "one", models: label === "Keep it" ? models.slice(0, 1) : models },
    inUse: { defaultModel: "one", models },
    pending: label === "Keep it" ? [{ kind: 5, name: "two", change: 3 }] : [],
  });
  const done = clone(GetConfigurationResponseSchema, C.value);
  if (!refused) {
    done.saved!.models = create(GetConfigurationResponseSchema, { saved: { models } }).saved!.models;
    done.saved!.defaultModel = label === "Make default" ? "two" : "one";
    done.pending = [];
  }
  const request = pendingRead(refused);
  const drawAct = mounted(configurationState.useRowChange);
  let act = drawAct();
  let pending!: Promise<void>;
  const drawMenu = (id: string) => mounted(() => {
    const rows = modelRows();
    const table = ModelTable({ rows, busy: act.busy, refused: act.refused, onClear: act.clear, onEdit: vi.fn(), onRemove: vi.fn(),
      onChange: (key, change) => { pending = act.change(key, change); } });
    const menu = table.props.columns.at(-1).cell(rows.find((row) => row.model.id === id));
    return (menu.type as (props: any) => Node)(menu.props);
  });
  const acting = drawMenu("two"), other = drawMenu("one");
  const trigger = buttonRef((view) => nodes(view).find((node) => node.type === ActionIcon));
  const otherTrigger = buttonRef((view) => nodes(view).find((node) => node.type === ActionIcon));
  const commit = () => {
    act = drawAct();
    const view = acting(trigger.bind);
    other(otherTrigger.bind);
    return view;
  };
  const menu = commit();
  expect(trigger.button.focus).not.toHaveBeenCalled();
  nodes(menu).find((node) => node.type === Menu.Item && node.props.children === label)!.props.onClick();
  commit();
  expect(trigger.button.disabled).toBe(true);
  await vi.waitFor(() => expect(request.read).toHaveBeenCalledOnce());
  commit();
  expect(trigger.button.focus).not.toHaveBeenCalled();
  request.answer(done);
  await pending;
  commit();
  expect(trigger.button.disabled).toBe(false);
  expect(trigger.button.focus).toHaveBeenCalledOnce();
  expect(otherTrigger.button.focus).not.toHaveBeenCalled();
  expect(act.refused).toEqual(refused ? { key: "two", text: "Catalog refused" } : { key: "", text: "" });
  expect(request.send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: {
    case: label === "Make default" ? "defaultModel" : "restoreModel", value: "two",
  } });
});

it.each([false, true])("returns focus after keeping a provider only while Keep it exists: refused %s", async (refused) => {
  const provider = { name: "gone", driver: "openai", keyInFile: true };
  C.value = create(GetConfigurationResponseSchema, {
    revision: "opened", saved: {}, inUse: { providers: [provider] }, pending: [{ kind: 4, name: "gone", change: 3 }],
  });
  const done = clone(GetConfigurationResponseSchema, C.value);
  if (!refused) {
    done.saved!.providers = create(GetConfigurationResponseSchema, { saved: { providers: [provider] } }).saved!.providers;
    done.pending = [];
  }
  const request = pendingRead(refused);
  let pending!: Promise<void>;
  const actual = configurationState.useRowChange;
  vi.spyOn(configurationState, "useRowChange").mockImplementation(() => {
    const act = actual();
    return { ...act, change: (key, change) => { pending = act.change(key, change); return pending; } };
  });
  const card = mounted(() => ProviderCard({ row: providerRows()[0], onEdit: vi.fn(), onRemove: vi.fn() }));
  const keep = (view: Node) => nodes(view.props.foot).find((node) => node.type === Button && node.props.children === "Keep it");
  const trigger = buttonRef(keep);
  const commit = () => card(trigger.bind);
  keep(commit())!.props.onClick();
  commit();
  expect(trigger.button.disabled).toBe(true);
  await vi.waitFor(() => expect(request.read).toHaveBeenCalledOnce());
  commit();
  expect(trigger.button.focus).not.toHaveBeenCalled();
  request.answer(done);
  await pending;
  const view = commit();
  expect(trigger.button.focus).toHaveBeenCalledTimes(refused ? 1 : 0);
  expect(!!keep(view)).toBe(refused);
  expect(request.send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "restoreProvider", value: "gone" } });
});
