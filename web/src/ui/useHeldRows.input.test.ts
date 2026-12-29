import { useRef } from "react";
import { afterEach, expect, it, vi } from "vitest";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useRef: vi.fn(),
}));

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

async function tableFixture() {
  vi.resetModules();
  const listeners = new Map<string, (event: object) => void>();
  vi.spyOn(window, "addEventListener").mockImplementation((name, listener) => {
    listeners.set(name, listener as (event: object) => void);
  });
  const document = { hidden: false };
  vi.stubGlobal("document", document);
  const { useHeldRows } = await import("./useHeldRows");
  const input = { hover: true, menu: false, focus: false };
  const body = {
    current: {
      matches: () => input.hover,
      querySelector: (selector: string) => selector === ":focus-visible" ? input.focus : input.menu,
    } as unknown as HTMLTableSectionElement | null,
  };
  const view = {};
  const drawn = { current: { rows: ["1", "2"], view } };
  const draw = (nextView = view) => {
    vi.mocked(useRef).mockReturnValueOnce(body).mockReturnValueOnce(drawn);
    return useHeldRows(["2", "1"], (row) => row, { view: nextView, current: (row) => row });
  };
  const event = (name: string, value: object = {}) => listeners.get(name)!(value);
  return { document, input, body, draw, event };
}

it("releases a hover left behind by a touch, a window exit or a hidden tab", async () => {
  for (const release of ["touch", "outside", "hidden"] as const) {
    const table = await tableFixture();
    table.event("pointermove", { pointerType: "mouse" });
    expect(table.draw().shown).toEqual(["1", "2"]);
    if (release === "touch") table.event("pointerdown", { pointerType: "touch" });
    if (release === "outside") table.event("pointerout", { relatedTarget: null });
    if (release === "hidden") table.document.hidden = true;
    expect(table.draw().shown).toEqual(["2", "1"]);
  }
});

it("holds keyboard focus after Escape, then releases it on pointer movement", async () => {
  const table = await tableFixture();
  table.input.hover = false;
  table.input.focus = true;
  table.event("keydown", { key: "Escape" });
  expect(table.draw().waits).toBe(true);
  table.event("pointermove", { pointerType: "mouse" });
  expect(table.draw().waits).toBe(false);
});

it("rechecks an open menu, an unmounted body and a changed list view", async () => {
  for (const release of ["menu", "unmounted", "view"] as const) {
    const table = await tableFixture();
    table.input.hover = false;
    table.input.menu = true;
    expect(table.draw().waits).toBe(true);
    if (release === "menu") table.input.menu = false;
    if (release === "unmounted") table.body.current = null;
    expect(table.draw(release === "view" ? {} : undefined).waits).toBe(false);
  }
});
