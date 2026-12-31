import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { useBoxes } from "../lib/boxes";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { usePipelines } from "../lib/usePipelines";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { BoxesCard } from "./EnvironmentsPage";
import { PipelinePage } from "./PipelinePage";
import { ProjectPage } from "./ProjectPage";

vi.mock("../lib/usePipelines", () => ({ usePipelines: vi.fn() }));
vi.mock("../lib/boxes", async (original) => ({
  ...await original<typeof import("../lib/boxes")>(),
  useBoxes: vi.fn(() => ({ boxes: null, readAt: null, error: "" })),
}));

const pipeline = { ...checkedChange(), image: "node:new" };
const scoped = (known: boolean, pipelines = [pipeline], error = "") => ({
  pipelines, known: () => known, ready: known, error, retry: vi.fn(),
});
const boxes = create(ListBoxesResponseSchema, {
  boxes: [{ workDir: "/work/shop", projectName: "shop", forImage: "node:old", image: "node:old" }],
});
const read = { boxes, readAt: null, error: "" };

afterEach(() => {
  P.ready = false;
  P.pipelines = [];
  S.projects = [];
  S.loaded = false;
  S.error = null;
  vi.restoreAllMocks();
  vi.mocked(useBoxes).mockReturnValue({ boxes: null, readAt: null, error: "" });
});

it("waits for scoped pipelines before calling an unlisted project empty or a pipeline removed", () => {
  P.ready = true;
  S.loaded = true;
  vi.mocked(usePipelines).mockReturnValue(scoped(false, []));
  expect(render(<ProjectPage workDir="/work/shop" tab="pipelines" />)).not.toContain("This project has no pipeline.");
  expect(render(<PipelinePage workDir="/work/shop" id="7" />)).not.toContain("There is no such pipeline.");
});

it("draws an idle unlisted project's explicitly read pipeline without adding it to the global list", () => {
  P.ready = true;
  S.loaded = true;
  vi.mocked(usePipelines).mockReturnValue(scoped(true));
  expect(render(<ProjectPage workDir="/work/shop" tab="pipelines" />)).toContain("Checked change");
  const html = render(<PipelinePage workDir="/work/shop" id="7" />);
  expect(html).toContain("Checked change");
  expect(html).toContain('aria-label="Pipeline"');
  expect(P.pipelines).toEqual([]);
});

it("reads unlisted box projects once and lists their pipeline images before a box exists", () => {
  P.ready = true;
  vi.mocked(usePipelines).mockReturnValue(scoped(false, []));
  let html = render(<BoxesCard read={read} onAsk={vi.fn()} />);
  expect(html).not.toContain("No pipeline");
  vi.mocked(usePipelines).mockReturnValue(scoped(true));
  html = render(<BoxesCard read={read} onAsk={vi.fn()} />);
  expect(usePipelines).toHaveBeenLastCalledWith(["/work/shop"]);
  const images = html.match(/<code[^>]*>(.*?)<\/code>/g)?.map((code) => code.replace(/<[^>]*>/g, ""));
  expect(images).toContain("node:new");
  expect(html).toContain("Checked change</a>");
  expect(html).toContain(">No box<");
  vi.mocked(useBoxes).mockReturnValue(read);
  const project = render(<ProjectPage workDir="/work/shop" tab="environment" />);
  expect(project).toContain("Box for node:new");
  expect(project).toContain("Checked change</a>");
  expect(project).toContain(">No box<");
});

it("retains scoped drawings and named image rows with Try again after a refresh fails", () => {
  P.ready = true;
  S.loaded = true;
  vi.mocked(usePipelines).mockReturnValue(scoped(true, [pipeline], "Scoped refresh refused"));
  for (const html of [
    render(<PipelinePage workDir="/work/shop" id="7" />),
    render(<ProjectPage workDir="/work/shop" tab="pipelines" />),
    render(<BoxesCard read={read} onAsk={vi.fn()} />),
  ]) {
    expect(html).toContain("Checked change");
    expect(html).toContain("Scoped refresh refused");
    expect(html).toContain("Try again");
  }
});
