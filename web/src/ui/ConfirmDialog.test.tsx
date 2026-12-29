import type { ReactElement, ReactNode } from "react";
import { expect, it, vi } from "vitest";
import { ConfirmDialog } from "./ConfirmDialog";

type Node = ReactElement<{ children: ReactNode; onClick: () => void; onClose: () => void; disabled?: boolean; loading?: boolean }>;

it.each([true, false])("closes only while no answer is awaited: busy %s", (busy) => {
  const onClose = vi.fn();
  const onConfirm = vi.fn();
  const modal = ConfirmDialog({
    opened: true, title: "Kill “Fix the login”?", children: "It ends.", confirm: "Kill this run", busy, onConfirm, onClose,
  }) as Node;
  const buttons = (modal.props.children as Node[])[1].props.children as Node[];
  expect(buttons.map((button) => button.props.children)).toEqual(["Cancel", "Kill this run"]);
  modal.props.onClose();
  buttons[0].props.onClick();
  buttons[1].props.onClick();
  expect(onConfirm).toHaveBeenCalledTimes(busy ? 0 : 1);
  expect(onClose).toHaveBeenCalledTimes(busy ? 0 : 2);
  expect(buttons[0].props.disabled).toBe(busy);
  expect(buttons[1].props.loading).toBe(busy);
});
