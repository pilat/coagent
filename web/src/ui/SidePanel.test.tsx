import type { FormEvent, ReactElement } from "react";
import { expect, it, vi } from "vitest";
import { SidePanelForm } from "./SidePanel";

type Form = ReactElement<{ onSubmit: (e: FormEvent) => void }>;

it.each([
  { ready: true, busy: false, sent: 1 },
  { ready: false, busy: false, sent: 0 },
  { ready: true, busy: true, sent: 0 },
])("submits only a ready form that is not already busy: $ready, $busy", ({ ready, busy, sent }) => {
  const onSubmit = vi.fn();
  const panel = SidePanelForm({
    opened: true, onClose: () => {}, title: "New run", submitLabel: "Start", ready, busy, error: "", onSubmit, children: null,
  }) as ReactElement<{ children: Form }>;
  const preventDefault = vi.fn();
  panel.props.children.props.onSubmit({ preventDefault } as unknown as FormEvent);
  expect(preventDefault).toHaveBeenCalledOnce();
  expect(onSubmit).toHaveBeenCalledTimes(sent);
});
