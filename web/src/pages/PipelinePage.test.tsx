import { afterEach, expect, it } from "vitest";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { C } from "../lib/configuration";
import { create } from "@bufbuild/protobuf";
import { GetConfigurationResponseSchema, ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { PipelinePage } from "./PipelinePage";

afterEach(() => {
  P.pipelines = [];
  P.ready = false;
  P.workDirs = [];
  S.error = null;
  C.value = null;
  S.projects = [];
});

it("draws a stored pipeline and says so when there is none under its number", () => {
  P.ready = true;
  P.workDirs = ["/work/other"];
  S.projects = [create(ProjectSchema, { workDir: "/work/other" })];
  P.pipelines = [checkedChange()];
  expect(render(<PipelinePage workDir="/work/shop" id="7" />)).toContain("Checked change");
  expect(render(<PipelinePage workDir="/work/shop" id="99" />)).toContain("There is no such pipeline.");
  expect(render(<PipelinePage workDir="/work/other" id="7" />)).toContain("There is no such pipeline.");
});

it("does not call an unread pipeline missing and keeps its drawing after a failed read", () => {
  S.error = "Read refused";
  let html = render(<PipelinePage workDir="/work/shop" id="7" />);
  expect(html).toContain("Try again");
  expect(html).not.toContain("There is no such pipeline.");
  P.ready = true;
  P.pipelines = [checkedChange()];
  html = render(<PipelinePage workDir="/work/shop" id="7" />);
  expect(html).toContain("Checked change");
  expect(html).toContain('aria-label="Pipeline"');
  expect(html).toContain("Try again");
});

it("names its explicit image or the default image in use", () => {
  P.ready = true;
  P.pipelines = [checkedChange()];
  C.value = create(GetConfigurationResponseSchema, { inUse: { defaultBoxImage: "image:default" } });
  const page = () => render(<PipelinePage workDir="/work/shop" id="7" />);
  expect(page()).toContain("default · image:default");
  P.pipelines[0].image = "node:22";
  expect(page()).toContain("node:22");
});

it("names the project that the back link actually opens", () => {
  P.ready = true;
  P.pipelines = [checkedChange()];
  location.hash = "#/projects/%2Fwork%2Fnotes/pipelines";
  location.hash = "#/projects/%2Fwork%2Fshop/pipelines/7";
  const html = render(<PipelinePage workDir="/work/shop" id="7" />);
  expect(html).toMatch(/href="#\/projects\/%2Fwork%2Fnotes\/pipelines"[^>]*>.*?notes<\/a>/);
});
