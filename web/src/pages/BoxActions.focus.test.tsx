import { ActionIcon, Menu } from "@mantine/core";
import { create } from "@bufbuild/protobuf";
import { Children, isValidElement, useRef, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { BoxActions } from "./BoxActions";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useRef: vi.fn() }));

type Node = ReactElement<Record<string, any>>;

afterEach(() => {
  C.value = null;
  vi.restoreAllMocks();
});

it("asks before creating a box while a saved image waits for the restart", () => {
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
  C.value = create(GetConfigurationResponseSchema, {
    saved: { newBoxImage: "image:saved" }, inUse: { newBoxImage: "image:used" },
    pending: [{ kind: 1, change: 2 }],
  });
  const row = { name: "shop", workDir: "/shop" };
  const onAsk = vi.fn();
  const view = BoxActions({ row, newBoxImage: "image:used", stale: false, onAsk });
  view.props.onClick();
  expect(onAsk).toHaveBeenCalledExactlyOnceWith({ act: "create", row });
});

it("opens a box question with focus on the stable menu button", () => {
  const button = { focus: vi.fn(() => { active = button; }) };
  let active: unknown = { name: "transient menu item" };
  vi.mocked(useRef).mockImplementation(() => ({ current: button }) as never);
  const onAsk = vi.fn(() => { expect(active).toBe(button); });
  const view = BoxActions({
    row: { name: "shop", workDir: "/shop", box: { image: "image:used" } as never },
    newBoxImage: "image:used", stale: false, onAsk,
  });
  const all = nodes(view);
  const trigger = all.find((node) => node.type === ActionIcon)!;
  expect(trigger).toBeDefined();
  const remove = all.find((node) => node.type === Menu.Item && node.props.children === "Remove the box…")!;
  remove.props.onClick();
  expect(onAsk).toHaveBeenCalledOnce();
  expect(button.focus).toHaveBeenCalledOnce();
});

function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}
