import { expect, it } from "vitest";
import { render } from "../test/render";
import { ProcessOutput } from "./ProcessOutput";

it("explains the box start and offers an explicit read for any non-live run", () => {
  const html = render(<ProcessOutput sessionId={1n} id="process" live={false} ended />);
  expect(html).toContain("starts its project&#x27;s box");
  expect(html).toContain("Read the output");
  expect(html).not.toContain("Loading output…");
});

it("waits for the run's state without offering an output read", () => {
  const html = render(<ProcessOutput sessionId={1n} id="process" live={false} ended={false} />);
  expect(html).toContain("Loading output…");
  expect(html).not.toContain("Read the output");
});
