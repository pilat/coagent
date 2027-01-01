import { Children, isValidElement, useMemo, useRef, useState, type ReactElement, type ReactNode } from "react";
import { vi } from "vitest";

export type Node = ReactElement<Record<string, any>>;

export function hooks(draw: () => Node) {
  const state: unknown[] = [];
  const refs: { current: unknown }[] = [];
  return () => {
    let index = 0;
    let ref = 0;
    const memo = vi.mocked(useMemo).getMockImplementation()!;
    const reference = vi.mocked(useRef).getMockImplementation()!;
    const update = vi.mocked(useState).getMockImplementation()!;
    vi.mocked(useMemo).mockImplementation((calculate) => calculate());
    vi.mocked(useRef).mockImplementation((initial: unknown) => refs[ref++] ??= { current: initial });
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const field = index++;
      if (!(field in state)) state[field] = typeof initial === "function" ? initial() : initial;
      return [state[field], (next: unknown) => {
        state[field] = typeof next === "function" ? next(state[field]) : next;
      }] as never;
    });
    try {
      return draw();
    } finally {
      vi.mocked(useMemo).mockImplementation(memo);
      vi.mocked(useRef).mockImplementation(reference);
      vi.mocked(useState).mockImplementation(update);
    }
  };
}

export function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}

