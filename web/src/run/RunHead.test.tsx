import { expect, it, vi } from "vitest";
import { storedRoot } from "../lib/runs";
import type { RootState } from "../lib/store";
import { render } from "../test/render";
import { useRunQuestion } from "./RunActions";
import { RunHead } from "./RunHead";

vi.mock("./RunActions", async (original) => ({
  ...await original<typeof import("./RunActions")>(),
  useRunQuestion: vi.fn(() => ({ asked: null, opened: false, ask: vi.fn(), close: vi.fn() })),
  RunDialogs: ({ question }: { question: ReturnType<typeof useRunQuestion> }) => question.opened ? (
    question.asked?.topic === "rename" ? <input aria-label="Name of the run" /> : <button>Kill this run</button>
  ) : null,
}));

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

it("closes an open rename or question when the run ends", () => {
  const html = (state: RootState | null) => render(<RunHead root={root} state={state} ended={!state} />);
  for (const topic of ["rename", "kill"] as const) {
    vi.mocked(useRunQuestion).mockReturnValue({ asked: { root, topic, opened: true, revision: 1 }, opened: true, ask: vi.fn(), close: vi.fn() });
    const text = topic === "rename" ? 'aria-label="Name of the run"' : "Kill this run";
    expect(html({ k: "quiet", word: "Idle" })).toContain(text);
    const ended = html(null);
    expect(ended).toContain("Fix the login");
    expect(ended).not.toContain(text);
    expect(ended).not.toContain("Actions on the run");
  }
});
