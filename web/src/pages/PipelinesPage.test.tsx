import { afterEach, expect, it, vi } from "vitest";
import * as listView from "../lib/listView";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { PipelinesPage } from "./PipelinesPage";
import { ProjectPipelines } from "./ProjectPipelines";
import { PipelinesTable } from "./PipelinesTable";

afterEach(() => {
  P.pipelines = [];
  P.ready = false;
  S.loaded = false;
  S.error = null;
  vi.restoreAllMocks();
});

it("filters to pipelines with an active schedule in both lists", () => {
  const scheduled = { ...checkedChange(), name: "Scheduled pipeline" };
  const paused = { ...checkedChange(), id: 9n, name: "Paused pipeline" };
  paused.schedules[0].paused = true;
  scheduled.schedules.push({ ...paused.schedules[0] });
  const manual = { ...checkedChange(), id: 8n, name: "Manual pipeline", schedules: [] };
  P.ready = true;
  P.pipelines = [scheduled, manual, paused];
  vi.spyOn(listView, "useListView").mockReturnValue([
    { filter: "scheduled", text: "", sort: { by: "Pipeline", desc: false }, page: 1 }, vi.fn(),
  ]);
  const read = { pipelines: P.pipelines, known: () => true, ready: true, error: "", retry: vi.fn() };
  const project = render(<ProjectPipelines workDir={scheduled.workDir} read={read} />);
  for (const html of [render(<PipelinesPage />), project]) {
    expect(html).toContain("Scheduled pipeline");
    expect(html).toContain("Next start");
    expect(html).not.toContain("Paused pipeline");
    expect(html).not.toContain("Manual pipeline");
  }
  P.pipelines = [paused];
  expect(render(<PipelinesPage />)).toContain("No pipeline starts by a schedule.");
});

it("lists every project's pipelines with their blocks and a way to the canvas", () => {
  P.ready = true;
  P.pipelines = [checkedChange(), { ...checkedChange(), id: 8n, workDir: "/work/notes", name: "Digest" }];
  const html = render(<PipelinesPage />);
  expect(html).toContain("Checked change");
  expect(html.match(/title="Lint"/g)).toHaveLength(2);
  expect(html).toContain('href="#/projects/%2Fwork%2Fnotes/pipelines/8"');
});

it("puts Run before Remove in both pipeline lists", () => {
  const pipeline = checkedChange();
  P.ready = true;
  P.pipelines = [pipeline];
  const read = { pipelines: [pipeline], known: () => true, ready: true, error: "", retry: vi.fn() };
  for (const html of [render(<PipelinesPage />), render(<ProjectPipelines workDir={pipeline.workDir} read={read} />)]) {
    expect(html).toMatch(/aria-label="Run Checked change"[\s\S]*aria-label="Remove Checked change"/);
  }
});

it("keeps the project table mounted when the last scheduled row leaves and a manual pipeline remains", () => {
  const manual = { ...checkedChange(), schedules: [] };
  const read = { pipelines: [manual], known: () => true, ready: true, error: "", retry: vi.fn() };
  vi.spyOn(listView, "useListView").mockReturnValue([
    { filter: "scheduled", text: "", sort: { by: "Pipeline", desc: false }, page: 1 }, vi.fn(),
  ]);
  const panel = ProjectPipelines({ workDir: manual.workDir, read });
  const table = panel?.props.children?.find((child: React.ReactElement | null) => child?.type === PipelinesTable);
  expect(table?.props.pipelines).toEqual([]);
  expect(render(panel)).toContain("No pipeline in this project starts by a schedule.");
});

it("offers the first pipelines when an empty project still has the Scheduled filter selected", () => {
  vi.spyOn(listView, "useListView").mockReturnValue([
    { filter: "scheduled", text: "", sort: { by: "Pipeline", desc: false }, page: 1 }, vi.fn(),
  ]);
  const read = { pipelines: [], known: () => true, ready: true, error: "", retry: vi.fn() };
  const html = render(<ProjectPipelines workDir="/work/shop" read={read} />);
  expect(html).toContain("Blank pipeline");
  expect(html).toContain("Implement, check, push");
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
