import { expect, it } from "vitest";
import { render } from "../test/render";
import { ProcessOutput } from "./ProcessOutput";

it("explains the box start and offers an explicit read for any non-live run", () => {
  const html = render(<ProcessOutput sessionId={1n} id="process" live={false} />);
  expect(html).toContain("starts its project&#x27;s box");
  expect(html).toContain("Read the output");
  expect(html).not.toContain("Loading output…");
});
