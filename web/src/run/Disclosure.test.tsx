import { Children, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { Disclosure } from "./Disclosure";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn() }));

const slots: unknown[] = [];
let slot = 0;
beforeEach(() => {
  slots.length = 0;
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const index = slot++;
    if (!(index in slots)) slots[index] = initial;
    return [slots[index], (next: unknown) => { slots[index] = next; }];
  });
});
afterEach(() => vi.clearAllMocks());

type Button = ReactElement<{ "aria-expanded": boolean; onClick: () => void }>;

function draw(addressed: string) {
  let button!: Button;
  // The second pass is React's own after a state set while drawing.
  for (let pass = 0; pass < 2; pass++) {
    slot = 0;
    const root = Disclosure({ label: "Steps", addressed, children: "Calls" }) as ReactElement<{ children: ReactNode }>;
    button = Children.toArray(root.props.children)[0] as Button;
  }
  return button.props;
}

it("opens for what the address names inside it, each time it names it, and stays as the reader left it otherwise", () => {
  expect(draw("")["aria-expanded"]).toBe(false);
  draw("7/make").onClick();
  expect(draw("7/make")["aria-expanded"]).toBe(false);
  expect(draw("")["aria-expanded"]).toBe(false);
  expect(draw("7/make")["aria-expanded"]).toBe(true);
  expect(draw("")["aria-expanded"]).toBe(true);
});
