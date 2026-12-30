import { Children, type FormEvent, type ReactElement, type ReactNode } from "react";
import { expect, it, vi } from "vitest";
import { FormPanel, SidePanel } from "./SidePanel";

type Form = ReactElement<{ onSubmit: (e: FormEvent) => void }>;

it.each([
  { ready: true, busy: false, sent: 1 },
  { ready: false, busy: false, sent: 0 },
  { ready: true, busy: true, sent: 0 },
])("submits only a ready form that is not already busy: $ready, $busy", ({ ready, busy, sent }) => {
  const onSubmit = vi.fn();
  const panel = FormPanel({
    asking: false, onAsk: () => {}, opened: true, onClose: () => {}, title: "New run", submitLabel: "Start", ready, busy, error: "", onSubmit, children: null,
  }) as ReactElement<{ children: Form }>;
  const preventDefault = vi.fn();
  panel.props.children.props.onSubmit({ preventDefault } as unknown as FormEvent);
  expect(preventDefault).toHaveBeenCalledOnce();
  expect(onSubmit).toHaveBeenCalledTimes(sent);
});

type Node = ReactElement<{ children: ReactNode }>;
type CloseButton = ReactElement<{ disabled?: boolean; onClick: () => void }>;

it.each([true, false])("guards Cancel, cross, Escape and outside close while busy: %s", (busy) => {
  const onClose = vi.fn();
  const panel = FormPanel({
    asking: false, onAsk: () => {}, opened: true, onClose, title: "New run", submitLabel: "Start", ready: true, busy, error: "", onSubmit: vi.fn(), children: null,
  });
  const form = panel.props.children as Node;
  const foot = Children.toArray(form.props.children)[1] as Node;
  const cancel = Children.toArray(foot.props.children)[0] as CloseButton;
  const drawer = SidePanel(panel.props);
  expect(!!cancel.props.disabled).toBe(busy);
  expect(cancel.props.onClick).toBe(drawer.props.onClose);
  const closes = [cancel.props.onClick, drawer.props.onClose, drawer.props.onClose, drawer.props.onClose];
  for (const [index, close] of closes.entries()) {
    close();
    expect(onClose).toHaveBeenCalledTimes(busy ? 0 : index + 1);
  }
});

it("asks before it throws typed text away, and an outside click does nothing", () => {
  const onClose = vi.fn();
  const onAsk = vi.fn();
  const panel = FormPanel({
    asking: false, onAsk, opened: true, onClose, title: "Image", submitLabel: "Save", ready: true, busy: false, dirty: true, error: "", onSubmit: vi.fn(), children: null,
  });
  const drawer = SidePanel(panel.props);
  drawer.props.onClose();
  expect(onAsk).toHaveBeenCalledWith(true);
  expect(onClose).not.toHaveBeenCalled();
  expect(drawer.props.closeOnClickOutside).toBe(false);
});
