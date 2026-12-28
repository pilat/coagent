import { expect, it } from "vitest";
import { useRoute } from "../lib/route";
import { render } from "../test/render";
import { CallView } from "./CallView";
import { Disclosure } from "./Disclosure";
import { Prose } from "./Prose";
import { Time } from "./Time";

it("renders links from the current route without a DOM", () => {
  location.hash = "#/runs/7/call/7/call";
  function Link() {
    const route = useRoute();
    return <span>{route.page}</span>;
  }
  expect(render(<Link />)).toContain("<span>run</span>");
  location.hash = "";
});

it("shows a time only when supplied and keeps a disclosure closed", () => {
  const html = render(<><Time /><Time at="12:34" /><Disclosure label="More" closed="Preview">Full text</Disclosure></>);
  expect(html).toContain("12:34");
  expect(html).toContain('aria-expanded="false"');
  expect(html).toContain("Preview");
  expect(html).not.toContain("Full text");
});

it("uses safe Markdown and shows a call loading before its read", () => {
  const html = render(<><Prose text="**Answer** ![remote](https://example.test/image.png)" /><CallView owner={7n} id="call" live={false} /></>);
  expect(html).toContain("<strong>Answer</strong>");
  expect(html).not.toContain("<img");
  expect(html).toContain("Loading the call…");
});
