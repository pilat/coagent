import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { BlockKind, ProjectSchema, StartCondition } from "../gen/coagent/v1/coagent_pb";
import { storedRoot } from "../lib/runs";
import { S } from "../lib/store";
import { render } from "../test/render";
import { ProjectPage } from "./ProjectPage";

const workDir = "/work/shop";
const listed = () => create(ProjectSchema, {
  name: "shop",
  workDir,
  pipeline: { blocks: [{ kind: BlockKind.AI, startCondition: StartCondition.RUN_STARTED, model: "vendor/one" }] },
});

afterEach(() => {
  S.projects = [];
  S.roots.clear();
  S.loaded = false;
  S.error = null;
});

it("shows the listed pipeline even when the project has no runs", () => {
  S.loaded = true;
  S.projects = [listed()];
  const html = render(<ProjectPage workDir={workDir} />);
  expect(html).toContain(">Pipeline</h2>");
  expect(html).toMatch(/default model\s*<code[^>]*>vendor\/one<\/code>/);
  expect(html).toContain("starts with the run");
  expect(html).toContain(">Runs</h2>");
  expect(html).toContain("No runs here.");
});

it("shows a live root's project without inventing a pipeline", () => {
  S.loaded = true;
  S.roots.set("7", { ...storedRoot(7n), projectDir: workDir, project: "Live project" });
  const html = render(<ProjectPage workDir={workDir} />);
  expect(html).toContain("Live project");
  expect(html).not.toContain("Pipeline");
  expect(html).not.toContain("no model configured");
  expect(html).not.toContain("no pipeline");
});

it.each([null, "Read refused"])("omits the pipeline before a successful project read: %s", (error) => {
  S.projects = [];
  S.loaded = false;
  S.error = error;
  const html = render(<ProjectPage workDir={workDir} />);
  expect(html).not.toContain("Pipeline");
  expect(html).not.toContain("vendor/one");
  expect(html).not.toContain("no pipeline");
});

it("keeps the last pipeline under an error after a successful project read", () => {
  S.loaded = true;
  S.projects = [listed()];
  expect.soft(render(<ProjectPage workDir={workDir} />)).toMatch(/default model\s*<code[^>]*>vendor\/one<\/code>/);
  S.error = "Connection dropped";
  const html = render(<ProjectPage workDir={workDir} />);
  expect(html).toContain("Connection dropped");
  expect(html).toContain(">Pipeline</h2>");
  expect.soft(html).toMatch(/default model\s*<code[^>]*>vendor\/one<\/code>/);
  expect(html).toContain("starts with the run");
});

it("omits the pipeline when the listed project has none", () => {
  S.loaded = true;
  S.projects = [create(ProjectSchema, { name: "shop", workDir })];
  expect(render(<ProjectPage workDir={workDir} />)).not.toContain("Pipeline");
});
