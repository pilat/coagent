import { useState } from "react";

export type Sort = { by: string; desc: boolean };

export type ListView<Filter extends string> = { filter: Filter; text: string; sort: Sort; page: number };

const left = new Map<string, unknown>();

/** Back returns to a list as it was left. Any change but the page itself starts at page 1. */
export function useListView<Filter extends string>(name: string, first: ListView<Filter>) {
  const [view, setView] = useState((left.get(name) as ListView<Filter> | undefined) ?? first);
  const show = (change: Partial<ListView<Filter>>) => {
    const next = { ...view, page: 1, ...change };
    left.set(name, next);
    setView(next);
  };
  return [view, show] as const;
}
