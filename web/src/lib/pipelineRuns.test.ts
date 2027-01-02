import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { afterEach, describe, expect, it } from "vitest";
import { BlockState, ConnectionOutcome, ConnectionSchema, ConnectionTestSchema, GetRunResponseSchema, InputSender, OutputKind, OutputPreviewSchema, OutputType, RunSchema, RunState } from "../gen/coagent/v1/coagent_pb";
import { secondRound, usedUp } from "../test/run";
import { currentOf, deadEndOf, earlierOf, failureWords, progressWords, runTitle, wayTaken } from "./pipelineRuns";
import { isNews, markOpened, mergedRuns, runsThatNeed, runNeeds } from "./runLists";
import { markSeen } from "./readMarks";
import { storedRoot } from "./sessionRows";
import { S, sessionsThatNeed } from "./store";
import { runningScripts } from "./workingRuns";

const run = (id: bigint) => create(RunSchema, { id });

afterEach(() => {
  localStorage.clear();
  S.roots.clear();
});

describe("the walk of a run", () => {
  const { executions } = secondRound();

  it("tells the execution that counts from the earlier rounds", () => {
    expect(currentOf(executions, "Lint")?.attempt).toBe(2);
    expect(earlierOf(executions, "Lint").map(({ attempt }) => attempt)).toEqual([1]);
    expect(currentOf(executions, "Push")).toBeUndefined();
  });

  it("knows the ways it took, turned away from and has not come to", () => {
    expect(wayTaken(executions, { from: "", to: "Implement" })).toBe("taken");
    expect(wayTaken(executions, { from: "Lint", to: "Fix" })).toBe("taken");
    expect(wayTaken(executions, { from: "Lint", to: "Push" })).toBe("passed");
    expect(wayTaken(executions, { from: "Push", to: "Lint" })).toBeUndefined();
  });

  it("says in the list what runs now and where it ended", () => {
    expect(progressWords(secondRound().run!)).toBe("Lint is running for the 2nd time");
    expect(progressWords(usedUp().run!)).toBe("Lint failed");
  });
});

