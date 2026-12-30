import { ActionIcon, Menu } from "@mantine/core";
import { Children, isValidElement, useRef, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { BoxActions } from "./BoxActions";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useRef: vi.fn() }));

type Node = ReactElement<Record<string, any>>;

afterEach(() => vi.restoreAllMocks());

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
