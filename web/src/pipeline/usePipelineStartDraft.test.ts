import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { expect, it, vi } from "vitest";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import {
  addInput,
  addSchedule,
  removeInput,
  removeSchedule,
  renameInput,
  updateInput,
  updateSchedule,
} from "../lib/pipelineStart";
import { checkedChange } from "../test/pipeline";
import { draftHook } from "../test/draftHook";
import { usePipelineDraft } from "./usePipelineDraft";

vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: vi.fn(),
  useRef: vi.fn(),
  useMemo: vi.fn(),
  useEffect: vi.fn(),
}));

it("undoes one act at a time over inputs and schedules and restores served schedule facts", () => {
  const stored = checkedChange();
  Object.assign(stored.schedules[0], {
    nextAt: timestampFromDate(new Date("2027-01-02T09:00Z")),
    lastRunId: 812n,
    note: "skipped 2 Jan 09:00 (UTC): run #812 was still running",
  });
  const view = draftHook(() => usePipelineDraft(stored));
  const past: Pipeline[] = [];
  const act = (edit: (pipeline: Pipeline) => Pipeline, kind?: string) => {
    const work = view.draw();
    past.push(work.draft);
    work.change(edit(work.draft), kind);
  };
  act(addInput);
  act((draft) => renameInput(draft, "input", "branch"));
  act((draft) => updateInput(draft, "branch", { help: "W" }), "help branch");
  act((draft) => updateInput(draft, "branch", { help: "What branch" }), "help branch");
  past.pop();
  view.draw().settle();
  act((draft) => updateInput(draft, "branch", { help: "Which branch" }), "help branch");
  act(addSchedule);
  act((draft) => updateSchedule(draft, 0, { cron: "0 9 * * *" }));
  act((draft) => updateSchedule(draft, 0, { cron: "0 2 * * *" }), "schedule 0 time");
  act((draft) => updateSchedule(draft, 0, { cron: "30 2 * * *" }), "schedule 0 time");
  past.pop();
  for (const change of [{ timeZone: "Europe/Berlin" }, { paused: true }]) {
    act((draft) => updateSchedule(draft, 0, change));
  }
  act((draft) => updateSchedule(draft, 0, { inputs: { task: "One" } }), "schedule 0 text task");
  act((draft) => updateSchedule(draft, 0, { inputs: { task: "One thing" } }), "schedule 0 text task");
  past.pop();
  act((draft) => removeInput(draft, "task"));
  act((draft) => removeSchedule(draft, 0));
  const removed = view.draw().draft;
  view.draw().discard();
  expect(view.draw().draft.schedules).toEqual(stored.schedules);
  view.draw().undo();
  expect(view.draw().draft).toEqual(removed);
  for (const before of past.reverse()) {
    view.draw().undo();
    expect(view.draw().draft).toEqual(before);
  }
  expect(view.draw().canUndo).toBe(false);
  expect(view.draw().draft.schedules).toEqual(stored.schedules);
});