describe("the reason of a failed run", () => {
  it("only counts an item dead end when its group ends the path", () => {
    const { FAILED, DONE } = BlockState;
    const walk = create(GetRunResponseSchema, {
      run: { state: RunState.FAILED },
      pipeline: { connections: [{ from: "Each", to: "Report", on: ConnectionOutcome.ALWAYS }] },
      executions: [
        { id: 1n, block: "Build", state: FAILED, deadEnd: true },
        { id: 2n, block: "Each", state: FAILED, held: ["Report"] },
        { id: 3n, block: "Lint", state: FAILED, deadEnd: true, groupExecutionId: 2n, item: 1 },
        { id: 4n, block: "Report", state: DONE },
      ],
    });
    expect.soft(deadEndOf(walk)?.block).toBe("Build");
    expect.soft(failureWords(walk)).toBe("Build failed. No block handles its failure.");

    walk.pipeline!.connections = [];
    walk.executions[1].held = [];
    walk.executions[1].deadEnd = true;
    expect(deadEndOf(walk)).toMatchObject({ block: "Lint", item: 1 });
    expect(failureWords(walk)).toContain("Lint failed.");
  });

  it("counts failed executions including earlier ones", () => {
    expect(failureWords(usedUp())).toBe("Lint failed 4 times. Fix may follow it at most 3 times.");
    expect(failureWords(secondRound())).toBe("");
  });

  it("uses the group's ways and counts failures only within the failed item", () => {
    const { FAILED, DONE } = BlockState;
    const lint = { block: "Lint", state: FAILED, exitStatus: 1, earlier: true };
    const walk = create(GetRunResponseSchema, {
      run: { state: RunState.FAILED },
      pipeline: { blocks: [{ name: "Each", group: {
        blocks: [{ name: "Lint" }, { name: "Fix" }],
        connections: [{ from: "Lint", to: "Fix", on: ConnectionOutcome.FAILURE, limit: 3 }],
      } }] },
      executions: [
        { id: 1n, block: "Each", state: DONE, earlier: true },
        { ...lint, id: 2n, groupExecutionId: 1n, item: 2 },
        { id: 3n, block: "Each", state: FAILED, deadEnd: true },
        { ...lint, id: 4n, groupExecutionId: 3n, item: 1 },
        { ...lint, id: 5n, groupExecutionId: 3n, item: 1 },
        { id: 6n, block: "Lint", state: DONE, groupExecutionId: 3n, item: 1 },
        { ...lint, id: 7n, groupExecutionId: 3n, item: 2 },
        { ...lint, id: 8n, groupExecutionId: 3n, item: 2 },
        { ...lint, id: 9n, groupExecutionId: 3n, item: 2 },
        { ...lint, id: 10n, groupExecutionId: 3n, item: 2, earlier: false, deadEnd: true },
      ],
    });
    expect(failureWords(walk)).toBe(
      "Each failed. No block handles its failure. Lint failed 4 times. Fix may follow it at most 3 times.",
    );
  });

  it("counts replaced failures after Continue from without counting successes", () => {
    const walk = usedUp();
    const end = walk.executions.find(({ deadEnd }) => deadEnd)!;
    const last = walk.executions.at(-1)!;
    end.earlier = true;
    walk.executions.push(
      { ...end, id: last.id + 1n, deadEnd: false, state: BlockState.DONE, exitStatus: 0 },
      { ...end, id: last.id + 2n, earlier: false },
    );
    expect(failureWords(walk)).toBe("Lint failed 5 times. Fix may follow it at most 3 times.");
  });

  it("names the exit status when the history has only one matching execution", () => {
    const walk = usedUp();
    walk.executions = walk.executions.filter(({ earlier }) => !earlier);
    expect(failureWords(walk)).toBe("Lint failed with exit status 1. Fix may follow it at most 3 times.");
  });

  it("names the exit status when no block handles a failure", () => {
    const walk = usedUp();
    walk.pipeline!.connections = walk.pipeline!.connections.filter(({ to }) => to !== "Fix");
    expect(failureWords(walk)).toBe("Lint failed with exit status 1. No block handles its failure.");
  });

  it("ends the server's reason before explaining why nothing followed", () => {
    const walk = usedUp();
    walk.pipeline!.connections = [];
    walk.executions.find(({ deadEnd }) => deadEnd)!.reason = "interrupted by a restart of the server";
    expect(failureWords(walk)).toBe("Lint failed: interrupted by a restart of the server. No block handles its failure.");
  });
});

type Way = [ConnectionOutcome, number, boolean?, string?];
const { FAILURE, SUCCESS, ALWAYS } = ConnectionOutcome;
const failed = "Lint failed with exit status 1.";
const ended = "Lint ended with exit status 0.";

it.each<{ name: string; done?: boolean; ways: Way[]; words: string }>([
  { name: "unconditional failure with a limit", ways: [[FAILURE, 1]], words: "Lint failed 4 times. Fix may follow it at most once." },
  { name: "tested failure with a limit", ways: [[FAILURE, 1, true]], words: `${failed} Its way to Fix has a condition and may be taken at most once.` },
  { name: "tested failure without a limit", ways: [[FAILURE, 0, true]], words: `${failed} Its way to Fix has a condition that was not met.` },
  { name: "unconditional success with a limit", done: true, ways: [[SUCCESS, 1]], words: "Lint ended 2 times. Fix may follow it at most once." },
  { name: "tested success with a limit", done: true, ways: [[SUCCESS, 1, true]], words: `${ended} Its way to Fix has a condition and may be taken at most once.` },
  { name: "two tested successes with limits", done: true, ways: [[SUCCESS, 3, true], [SUCCESS, 1, true, "Plan"]],
    words: `${ended} Its way to Fix has a condition and may be taken at most 3 times. Its way to Plan has a condition and may be taken at most once.` },
  { name: "unlimited tested success beside a limited way", done: true, ways: [[SUCCESS, 0, true], [SUCCESS, 1, false, "Plan"]],
    words: `${ended} Its way to Fix has a condition that was not met. Plan may follow it at most once.` },
  { name: "always limit after failure", ways: [[ALWAYS, 1]], words: "Lint failed 3 times. Fix may follow it at most once." },
  { name: "tested always without a limit", ways: [[ALWAYS, 0, true]], words: `${failed} Its way to Fix has a condition that was not met.` },
  { name: "always limit after success", done: true, ways: [[ALWAYS, 1]], words: "Lint ended 2 times. Fix may follow it at most once." },
  { name: "unmatched unlimited success after failure", ways: [[SUCCESS, 0]], words: `${failed} No block handles its failure.` },
])("describes a dead end for $name", ({ done, ways, words }) => {
  const walk = usedUp();
  walk.pipeline!.connections = ways.map(([on, limit, tested, to = "Fix"]) => create(ConnectionSchema, {
    from: "Lint", to, on, limit,
    test: tested ? create(ConnectionTestSchema, { value: "{{Lint.output}}", against: "retry" }) : undefined,
  }));
  const end = walk.executions.find(({ deadEnd }) => deadEnd)!;
  const earlier = walk.executions.find((row) => row.block === end.block && row.earlier)!;
  if (done || ways[0][0] === ALWAYS) {
    earlier.state = BlockState.DONE;
    earlier.exitStatus = 0;
  }
  if (done) {
    end.state = BlockState.DONE;
    end.exitStatus = 0;
  }
  expect(failureWords(walk)).toBe(words);
});

