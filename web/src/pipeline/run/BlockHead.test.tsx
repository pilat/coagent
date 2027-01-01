import { expect, it, vi } from "vitest";
import { currentOf } from "../../lib/pipelineRuns";
import { render } from "../../test/render";
import { secondRound, usedUp } from "../../test/run";
import { BlockHead } from "./BlockHead";

vi.mock("./ContinueFrom", () => ({
  ContinueFrom: () => <span>Mounted Continue control</span>,
}));

it("unmounts the Continue control while the run works, so its refusal cannot follow the next ending", () => {
  const control = "Mounted Continue control";
  const ended = usedUp();
  const live = secondRound();
  const onAgain = vi.fn();
  expect(render(<BlockHead walk={ended} execution={currentOf(ended.executions, "Lint")!} onAgain={onAgain} />))
    .toContain(control);
  expect(render(<BlockHead walk={live} execution={currentOf(live.executions, "Lint")!} onAgain={onAgain} />))
    .not.toContain(control);
});
