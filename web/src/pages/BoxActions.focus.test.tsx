import { ActionIcon, Menu } from "@mantine/core";
import { create } from "@bufbuild/protobuf";
import { Children, isValidElement, useRef, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { BoxActions } from "./BoxActions";
import { BoxSchema, GetConfigurationResponseSchema, ListBoxesResponseSchema, ListRunsResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { discovery, pipelines } from "../lib/client";
import { C } from "../lib/configuration";
import { S } from "../lib/store";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useRef: vi.fn() }));

type Node = ReactElement<Record<string, any>>;

afterEach(() => {
  C.value = null;
  S.loaded = false;
  vi.restoreAllMocks();
});

it.each([true, false])("offers Stop only for a running box (running: %s)", (running) => {
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
  const row = { name: "shop", workDir: "/shop", image: "", shared: false, box: create(BoxSchema, { running }) };
  const view = BoxActions({ row, defaultBoxImage: "image:used", stale: false, onAsk: vi.fn() });
  expect(nodes(view).some((node) => node.props["aria-label"] === "Stop the box of shop")).toBe(running);
});

it.each([true, false])("checks for work before stopping the box (working: %s)", async (working) => {
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
  S.loaded = true;
  const row = { name: "shop", workDir: "/shop", image: "", shared: false, box: create(BoxSchema, { running: true }) };
  const onAsk = vi.fn();
  const stopBox = vi.spyOn(discovery, "stopBox").mockResolvedValue({} as never);
  vi.spyOn(discovery, "listBoxes").mockResolvedValue(create(ListBoxesResponseSchema));
  vi.spyOn(pipelines, "listRuns").mockResolvedValue(create(ListRunsResponseSchema, {
    runs: working ? [{ id: 3n }] : [],
  }));
  const view = BoxActions({ row, defaultBoxImage: "image:used", stale: false, onAsk });
  const stop = nodes(view).find((node) => node.props["aria-label"] === "Stop the box of shop");
  expect(stop).toBeDefined();
  stop!.props.onClick();
  if (working) {
    await vi.waitFor(() => expect(onAsk).toHaveBeenCalledExactlyOnceWith({ act: "stop", row }));
    expect(stopBox).not.toHaveBeenCalled();
  } else {
    await vi.waitFor(() => expect(stopBox).toHaveBeenCalledExactlyOnceWith({ workDir: "/shop", forImage: "" }));
    expect(onAsk).not.toHaveBeenCalled();
  }
});

it("asks before creating a box while a saved image waits for the restart", () => {
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
  C.value = create(GetConfigurationResponseSchema, {
    saved: { defaultBoxImage: "image:saved" }, inUse: { defaultBoxImage: "image:used" },
    pending: [{ kind: 1, change: 2 }],
  });
  const row = { name: "shop", workDir: "/shop", image: "", shared: false };
  const onAsk = vi.fn();
  const view = BoxActions({ row, defaultBoxImage: "image:used", stale: false, onAsk });
  view.props.onClick();
  expect(onAsk).toHaveBeenCalledExactlyOnceWith({ act: "create", row });
});

it("opens a box question with focus on the stable menu button", () => {
  const button = { focus: vi.fn(() => { active = button; }) };
  let active: unknown = { name: "transient menu item" };
  vi.mocked(useRef).mockImplementation(() => ({ current: button }) as never);
  const onAsk = vi.fn(() => { expect(active).toBe(button); });
  const view = BoxActions({
    row: { name: "shop", workDir: "/shop", image: "", shared: false, box: { image: "image:used" } as never },
    defaultBoxImage: "image:used", stale: false, onAsk,
  });
  const all = nodes(view);
  const trigger = all.find((node) => node.type === ActionIcon)!;
  expect(trigger).toBeDefined();
  const remove = all.find((node) => node.type === Menu.Item && node.props.children === "Remove the box…")!;
  remove.props.onClick();
  expect(onAsk).toHaveBeenCalledOnce();
  expect(button.focus).toHaveBeenCalledOnce();
});

it("does not offer to remove home files that another box uses", () => {
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
  const onAsk = vi.fn();
  const view = BoxActions({
    row: { name: "shop", workDir: "/shop", image: "node:22", shared: true, box: { image: "node:22" } as never },
    defaultBoxImage: "image:used", stale: false, onAsk,
  });
  const all = nodes(view);
  const remove = all.find((node) => node.type === Menu.Item && node.props.children === "Remove the box…")!;
  const home = all.find((node) => node.type === Menu.Item && node.props.color === "red")!;
  expect(remove.props.disabled).not.toBe(true);
  expect(home.props.disabled).toBe(true);
  expect(nodes(home).some((node) => node.props.children === "the project's other boxes use them")).toBe(true);
  expect(onAsk).not.toHaveBeenCalled();
});

function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}
