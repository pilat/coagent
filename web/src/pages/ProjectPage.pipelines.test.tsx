import { afterEach, expect, it } from "vitest";
import { create } from "@bufbuild/protobuf";
import { ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { ProjectPage } from "./ProjectPage";

afterEach(() => {
  P.pipelines = [];
  P.ready = false;
  P.workDirs = [];
  S.loaded = false;
  S.error = null;
  S.projects = [];
});

it("says that there is no pipeline only once it knows", () => {
  const draw = () => render(<ProjectPage workDir="/work/shop" tab="pipelines" />);
  S.loaded = true;
  S.projects = [create(ProjectSchema, { workDir: "/work/shop", name: "shop" })];
  expect(draw()).not.toContain("This project has no pipeline.");
  P.ready = true;
  P.workDirs = ["/work/shop"];
  expect(draw()).toContain("This project has no pipeline.");
  P.pipelines = [checkedChange()];
  expect(draw()).not.toContain("This project has no pipeline.");
  expect(draw()).toContain('href="#/projects/%2Fwork%2Fshop/pipelines/7"');
});
