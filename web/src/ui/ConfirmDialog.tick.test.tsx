import { Checkbox } from "@mantine/core";
import { Children, isValidElement, useState, type ReactElement } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ConfirmDialog } from "./ConfirmDialog";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn() }));

type Node = ReactElement<Record<string, any>>;
afterEach(() => vi.restoreAllMocks());

it("requires the irreversible acknowledgement and then keeps every close path blocked while busy", () => {
  let ticked = false;
  vi.mocked(useState).mockImplementation(() => [ticked, (next: unknown) => { ticked = !!next; }] as never);
  const onConfirm = vi.fn();
  const onClose = vi.fn();
  const question = ConfirmDialog({
    opened: true, title: "Remove the home files of shop?", children: "The files are lost.",
    confirm: "Remove box and home files", tick: "Delete the home files for good", onConfirm, onClose,
  }) as Node;
  const draw = () => (question.type as (props: Record<string, any>) => Node)(question.props);
  const buttons = (modal: Node) => (modal.props.children as Node[])[1].props.children as Node[];
  let modal = draw();
  expect(buttons(modal)[1].props.disabled).toBe(true);
  buttons(modal)[1].props.onClick();
  expect(onConfirm).not.toHaveBeenCalled();
  const checkbox = Children.toArray((modal.props.children as Node[])[0].props.children)
    .filter(isValidElement).find((node) => node.type === Checkbox)! as Node;
  checkbox.props.onChange({ currentTarget: { checked: true } });
  modal = draw();
  expect(buttons(modal)[1].props.disabled).toBe(false);
  buttons(modal)[1].props.onClick();
  expect(onConfirm).toHaveBeenCalledOnce();
  const busy = { ...question.props, busy: true };
  modal = (question.type as (props: Record<string, any>) => Node)(busy);
  expect(buttons(modal)[1].props.loading).toBe(true);
  modal.props.onClose();
  buttons(modal)[0].props.onClick();
  buttons(modal)[1].props.onClick();
  expect(onConfirm).toHaveBeenCalledOnce();
  expect(onClose).not.toHaveBeenCalled();
});
