import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { BudgetState, GetSessionStatusResponseSchema, SessionDetailsSchema } from "../gen/coagent/v1/coagent_pb";
import { fullDate } from "../lib/format";
import { tsDate } from "../lib/store";
import { render } from "../test/render";
import { RunFacts } from "./RunFacts";

const status = create(GetSessionStatusResponseSchema, {
  context: { usedTokens: 84_000n, windowTokens: 200_000n },
  costUsd: 0.84,
  promptTokens: 1_500_000n,
  completionTokens: 950n,
  cacheReadTokens: 800n,
  environment: { workDir: "/work/shop", branch: "main", model: "local", effort: "high", agentType: "build", mcpServers: ["docs"], orchestrator: true },
});

const details = create(SessionDetailsSchema, {
  id: 1n, workDir: "/stored/shop", model: "stored-model", effort: "high",
  createdAt: { seconds: 1000n, nanos: 0 }, killedAt: { seconds: 2000n, nanos: 0 },
});

const facts = (over: typeof status, ended = false) => render(<RunFacts status={over} error="" live={!ended} ended={ended} details={details} />);

it("shows context and environment", () => {
  const html = facts(status);
  for (const text of ["84k of 200k tokens, 42%", "/work/shop", "main", "build", "docs", "Orchestrator"]) expect(html).toContain(text);
});

it("marks a projected total and an unknown window", () => {
  const context = { usedTokens: 950n, approximate: true };
  expect(facts(create(GetSessionStatusResponseSchema, { context }))).toContain("~950 tokens, window unknown");
  expect(facts(create(GetSessionStatusResponseSchema))).toContain("nothing measured yet");
});

it("names a budget while it is reached, and an armed one only for its time", () => {
  const withBudget = (state: BudgetState, durationLimitSeconds?: bigint) => facts(create(GetSessionStatusResponseSchema, {
    budget: { state, costLimitUsd: 2, costSpentUsd: 2, durationLimitSeconds, elapsedSeconds: 60n },
  }));
  expect(withBudget(BudgetState.ARMED)).not.toContain("Budget");
  expect(withBudget(BudgetState.ARMED, 600n)).toContain("$2.00 of $2.00, 1m of 10m");
  expect(withBudget(BudgetState.FIRED)).toContain("reached, $2.00 of $2.00");
  expect(withBudget(BudgetState.RELEASED)).not.toContain("Budget");
});

it("shows no figures for an ended run", () => {
  const html = facts(status, true);
  expect(html).not.toContain("84k of 200k");
  expect(html).not.toContain("nothing measured yet");
  for (const text of ["/stored/shop", "stored-model, high", "Started", "Ended", fullDate(tsDate(details.createdAt)!), fullDate(tsDate(details.killedAt)!), "Context and cost are not read for an ended session."]) expect(html).toContain(text);
  expect(html).not.toContain("/work/shop");
});

it("does not claim an end time was absent while final details are still arriving", () => {
  const pending = create(SessionDetailsSchema, { ...details, killedAt: undefined });
  const html = render(<RunFacts status={null} error="" live={false} ended details={pending} />);
  expect(html).not.toContain(">Ended<");
  expect(html).not.toContain("Not recorded");
});

it("gives a reached budget the warning colour", () => {
  const html = facts(create(GetSessionStatusResponseSchema, { budget: { state: BudgetState.FIRED, costLimitUsd: 2, costSpentUsd: 2 } }));
  expect(html).toContain("--mantine-color-red-text");
});

it("shows Loading while neither live nor ended is known", () => {
  const html = render(<RunFacts status={status} error="" live={false} ended={false} details={details} />);
  expect(html).toContain("Loading…");
  expect(html).not.toContain("84k of 200k");
  expect(html).not.toContain("/stored/shop");
  expect(html).not.toContain("Context and cost are not read");
});

it("reports a refused stored-details read for an ended run", () => {
  const html = render(<RunFacts status={null} error="Stored details unavailable" live={false} ended />);
  expect(html).toContain("Stored details unavailable");
  expect(html).not.toContain("Loading…");
  expect(html).not.toContain("nothing measured yet");
});
