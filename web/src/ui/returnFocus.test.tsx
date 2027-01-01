import { Children, isValidElement, useEffect, useRef, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ConfirmDialog } from "./ConfirmDialog";
import { SidePanel } from "./SidePanel";
import { ReturnFocus } from "./ReturnFocus";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useEffect: vi.fn(), useRef: vi.fn(),
}));

type Node = ReactElement<Record<string, any>>;

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it.each(["panel", "dialog"])("returns focus to the opener when a mounted-open %s unmounts", (kind) => {
  const opener = { focus: vi.fn(() => { page.activeElement = opener; }) };
  const field = { focus: vi.fn() };
  const page = { activeElement: opener as unknown };
  vi.stubGlobal("document", page);
  vi.mocked(useRef).mockImplementation((initial: unknown) => ({ current: initial }) as never);
  const effects: (() => void | (() => void))[] = [];
  vi.mocked(useEffect).mockImplementation((effect) => { effects.push(effect); });
  const view = kind === "panel"
    ? SidePanel({ opened: true, title: "Edit", onClose: vi.fn(), children: "Fields" })
    : ConfirmDialog({ opened: true, title: "Remove?", confirm: "Remove", onClose: vi.fn(), onConfirm: vi.fn(), children: "Lost" });
  for (const node of nodes(view)) {
    const library = (node.type as { displayName?: string }).displayName?.startsWith("@mantine/");
    if (typeof node.type === "function" && !library) {
      (node.type as (props: Record<string, any>) => ReactNode)(node.props);
    }
  }
  const cleanups = effects.map((effect) => effect()).filter((cleanup) => typeof cleanup === "function");
  page.activeElement = field;
  cleanups.forEach((cleanup) => cleanup());
  expect(opener.focus).toHaveBeenCalledOnce();
  expect(page.activeElement).toBe(opener);
});

function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}

it.each([true, false])("restores lost focus without taking it from a new connected control: %s", (moved) => {
  const opener = { focus: vi.fn() };
  const body = { isConnected: true };
  const next = { isConnected: true };
  const page = { activeElement: opener as unknown, body };
  vi.stubGlobal("document", page);
  vi.mocked(useRef).mockImplementation((initial: unknown) => ({ current: initial }) as never);
  let cleanup: (() => void) | undefined;
  vi.mocked(useEffect).mockImplementation((effect) => {
    cleanup = effect() || undefined;
  });
  ReturnFocus();
  page.activeElement = moved ? next : body;
  cleanup?.();
  expect(opener.focus).toHaveBeenCalledTimes(moved ? 0 : 1);
  expect(page.activeElement).toBe(moved ? next : body);
});
