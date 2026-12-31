import { afterEach, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { ListBoxesResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { render } from "../test/render";
import { BoxesCard, EnvironmentsPage } from "./EnvironmentsPage";
import { PipelinePage } from "./PipelinePage";

vi.mock("../lib/boxes", async (original) => ({
  ...await original<typeof import("../lib/boxes")>(),
  useBoxes: () => ({ boxes: null, error: "Docker refused", readAt: null }),
}));

afterEach(() => {
  Object.assign(P, { ready: false, pipelines: [], workDirs: [], error: "" });
  Object.assign(S, { loaded: false, projects: [], error: null });
  S.roots.clear();
  C.value = null;
});

it("shows a failed pipeline read without an empty framed card", () => {
  P.error = "Pipelines refused";
  const html = render(<PipelinePage workDir="/work/shop" id="7" />);
  expect(html).toContain("Pipelines refused");
  expect(html).toContain("Try again");
  expect(html).not.toContain("<section");
});

it("shows a failed Docker read without an empty framed card when there are no projects", () => {
  S.loaded = true;
  const html = render(<EnvironmentsPage />);
  expect(html).toContain("Docker refused");
  expect(html).toContain("Docker does not answer");
  expect(html).not.toContain("<section");
});

it.each([
  ["none", "unread", "Loading…"],
  ["none", "read", "Loading…"],
  ["none", "failed", "Try again"],
  ["kept", "unread", "Loading…"],
  ["kept", "read", "No projects and no boxes yet."],
  ["kept", "failed", "Try again"],
  ["failed", "unread", ""],
  ["failed", "read", ""],
  ["failed", "failed", "Try again"],
  ["kept failed", "unread", ""],
  ["kept failed", "read", "No projects and no boxes yet."],
  ["kept failed", "failed", "Try again"],
])("shows a card only with content: boxes %s, pipelines %s", (boxState, pipelines, content) => {
  S.loaded = true;
  P.ready = pipelines === "read";
  P.error = pipelines === "failed" ? "Pipelines refused" : "";
  const boxes = boxState.includes("kept") ? create(ListBoxesResponseSchema) : null;
  const error = boxState.includes("failed") ? "Docker refused" : "";
  const html = render(<BoxesCard read={{ boxes, error, readAt: null }} onAsk={() => {}} />);
  expect(html.includes("<section")).toBe(!!content);
  if (content) expect(html).toContain(content);
});
