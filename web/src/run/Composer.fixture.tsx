import { Textarea } from "@mantine/core";
import { Children, isValidElement, useRef, useState, type ComponentProps, type ElementType, type ReactNode } from "react";
import { vi } from "vitest";
import { FileField } from "../FileField";
import { Composer } from "./Composer";

type Field = {
  value: string; disabled: boolean; placeholder: string;
  onFocus: () => void;
  onBlur: (event: { currentTarget: { disabled: boolean } }) => void;
  onChange: (event: { currentTarget: { value: string } }) => void;
  onKeyDown: (event: { nativeEvent: { key: string; shiftKey: boolean; isComposing: boolean }; preventDefault: () => void }) => void;
};
type Attachments = { files: File[]; disabled: boolean; onChange: (files: File[]) => void; children: (pick: ReactNode) => ReactNode };
let lastId = 100;
export const nextId = () => String(++lastId);
export const effects: { effect: () => void | (() => void); deps?: readonly unknown[] }[] = [];

function find<P>(node: ReactNode, type: ElementType): P | undefined {
  if (!isValidElement<{ children?: ReactNode }>(node)) return undefined;
  if (node.type === type) return node.props as P;
  for (const child of Children.toArray(node.props.children)) {
    const found = find<P>(child, type);
    if (found) return found;
  }
  return undefined;
}

export function box(runId = nextId(), state: Pick<ComponentProps<typeof Composer>, "live" | "ended" | "untouched"> = { live: true, ended: false }) {
  const slots: unknown[] = [];
  const cleanups: (() => void)[] = [];
  const dependencies: (readonly unknown[] | undefined)[] = [];
  const focus = vi.fn();
  const setSelectionRange = vi.fn();
  const draw = () => {
    for (let index = 0; index < 3; index++) {
      vi.mocked(useState).mockImplementationOnce((initial?: unknown) => {
        if (!(index in slots)) slots[index] = typeof initial === "function" ? initial() : initial;
        return [slots[index], (next: unknown) => { slots[index] = next; }];
      });
    }
    vi.mocked(useRef).mockReturnValueOnce({ current: {
      focus,
      get value() { return (slots[0] as { text: string })?.text ?? ""; },
      setSelectionRange,
    } });
    const node = Composer({ runId, newest: 10n, ...state });
    effects.splice(0).forEach(({ effect, deps }, index) => {
      if (deps && dependencies[index] && deps.every((value, i) => Object.is(value, dependencies[index]?.[i]))) return;
      cleanups[index]?.();
      dependencies[index] = deps;
      const cleanup = effect();
      cleanups[index] = cleanup ?? (() => {});
    });
    return node;
  };
  const attachments = () => find<Attachments>(draw(), FileField)!;
  const field = () => find<Field>(attachments().children(null), Textarea)!;
  const type = (value: string) => field().onChange({ currentTarget: { value } });
  const attach = (files: File[]) => attachments().onChange(files);
  const submit = () => draw()!.props.onSubmit({ preventDefault: vi.fn() });
  const dispose = () => cleanups.splice(0).forEach((cleanup) => cleanup());
  return { runId, draw, field, attachments, type, attach, submit, state, focus, setSelectionRange, dispose };
}

