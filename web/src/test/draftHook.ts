import { useEffect, useMemo, useRef, useState } from "react";
import { vi } from "vitest";

export function draftHook<T>(read: () => T) {
  const states: unknown[] = [];
  const refs: unknown[] = [];
  const effects: { deps?: readonly unknown[]; cleanup?: () => void }[] = [];
  const draw = () => {
    let field = 0;
    let ref = 0;
    let effect = 0;
    const pending: (() => void)[] = [];
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const index = field++;
      if (!(index in states)) states[index] = typeof initial === "function" ? initial() : initial;
      return [
        states[index],
        (next: unknown) => {
          states[index] = typeof next === "function" ? next(states[index]) : next;
        },
      ] as never;
    });
    vi.mocked(useRef).mockImplementation((initial?: unknown) => {
      const index = ref++;
      refs[index] ??= { current: initial };
      return refs[index] as never;
    });
    vi.mocked(useMemo).mockImplementation((calculate) => calculate());
    vi.mocked(useEffect).mockImplementation((run, deps) => {
      const index = effect++;
      const before = effects[index];
      const changed = !before || !deps || deps.some((value, i) => value !== before.deps?.[i]);
      if (!changed) return;
      pending.push(() => {
        before?.cleanup?.();
        effects[index] = { deps, cleanup: run() || undefined };
      });
    });
    const result = read();
    pending.forEach((run) => run());
    return result;
  };
  return { draw, close: () => effects.forEach(({ cleanup }) => cleanup?.()) };
}
