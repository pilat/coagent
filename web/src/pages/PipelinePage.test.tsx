import { afterEach, expect, it, vi } from "vitest";
import { dropPipeline, holdPipeline, P, savedPipeline } from "../lib/pipelines";
import { forgetToken, saveToken } from "../lib/token";
import { S } from "../lib/store";
import { C } from "../lib/configuration";
import { create } from "@bufbuild/protobuf";
import { GetConfigurationResponseSchema, ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { PipelineEditor } from "../pipeline/PipelineEditor";
import { PipelinePage } from "./PipelinePage";

vi.mock("../pipeline/PipelineEditor", async (original) => {
  const real = await original<typeof import("../pipeline/PipelineEditor")>();
  return { PipelineEditor: vi.fn(real.PipelineEditor) };
});

afterEach(() => {
  dropPipeline(45n);
  forgetToken();
  P.pipelines = [];
  P.ready = false;
  P.workDirs = [];
  S.error = null;
  C.value = null;
  S.projects = [];
});

it("does not carry a scoped save to another address or token, or past its own removal", () => {
  const saved = { ...checkedChange(), workDir: "/work/hidden", id: 45n };
  saveToken("first");
  holdPipeline(saved);
  expect(savedPipeline("/work/hidden", "45")).toBe(saved);
  expect(savedPipeline("/work/other", "45")).toBeUndefined();
  expect(savedPipeline("/work/hidden", "46")).toBeUndefined();
  dropPipeline(45n);
  expect(savedPipeline("/work/hidden", "45")).toBeUndefined();
  holdPipeline(saved);
  saveToken("second");
  expect(savedPipeline("/work/hidden", "45")).toBeUndefined();
});

it("opens its just-created hidden-folder pipeline immediately before the scoped list answers", () => {
  P.ready = true;
  P.workDirs = ["/work/other"];
  const saved = { ...checkedChange(), workDir: "/work/hidden", name: "Created here", id: 45n };
  holdPipeline(saved);
  const page = render(<PipelinePage workDir={saved.workDir} id="45" />);
  expect(page).toContain("Created here");
  expect(page).toContain('aria-label="Pipeline"');
  expect(page).not.toContain("There is no such pipeline.");
  expect(P.pipelines).not.toContainEqual(saved);
});

it("uses the quiet text token for Undo and the header Remove button", () => {
  P.ready = true;
  P.pipelines = [checkedChange()];
  const html = render(<PipelinePage workDir="/work/shop" id="7" />);
  const buttons = html.match(/<button\b[^>]*>/g) ?? [];
  const quiet = buttons.filter((button) => button.includes('data-variant="subtle"'));
  expect(quiet).toHaveLength(2);
  quiet.forEach((button) => expect(button).toContain("var(--ui-text-secondary)"));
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

it("opens the example as an unsaved draft and an unknown pipeline as nothing", () => {
  P.ready = true;
  P.workDirs = ["/work/shop"];
  const example = render(<PipelinePage workDir="/work/shop" id="example" />);
  expect(example).toContain("Unsaved changes");
  expect(example).toContain("Implement check push");
  expect(example).toContain("The command that checks this project");
  expect(render(<PipelinePage workDir="/work/shop" id="new" />)).not.toContain("Unsaved changes");
  expect(render(<PipelinePage workDir="/work/shop" id="99" />)).toContain("There is no such pipeline.");
});

it("gives a stored draft its own address in the place of the draft's", () => {
  const replace = vi.spyOn(location, "replace");
  render(<PipelinePage workDir="/work/shop" id="new" />);
  vi.mocked(PipelineEditor).mock.calls.at(-1)![0].onStored(checkedChange());
  expect(replace).toHaveBeenCalledExactlyOnceWith("#/projects/%2Fwork%2Fshop/pipelines/7");
  replace.mockRestore();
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
  expect(page()).toContain("Default image: image:default");
  expect(page()).toContain('aria-label="Image default"');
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
