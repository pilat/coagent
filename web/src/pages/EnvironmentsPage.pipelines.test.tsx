import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema, PipelineSchema, ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { projectBoxes } from "../lib/boxes";
import { discovery } from "../lib/client";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { render } from "../test/render";
import { BoxCard } from "./BoxCard";
import { BoxUse } from "./BoxUse";
import { questionOf } from "./BoxDialog";
import { BoxesCard } from "./EnvironmentsPage";

const project = create(ProjectSchema, { name: "shop", workDir: "/work/shop" });
const pipeline = create(PipelineSchema, {
  id: 8n,
  workDir: project.workDir,
  name: "Check storefront",
  image: "node:22",
});
const boxes = create(ListBoxesResponseSchema, { defaultBoxImage: "image:default" });
const read = { boxes, readAt: null, error: "" };
const table = () => render(<BoxesCard read={read} onAsk={() => {}} />);

afterEach(() => {
  P.pipelines = [];
  P.ready = false;
  P.workDirs = [];
  S.projects = [];
  S.roots.clear();
  S.loaded = false;
  S.error = null;
  vi.restoreAllMocks();
});

it("lists an image that a pipeline names before its box exists", async () => {
  Object.assign(P, { ready: true, pipelines: [pipeline], workDirs: [project.workDir] });
  S.projects = [project];
  const rows = projectBoxes([project], [], P.pipelines);
  expect(rows.map(({ image, box }) => [image, !!box])).toEqual([["", false], ["node:22", false]]);
  const html = table();
  const images = html.match(/<code[^>]*>(.*?)<\/code>/g)?.map((code) => code.replace(/<[^>]*>/g, ""));
  expect(images).toContain("node:22");
  expect(html.match(/>No box</g)).toHaveLength(2);
  expect(html).toContain('href="#/projects/%2Fwork%2Fshop/pipelines/8"');
  expect(html).toContain("Check storefront</a>");
  const createBox = vi.spyOn(discovery, "createBox").mockResolvedValue({} as never);
  vi.spyOn(discovery, "listBoxes").mockResolvedValue(boxes);
  await questionOf("create", rows[1], false).run(rows[1]);
  expect(createBox).toHaveBeenCalledExactlyOnceWith({ workDir: project.workDir, forImage: "node:22" });
});

it("says when no pipeline uses a box any more", () => {
  P.ready = true;
  P.workDirs = [project.workDir];
  S.projects = [project];
  const listed = create(ListBoxesResponseSchema, {
    boxes: [{ workDir: project.workDir, forImage: "node:22", image: "node:22" }],
  });
  const rows = projectBoxes([project], listed.boxes, []);
  const named = rows.find(({ image }) => image === "node:22")!;
  for (const html of [
    render(<BoxesCard read={{ ...read, boxes: listed }} onAsk={() => {}} />),
    render(<BoxCard row={named} read={{ ...read, boxes: listed }} />),
  ]) {
    expect(html).toContain("Used by");
    expect(html).toMatch(/color:var\(--mantine-color-dimmed\)[^>]*>No pipeline</);
  }
});

it("says nothing about use before the pipelines are read", () => {
  S.projects = [project];
  const html = table();
  expect(html).not.toContain("No pipeline");
  expect(html).not.toContain(">Sessions<");
  expect(html).not.toContain("Check storefront");
});

it("does not call environments empty before the pipeline images are known", () => {
  S.loaded = true;
  expect(table()).toContain("Loading…");
  expect(table()).not.toContain("No projects and no boxes yet.");
  P.ready = true;
  expect(table()).toContain("No projects and no boxes yet.");
});

it("names sessions and only the pipelines without an image for the default box", () => {
  P.ready = true;
  P.workDirs = [project.workDir];
  P.pipelines = [pipeline, create(PipelineSchema, { ...pipeline, id: 9n, name: "Check documents", image: "" })];
  S.projects = [project];
  const [row] = projectBoxes([project], [], P.pipelines);
  const html = render(<BoxCard row={row} read={read} />);
  expect(html).toContain(">Sessions<");
  expect(html).toContain("Check documents</a>");
  expect(html).not.toContain("Check storefront");
});

it("separates box uses with dimmed commas outside links and keeps each comma with its entry", () => {
  P.ready = true;
  P.workDirs = [project.workDir];
  P.pipelines = [
    create(PipelineSchema, { ...pipeline, name: "Checked change", image: "" }),
    create(PipelineSchema, { ...pipeline, id: 9n, name: "Reviewed change", image: "" }),
  ];
  const [row] = projectBoxes([project], [], P.pipelines);
  const html = render(<BoxUse row={row} />);
  expect(html.replace(/<[^>]*>/g, "")).toContain("Sessions,Checked change,Reviewed change");
  expect(html.match(/color:var\(--mantine-color-dimmed\)[^>]*>,<\/span>/g)).toHaveLength(2);
  expect(html).toMatch(/Checked change<\/a><span[^>]*>,<\/span>/);
  expect(html).toContain("Reviewed change</a>");
});

it("lets a forty-character pipeline name shrink and break anywhere inside a box usage entry", () => {
  const name = "PipelineNameWithoutSpacesForWrapping".padEnd(40, "X");
  P.ready = true;
  P.workDirs = [project.workDir];
  P.pipelines = [create(PipelineSchema, { ...pipeline, name, image: "" })];
  const [row] = projectBoxes([project], [], P.pipelines);
  const html = render(<BoxUse row={row} />);
  expect(name).toHaveLength(40);
  expect(html).toContain(`${name}</a>`);
  expect(html).toMatch(/<span[^>]*min-width:0;overflow-wrap:anywhere[^>]*><a/);
});
