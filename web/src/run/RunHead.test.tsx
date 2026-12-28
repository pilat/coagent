import { useState } from "react";
import { expect, it, vi } from "vitest";
import { storedRoot } from "../lib/runs";
import { render } from "../test/render";
import { RunHead } from "./RunHead";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(react.useState) };
});

const root = { ...storedRoot(7n), title: "Fix the login", project: "shop", projectDir: "/work/shop" };

it("offers its actions on a live run, and Stop only while it works", () => {
  const working = render(<RunHead root={root} state={{ k: "working", word: "Working" }} ended={false} />);
  expect(working).toContain("Actions on the run");
  expect(working).toContain("Stop");
  expect(render(<RunHead root={root} state={{ k: "quiet", word: "Idle" }} ended={false} />)).not.toContain("Stop");
});

it("only names an ended run", () => {
  const html = render(<RunHead root={root} state={null} ended />);
  expect(html).toContain("Fix the login");
  expect(html).toContain("Ended");
  expect(html).not.toContain("Actions on the run");
  expect(html).not.toContain('aria-label="Model"');
});

it("closes an already open rename when the run ends", () => {
  vi.mocked(useState).mockReturnValueOnce([true, vi.fn()]).mockReturnValueOnce(["", vi.fn()]);
  const html = render(RunHead({ root, state: null, ended: true }));
  expect(html).toContain("Fix the login");
  expect(html).not.toContain('aria-label="Name of the run"');
  expect(html).not.toContain("Save");
});
