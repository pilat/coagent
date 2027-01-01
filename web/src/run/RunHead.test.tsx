import { create } from "@bufbuild/protobuf";
import { expect, it, vi } from "vitest";
import { BudgetState, GetSessionStatusResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { storedRoot } from "../lib/sessionRows";
import type { RootState } from "../lib/store";
import { render } from "../test/render";
import { useRunQuestion } from "./RunActions";
import { RunHead } from "./RunHead";

vi.mock("./RunActions", async (original) => ({
  ...await original<typeof import("./RunActions")>(),
  useRunQuestion: vi.fn(() => ({ asked: null, opened: false, ask: vi.fn(), close: vi.fn(), send: vi.fn() })),
  RunDialogs: ({ question }: { question: ReturnType<typeof useRunQuestion> }) => question.opened ? (
    question.asked?.topic === "rename" ? <input aria-label="Name of the session" /> : <button>Kill this session</button>
  ) : null,
}));

type HeadProps = Parameters<typeof RunHead>[0];
const head = (over: Partial<HeadProps>) => render(
  <RunHead root={root} state={null} ended={false} status={null} treeOpened={false} onTree={() => {}} {...over} />,
);
const root = { ...storedRoot(7n), title: "Fix the login", project: "shop", projectDir: "/work/shop" };

it("offers its actions on a live run, and Stop only while it works", () => {
  const working = head({ state: { k: "working", word: "Working" } });
  expect(working).toContain("Actions on the session");
  expect(working).toContain("Stop");
  expect(head({ state: { k: "quiet", word: "Idle" } })).not.toContain("Stop");
});

it("only names an ended run", () => {
  const html = head({ ended: true });
  expect(html).toMatch(/<h1[^>]*>Fix the login<\/h1>/);
  expect(html).toContain("#7<");
  expect(html).toContain("Ended");
  expect(html).not.toContain("Actions on the session");
  expect(html).not.toContain('aria-label="Model"');
  expect(html).not.toContain("Cost");
});

it("closes an open rename or question when the run ends", () => {
  const html = (state: RootState | null) => head({ state, ended: !state });
  for (const topic of ["rename", "kill"] as const) {
    vi.mocked(useRunQuestion).mockReturnValue({ asked: { root, topic, opened: true, revision: 1, busy: false, error: "" }, opened: true, ask: vi.fn(), close: vi.fn(), send: vi.fn() });
    const text = topic === "rename" ? 'aria-label="Name of the session"' : "Kill this session";
    expect(html({ k: "quiet", word: "Idle" })).toContain(text);
    const ended = html(null);
    expect(ended).toContain("Fix the login");
    expect(ended).not.toContain(text);
    expect(ended).not.toContain("Actions on the session");
  }
});

it("shows what the run has used", () => {
  const status = create(GetSessionStatusResponseSchema, {
    costUsd: 0.84, promptTokens: 1_500_000n, completionTokens: 950n, cacheReadTokens: 800n,
  });
  const html = head({ state: { k: "quiet", word: "Idle" }, status });
  for (const text of ["$0.84", "1.5M", "950", "800"]) expect(html).toContain(text);
  expect(head({ status: create(GetSessionStatusResponseSchema) })).not.toContain("Cached");
});

it("puts a budget beside the cost, and into it only when it counted from the start", () => {
  const spent = (costSpentUsd: number, state = BudgetState.ARMED) => head({
    status: create(GetSessionStatusResponseSchema, { costUsd: 1.84, budget: { state, costLimitUsd: 5, costSpentUsd } }),
  });
  expect(spent(1.84)).toContain("$1.84 of $5.00");
  expect(spent(1.84)).not.toContain("Budget");
  const later = spent(0.4);
  expect(later).toContain(">$1.84<");
  expect(later).toMatch(/Budget.*\$0\.40 of \$5\.00/);
  expect(spent(1.84, BudgetState.RELEASED)).not.toContain("$5.00");
});

it("names its schedule once", () => {
  const scheduled = { ...root, scheduled: true };
  expect(head({ root: scheduled, state: { k: "later", word: "Scheduled" } })).not.toContain(">scheduled<");
  expect(head({ root: scheduled, state: { k: "working", word: "Working" } })).toContain(">scheduled<");
});

it("leads back to the list the run was opened from", () => {
  location.hash = "#/projects/%2Fwork%2Fshop";
  location.hash = "#/sessions/7";
  expect(head({})).toMatch(/href="#\/projects\/%2Fwork%2Fshop\/pipelines"[^>]*>.*?shop</);
  location.hash = "#/sessions/8";
  expect(head({})).toContain('href="#/projects/%2Fwork%2Fshop/pipelines"');
  location.hash = "#/secrets";
  location.hash = "#/sessions/7";
  expect(head({})).toMatch(/href="#\/sessions"[^>]*>.*?Sessions</);
  location.hash = "";
});
