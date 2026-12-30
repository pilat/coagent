import { Menu } from "@mantine/core";
import { Children, isValidElement, useRef, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { SecretTable } from "./SecretsPage";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useRef: vi.fn() }));

type Node = ReactElement<Record<string, any>>;

afterEach(() => vi.restoreAllMocks());

it.each(["Change hosts…", "Remove…"])("opens %s with focus on the stable secret menu button", (label) => {
  const button = { focus: vi.fn(() => { active = button; }) };
  let active: unknown = { name: "transient menu item" };
  vi.mocked(useRef).mockImplementation(() => ({ current: button }) as never);
  const onAsk = vi.fn(() => { expect(active).toBe(button); });
  const row = { name: "FORGE", hosts: [] };
  const table = SecretTable({ rows: [row], refused: { key: "", text: "" }, onClear: vi.fn(), onEdit: onAsk, onRemove: onAsk, onKeep: vi.fn() });
  const menu = table.props.columns[2].cell(row) as Node;
  const view = (menu.type as (props: Record<string, any>) => ReactNode)(menu.props);
  const item = nodes(view).find((node) => node.type === Menu.Item && node.props.children === label)!;
  item.props.onClick();
  expect(onAsk).toHaveBeenCalledExactlyOnceWith("FORGE");
  expect(button.focus).toHaveBeenCalledOnce();
});

function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}
