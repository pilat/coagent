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

it("offers three ways to a first pipeline only once it knows that there is none", () => {
  const draw = () => render(<ProjectPage workDir="/work/shop" tab="pipelines" />);
  S.loaded = true;
  S.projects = [create(ProjectSchema, { workDir: "/work/shop", name: "shop" })];
  expect(draw()).not.toContain("Blank pipeline");
  P.ready = true;
  P.workDirs = ["/work/shop"];
  expect(draw()).toContain('href="#/projects/%2Fwork%2Fshop/pipelines/new"');
  expect(draw()).toContain('href="#/projects/%2Fwork%2Fshop/pipelines/example"');
  expect(draw()).toMatch(/href="#\/projects\/%2Fwork%2Fshop\/chat"[^>]*>.*Ask the project/);
  P.pipelines = [checkedChange()];
  expect(draw()).not.toContain("Blank pipeline");
  expect(draw()).toContain('href="#/projects/%2Fwork%2Fshop/pipelines/7"');
});
