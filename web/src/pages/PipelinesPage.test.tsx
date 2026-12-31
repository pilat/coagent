import { afterEach, expect, it } from "vitest";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { PipelinesPage } from "./PipelinesPage";

afterEach(() => {
  P.pipelines = [];
  P.ready = false;
  S.loaded = false;
  S.error = null;
});

it("lists every project's pipelines with their blocks and a way to the canvas", () => {
  P.ready = true;
  P.pipelines = [checkedChange(), { ...checkedChange(), id: 8n, workDir: "/work/notes", name: "Digest" }];
  const html = render(<PipelinesPage />);
  expect(html).toContain("Checked change");
  expect(html.match(/title="Lint"/g)).toHaveLength(2);
  expect(html).toContain('href="#/projects/%2Fwork%2Fnotes/pipelines/8"');
});

it("says so when no project has one", () => {
  P.ready = true;
  expect(render(<PipelinesPage />)).toContain("No project has a pipeline yet.");
});

it.each([null, "Read refused"])("does not call an unread list empty: %s", (error) => {
  S.loaded = true;
  S.error = error;
  const html = render(<PipelinesPage />);
  expect(html).not.toContain("No project has a pipeline yet.");
  if (error) expect(html).toContain("Try again");
});

it("keeps the listed pipelines under an error", () => {
  P.ready = true;
  P.pipelines = [checkedChange()];
  S.error = "Connection dropped";
  const html = render(<PipelinesPage />);
  expect(html).toContain("Connection dropped");
  expect(html).toContain("Try again");
  expect(html).toContain("Checked change");
});
