import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { BlockKind, ProjectSchema, StartCondition } from "../gen/coagent/v1/coagent_pb";
import { projectList } from "../lib/projects";
import { storedRoot } from "../lib/runs";
import { S } from "../lib/store";
import { render } from "../test/render";
import { PipelinesPage } from "./PipelinesPage";

const ai = { kind: BlockKind.AI, startCondition: StartCondition.RUN_STARTED };

afterEach(() => {
  S.projects = [];
  S.loaded = false;
  S.error = null;
  S.roots.clear();
});

it("draws the blocks that the server sent for each project", () => {
  S.loaded = true;
  S.projects = [
    create(ProjectSchema, { name: "shop", workDir: "/work/shop", pipeline: { blocks: [{ ...ai, model: "vendor/one" }] } }),
    create(ProjectSchema, { name: "notes", workDir: "/work/notes", pipeline: { blocks: [ai] } }),
    create(ProjectSchema, { name: "bare", workDir: "/work/bare" }),
  ];
  const html = render(<PipelinesPage />);
  expect(html).toMatch(/default model\s*<code[^>]*>vendor\/one<\/code>/);
  expect(html.match(/starts with the run/g)).toHaveLength(2);
  expect(html.match(/no model configured/g)).toHaveLength(1);
  expect(html).toContain("bare");
});

it("says so when there is no project", () => {
  S.loaded = true;
  expect(render(<PipelinesPage />)).toContain("No pipelines to show.");
});

it("shows no pipelines when only a live root's project is known", () => {
  S.loaded = true;
  S.projects = [];
  S.roots.set("7", { ...storedRoot(7n), projectDir: "/work/shop", project: "shop" });
  expect(projectList().map((project) => project.workDir)).toEqual(["/work/shop"]);
  const html = render(<PipelinesPage />);
  expect(html).toContain("No pipelines to show.");
  expect(html).not.toContain("No projects yet.");
  expect(html).not.toContain("shop");
});

it.each([null, "Read refused"])("does not call an unread project list empty: %s", (error) => {
  S.error = error;
  const html = render(<PipelinesPage />);
  expect(html).not.toContain("No pipelines to show.");
  expect(html).not.toContain("no model configured");
});
