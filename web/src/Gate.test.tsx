import { afterEach, expect, it } from "vitest";
import { Gate } from "./Gate";
import { render } from "./test/render";

afterEach(() => { location.hash = ""; });

it("keeps the sign-in brand plain and the requested address intact", () => {
  location.hash = "#/runs/27";
  const html = render(<Gate notice={null} />);
  expect(html).toContain("coagent");
  expect(html).not.toContain('aria-label="coagent, home"');
  expect(html).not.toMatch(/<a\b[^>]*href="#\/runs"/);
  expect(location.hash).toBe("#/runs/27");
});
