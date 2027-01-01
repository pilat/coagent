import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { afterEach, describe, expect, it } from "vitest";
import { BlockState, ConnectionOutcome, ConnectionTestSchema, InputSender, OutputKind, OutputPreviewSchema, OutputType, RunSchema } from "../gen/coagent/v1/coagent_pb";
import { secondRound, usedUp } from "../test/run";
import { currentOf, earlierOf, failureWords, progressWords, runTitle, wayTaken } from "./pipelineRuns";
import { isNews, markOpened, mergedRuns, runsThatNeed, runNeeds } from "./runLists";
import { markSeen } from "./readMarks";
import { storedRoot } from "./sessionRows";
import { S, sessionsThatNeed } from "./store";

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
  it("names the limit that was reached", () => {
    expect(failureWords(usedUp())).toBe("Lint failed 4 times. Fix may follow it at most 3 times.");
    expect(failureWords(secondRound())).toBe("");
  });

  it("explains a conditional limit without claiming it caused the failure", () => {
    const walk = usedUp();
    const way = walk.pipeline!.connections.find(({ from, to }) => from === "Lint" && to === "Fix")!;
    way.limit = 1;
    way.test = create(ConnectionTestSchema, { value: "{{Lint.errors}}", against: "retry" });
    expect(failureWords(walk)).toBe("Lint failed with exit status 1. Its way to Fix has a condition and may be taken at most once.");
  });

  it("names an unconditional limit even when earlier executions do not prove how many counted", () => {
    const walk = usedUp();
    walk.executions = walk.executions.filter(({ earlier }) => !earlier);
    expect(failureWords(walk)).toContain("Fix may follow it at most 3 times.");
  });

  it("names a limit on a successful dead end even when its way has a condition", () => {
    const walk = usedUp();
    const way = walk.pipeline!.connections.find(({ from, to }) => from === "Lint" && to === "Fix")!;
    way.on = ConnectionOutcome.SUCCESS;
    way.limit = 1;
    way.test = create(ConnectionTestSchema, { value: "{{Lint.output}}", against: "retry" });
    walk.executions.find(({ deadEnd }) => deadEnd)!.state = BlockState.DONE;
    expect(failureWords(walk)).toBe("Lint ended 2 times. Fix may follow it at most once.");
  });

  it("names the exit status when no block handles a failure", () => {
    const walk = usedUp();
    walk.pipeline!.connections = walk.pipeline!.connections.filter(({ to }) => to !== "Fix");
    expect(failureWords(walk)).toBe("Lint failed with exit status 1. No block handles its failure.");
  });

  it("reports the exit status when an always way can count successful rounds", () => {
    const walk = usedUp();
    const way = walk.pipeline!.connections.find(({ from, to }) => from === "Lint" && to === "Fix")!;
    way.on = ConnectionOutcome.ALWAYS;
    way.limit = 1;
    walk.executions.find(({ block, earlier }) => block === "Lint" && earlier)!.state = BlockState.DONE;
    expect(failureWords(walk)).toBe("Lint failed with exit status 1. Fix may follow it at most once.");
  });

  it("ends the server's reason before explaining why nothing followed", () => {
    const walk = usedUp();
    walk.pipeline!.connections = [];
    walk.executions.find(({ deadEnd }) => deadEnd)!.reason = "interrupted by a restart of the server";
    expect(failureWords(walk)).toBe("Lint failed: interrupted by a restart of the server. No block handles its failure.");
  });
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
