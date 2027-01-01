import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema, ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { EnvironmentsPage } from "./EnvironmentsPage";
import { PipelinePage } from "./PipelinePage";
import { PipelinesPage } from "./PipelinesPage";
import { ProjectPage } from "./ProjectPage";
import { ProjectsPage } from "./ProjectsPage";
import { SessionsPage } from "./SessionsPage";

vi.mock("../lib/boxes", async (original) => ({
  ...await original<typeof import("../lib/boxes")>(),
  useBoxes: () => ({ boxes: create(ListBoxesResponseSchema), readAt: null, error: "" }),
}));

afterEach(() => {
  Object.assign(P, { ready: false, pipelines: [], error: "" });
  S.loaded = false;
  S.error = null;
  S.projects = [];
  S.roots.clear();
  C.value = null;
});

it("keeps a pipeline failure with Try again only in views that show pipelines", () => {
  Object.assign(P, { ready: true, pipelines: [checkedChange()], error: "Pipelines refused" });
  S.loaded = true;
  S.projects = [create(ProjectSchema, { name: "shop", workDir: "/work/shop" })];
  for (const html of [
    render(<PipelinesPage />),
    render(<ProjectPage workDir="/work/shop" tab="pipelines" />),
    render(<ProjectPage workDir="/work/shop" tab="environment" />),
    render(<PipelinePage workDir="/work/shop" id="7" />),
    render(<EnvironmentsPage />),
  ]) {
    expect(html).toContain("Pipelines refused");
    expect(html).toContain("Try again");
    expect(html).toContain("Checked change");
  }
  for (const html of [
    render(<ProjectsPage />),
    render(<SessionsPage />),
    render(<ProjectPage workDir="/work/shop" tab="runs" />),
  ]) {
    expect(html).not.toContain("Pipelines refused");
  }
});

it("shows a failed first pipeline read rather than loading or an empty list", () => {
  Object.assign(P, { ready: false, pipelines: [], error: "Pipelines refused" });
  S.loaded = true;
  for (const html of [render(<PipelinesPage />), render(<EnvironmentsPage />)]) {
    expect(html).toContain("Pipelines refused");
    expect(html).toContain("Try again");
    expect(html).not.toContain("Loading…");
    expect(html).not.toContain("No project has a pipeline yet.");
    expect(html).not.toContain("No projects and no boxes yet.");
  }
});