it("names a run without a text after its pipeline and its time", () => {
  const startedAt = timestampFromMs(new Date(2026, 11, 29, 2, 0).getTime());
  expect(runTitle(create(RunSchema, { pipelineName: "Update", startedAt }))).toBe("Update, 29 Dec 02:00");
});

describe("the list of runs", () => {
  it("takes the newest page and keeps the older ones that were read", () => {
    const held = [run(9n), run(8n), run(5n), run(4n)];
    expect(mergedRuns([run(10n), run(8n)], held).map(({ id }) => Number(id))).toEqual([10, 8, 5, 4]);
    expect(mergedRuns([], held)).toEqual([]);
  });

  it("calls a failure news until it is opened, unless it is older than this browser's first use", () => {
    const failed = usedUp().run!;
    const ended = failed.endedAt!.seconds * 1_000_000_000n;
    markSeen("runs", ended - 1n);
    expect(isNews(failed)).toBe(true);
    markOpened(failed);
    expect(isNews(failed)).toBe(false);
    localStorage.clear();
    markSeen("runs", ended + 1n);
    expect(isNews(failed)).toBe(false);
  });

  it("counts unread answers by run once and keeps them out of Sessions", () => {
    const owner = run(21n);
    for (const id of [22n, 23n, 24n]) {
      const root = storedRoot(id);
      S.roots.set(root.key, {
        ...root, runId: "21", ask: id === 24n ? InputSender.SESSION : InputSender.HUMAN,
        latest: create(OutputPreviewSchema, { id: 2n, type: OutputType.MESSAGE, kind: OutputKind.ANSWER, preview: "Done" }),
      });
      markSeen(root.key, 1n);
    }
    expect(runsThatNeed()).toBe(1);
    expect(sessionsThatNeed()).toBe(0);
    markSeen("22", 2n);
    expect(runNeeds(owner)).toBe(true);
    markOpened(owner);
    expect(runNeeds(owner)).toBe(true);
    markSeen("23", 2n);
    expect(runsThatNeed()).toBe(0);
  });
});

it("names the block at work inside a group, not the group that waits for it", () => {
  const { RUNNING, DONE } = BlockState;
  const run = create(RunSchema, { state: RunState.RUNNING, executions: [
    { id: 1n, block: "List", state: DONE },
    { id: 2n, block: "Each ticket", state: RUNNING },
    { id: 3n, block: "Fix", state: RUNNING, sessionId: 40n, groupExecutionId: 2n, item: 3 },
  ] });
  expect(progressWords(run)).toBe("Each ticket: Fix is running");
  expect(runningScripts(run), "an AI block is no script that a restart breaks").toEqual([]);
  run.executions[2].sessionId = 0n;
  expect(runningScripts(run).map(({ block }) => block)).toEqual(["Fix"]);
});
