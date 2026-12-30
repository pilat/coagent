import type { ReactElement } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { C } from "./lib/configuration";
import { forgetToken, getToken, saveToken } from "./lib/token";
import { Shell } from "./Shell";
import { render } from "./test/render";
import { ConfirmDialog } from "./ui/ConfirmDialog";

vi.mock("./ui/ConfirmDialog", async (original) => {
  const module = await original<typeof import("./ui/ConfirmDialog")>();
  return { ...module, ConfirmDialog: vi.fn(module.ConfirmDialog) };
});

type Node = ReactElement<Record<string, any>>;

afterEach(() => {
  forgetToken();
  C.restart = { state: "no", since: 0, changes: [] };
  vi.clearAllMocks();
});

it("lets the Shell sign-out confirmation forget the token during a restart", () => {
  saveToken("present".repeat(4));
  C.restart = { state: "running", since: Date.now(), changes: [] };
  render(<Shell route={{ page: "secrets" }}>The page</Shell>);
  const props = vi.mocked(ConfirmDialog).mock.calls.find(([props]) => props.confirm === "Sign out")![0];
  const modal = ConfirmDialog({ ...props, opened: true }) as Node;
  const buttons = (modal.props.children as Node[])[1].props.children as Node[];
  expect(buttons[1].props.disabled).toBe(false);
  buttons[1].props.onClick();
  expect(getToken()).toBeNull();
});

it("keeps every nonlocal confirmation blocked during a restart", () => {
  C.restart = { state: "running", since: Date.now(), changes: [] };
  const confirm = vi.fn();
  const modal = ConfirmDialog({ opened: true, title: "Remove the box?", confirm: "Remove", children: "Lost", onConfirm: confirm, onClose: vi.fn() }) as Node;
  const buttons = (modal.props.children as Node[])[1].props.children as Node[];
  expect(buttons[1].props.disabled).toBe(true);
  buttons[1].props.onClick();
  expect(confirm).not.toHaveBeenCalled();
});
