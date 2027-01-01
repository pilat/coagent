import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { GetRunResponse } from "../gen/coagent/v1/coagent_pb";
import type { BlockPane, RunPane } from "../lib/route";
import { P } from "../lib/pipelines";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { useRun } from "../pipeline/run/useRun";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { secondRound, successfulRound, usedUp } from "../test/run";
import { RunPage } from "./RunPage";

vi.mock("../pipeline/run/useRun", async (original) => ({
  ...(await original<typeof import("../pipeline/run/useRun")>()),
  useRun: vi.fn(),
}));

function open(walk: GetRunResponse, pane: BlockPane | RunPane | null = null) {
  vi.mocked(useRun).mockReturnValue({ walk, error: "", missing: false, reread: vi.fn() });
  return render(<RunPage id="12" pane={pane} />);
}

it.each<RunPane>([
  { kind: "process", id: "sample" },
  { kind: "subagent", id: "14" },
  { kind: "call", owner: "14", id: "read" },
])("asks for the pipeline run before falling back to the legacy $kind address", (pane) => {
  expect(open(secondRound(), pane)).toContain("Whole run");
  expect(useRun).toHaveBeenLastCalledWith("12", true);
});

it("opens a known session at its legacy address without asking for a pipeline run", () => {
  S.roots.set("12", storedRoot(12n));
  vi.mocked(useRun).mockClear().mockReturnValue({ walk: null, error: "", missing: false, reread: vi.fn() });
  render(<RunPage id="12" pane={null} />);
  expect(useRun).toHaveBeenNthCalledWith(1, "", true);
});

const lint = (attempt = ""): BlockPane => ({ kind: "block", name: "Lint", attempt });

beforeEach(() => {
  P.ready = true;
  P.pipelines = [checkedChange()];
});

afterEach(() => {
  S.roots.clear();
  P.ready = false;
  P.pipelines = [];
  localStorage.clear();
});

it("draws a running run with its blocks, their rounds and Stop", () => {
  const html = open(secondRound());
  expect(html).toContain("Add a date");
  expect(html).toContain("2nd time");
  expect(html).toContain('href="#/sessions/40"');
  expect(html).toContain('href="#/runs/12/block/Lint"');
  expect(html).toContain("Stop");
  expect(html).not.toContain("React Flow");
  expect(html).toMatch(/Image.*python:<\/span><wbr\/><span[^>]*>example/);
  expect(html).not.toContain("Continue from");
});

it("offers to go on where a limit was used up", () => {
  const html = open(usedUp());
  expect(html).toContain("Lint failed 4 times. Fix may follow it at most 3 times.");
  expect(html).toContain("Continue from Lint");
  expect(html).toContain("See Lint&#x27;s output");
});

it("explains both ways forward in the failed run and keeps the block's explanation in its tooltip", () => {
  const words = "Goes on in this run, with the pipeline it started with. Limits start afresh.";
  const fresh = "Starts a new run with these inputs.";
  const note = open(usedUp());
  const block = open(usedUp(), lint());
  expect(note).toContain(fresh);
  expect(note.replace(/<[^>]*>/g, "")).toContain(`See Lint&#x27;s output. ${words}`);
  expect(block).toContain(`title="Continue from Lint. ${words}"`);
  expect(block.replace(/<[^>]*>/g, "")).not.toContain(words);
  expect(open(successfulRound())).not.toContain(fresh);
});

it("shows a command block's script, and its earlier rounds by address", () => {
  const html = open(secondRound(), lint());
  expect(html).toContain("make lint BASE=$COAGENT_INPUT_BASE");
  expect(html).toContain('href="#/runs/12/block/Lint/1"');
  expect(open(secondRound(), lint("1"))).toMatch(/Exit status<span[^>]*>1</);
  expect(open(secondRound(), { ...lint(), name: "Push" })).toContain("Push has not run yet.");
});

it.each([
  ["while Lint runs again", secondRound, "41", "5m · earlier"],
  ["after the limit", usedUp, "43", "8m · 3rd time, earlier"],
  ["after success", successfulRound, "41", "5m · earlier"],
] as const)("opens Fix's earlier conversation %s", (_, fixture, session, words) => {
  const walk = fixture();
  expect(open(walk)).toMatch(new RegExp(`href="#/sessions/${session}"[^>]*>.*?Fix.*?Done.*?${words}`));
  const view = open(walk, { kind: "block", name: "Fix", attempt: "" });
  expect(view).toMatch(new RegExp(`href="#/sessions/${session}"[^>]*>Open its conversation`));
  expect(view.match(new RegExp(`href="#/sessions/${session}"`, "g"))).toHaveLength(2);
});
