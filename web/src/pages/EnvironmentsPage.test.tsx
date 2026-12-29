import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { InputSender, ListBoxesResponseSchema, ProjectSchema, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { projectBoxes } from "../lib/boxes";
import { projectList } from "../lib/projects";
import { S } from "../lib/store";
import { render } from "../test/render";
import { BoxFacts } from "./BoxFacts";
import { BoxTable } from "./EnvironmentsPage";

const project = (name: string) => create(ProjectSchema, { name, workDir: `/work/${name}` });
const boxes = create(ListBoxesResponseSchema, {
  newBoxImage: "image:new",
  boxes: [
    { workDir: "/work/unlisted", projectName: "unlisted", image: "image:old" },
    { workDir: "/work/shop", projectName: "shop", image: "image:shop", running: true },
  ],
});

afterEach(() => {
  S.loaded = false;
  S.error = null;
  S.projects = [];
  S.roots = new Map();
});

it("joins boxes to projects by folder and keeps the box of a project that is not listed", () => {
  const rows = projectBoxes([project("notes"), project("shop")], boxes.boxes);
  expect(rows.map((row) => [row.name, row.box?.image])).toEqual([
    ["notes", undefined],
    ["shop", "image:shop"],
    ["unlisted", "image:old"],
  ]);
});

it("shows a running, a stopped and a missing box", () => {
  S.projects = [project("notes"), project("shop")];
  const html = render(<BoxTable boxes={boxes} />);
  expect(html.match(/Running/g)).toHaveLength(1);
  expect(html.match(/Stopped/g)).toHaveLength(1);
  expect(html.match(/No box\. New boxes are created from/g)).toHaveLength(1);
  expect(html.match(/image:new/g)).toHaveLength(1);
});

it("describes a missing box without promising that its next run can start", () => {
  const html = render(<BoxFacts newBoxImage="image:new" />);
  expect.soft(html.match(/No box[^<]+/g)).toEqual(["No box. New boxes are created from "]);
  expect.soft(html.includes("next run")).toBe(false);
});

it("keeps live-root projects and lists their boxes once", () => {
  S.projects = [project("notes")];
  for (const id of [1n, 2n]) {
    S.roots.set(String(id), {
      id,
      key: String(id),
      project: "shop",
      projectDir: "/work/shop",
      title: "Task",
      scheduled: false,
      model: "model",
      effort: "",
      status: "active",
      over: true,
      orch: false,
      temp: false,
      at: 1000,
      state: RuntimeState.IDLE,
      ask: InputSender.HUMAN,
    });
  }
  expect(projectBoxes(projectList(), boxes.boxes).map((row) => [row.workDir, row.box?.image])).toEqual([
    ["/work/notes", undefined],
    ["/work/shop", "image:shop"],
    ["/work/unlisted", "image:old"],
  ]);
  expect(render(<BoxTable boxes={boxes} />).match(/image:shop/g)).toHaveLength(1);
});

it("says there is nothing only when the projects were read", () => {
  const none = create(ListBoxesResponseSchema, { newBoxImage: "image:new" });
  const draw = (loaded: boolean, error: string | null) => {
    Object.assign(S, { loaded, error, projects: [] });
    S.roots.clear();
    return render(<BoxTable boxes={none} />);
  };
  expect(draw(false, null)).toContain("Loading…");
  expect(draw(false, "Read refused")).toBe(draw(true, "Read refused"));
  expect(draw(true, "Read refused")).not.toContain("No projects and no boxes yet.");
  expect(draw(true, null)).toContain("No projects and no boxes yet.");
});
