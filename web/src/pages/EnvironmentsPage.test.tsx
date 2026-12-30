import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { GetConfigurationResponseSchema, InputSender, ListBoxesResponseSchema, ProjectSchema, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { boxMatches, projectBoxes, type BoxesRead } from "../lib/boxes";
import { C } from "../lib/configuration";
import { projectList } from "../lib/projects";
import { S } from "../lib/store";
import { render } from "../test/render";
import { BoxImage, BoxState } from "./BoxFacts";
import { BoxCard } from "./BoxCard";
import { BoxesCard, EnvironmentsPage } from "./EnvironmentsPage";

const project = (name: string) => create(ProjectSchema, { name, workDir: `/work/${name}` });
const card = (read: Partial<BoxesRead>) =>
  render(<BoxesCard read={{ boxes: null, readAt: null, error: "", ...read }} onAsk={() => {}} />);
const boxes = create(ListBoxesResponseSchema, {
  newBoxImage: "image:new",
  boxes: [
    { workDir: "/work/unlisted", projectName: "unlisted", image: "image:old" },
    { workDir: "/work/shop", projectName: "shop", image: "image:shop", running: true },
  ],
});

afterEach(() => {
  C.value = null;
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
  const html = card({ boxes });
  expect(html.match(/>Running</g)).toHaveLength(1);
  expect(html.match(/>Stopped</g)).toHaveLength(1);
  expect(html.match(/>No box</g)).toHaveLength(1);
  expect(html.match(/Create box/g)).toHaveLength(1);
});

it("describes a missing box without promising that its next run can start", () => {
  const row = { workDir: "/work/notes", name: "notes" };
  expect(render(<BoxState row={row} known />)).toContain("No box");
  expect(render(<BoxImage row={row} newBoxImage="image:new" />)).toBe(render(null));
  const html = render(<BoxCard workDir={row.workDir} name={row.name} read={{
    boxes: create(ListBoxesResponseSchema, { newBoxImage: "image:new" }), readAt: null, error: "",
  }} />);
  expect(html).toContain("No box");
  expect(html).toContain("New boxes use");
  expect(html).toContain("image:new");
  expect(html).not.toContain("next run");
});

it("names the image for new boxes in the environments card before a project has a box", () => {
  S.projects = [project("notes")];
  C.value = create(GetConfigurationResponseSchema, {
    saved: { newBoxImage: "image:new" }, inUse: { newBoxImage: "image:new" },
  });
  const html = render(<EnvironmentsPage />);
  expect(html).toContain("Image for new boxes");
  expect(html).toContain("image:new");
});

it("marks only a box made from another image than new boxes get", () => {
  const [old, current] = ["image:old", "image:new"].map((image) => {
    const { boxes: [box] } = create(ListBoxesResponseSchema, { boxes: [{ workDir: "/work/shop", image }] });
    return render(<BoxImage row={{ workDir: "/work/shop", name: "shop", box }} newBoxImage="image:new" />);
  });
  expect(old).toContain("Old image");
  expect(current).not.toContain("Old image");
});

it("keeps the last answer when Docker stops answering, and offers no act on it", () => {
  S.projects = [project("shop")];
  const html = card({ boxes, readAt: new Date(), error: "no answer" });
  expect(html).toContain("image:shop");
  expect(html).toMatch(/<button[^>]*(disabled|data-disabled)[^>]*aria-label="Actions on the box of shop"|aria-label="Actions on the box of shop"[^>]*disabled/);
});

it("lists the projects with an unknown state when Docker never answered", () => {
  S.projects = [project("notes"), project("shop")];
  const html = card({ error: "no answer" });
  expect(html).toContain("notes");
  expect(html).toContain("Unknown");
  expect(html).not.toContain("Create box");
  const rows = [...html.matchAll(/<tr\b[^>]*data-row=[^>]*>(.*?)<\/tr>/g)];
  expect(rows).toHaveLength(2);
  for (const [, row] of rows) {
    const cells = [...row.matchAll(/<td\b[^>]*>(.*?)<\/td>/g)];
    const image = cells[2][1].replace(/<a\b[^>]*aria-hidden="true"[^>]*><\/a>/g, "");
    expect(image).toBe("");
  }
});

it("tells running, old and missing boxes apart", () => {
  const rows = projectBoxes([project("notes"), project("shop")], boxes.boxes);
  const names = (filter: "running" | "old" | "none") => rows.filter((row) => boxMatches(row, filter, "image:shop")).map((row) => row.name);
  expect([names("running"), names("old"), names("none")]).toEqual([["shop"], ["unlisted"], ["notes"]]);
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
  expect(card({ boxes }).match(/image:shop/g)).toHaveLength(1);
});

it("says there is nothing only when the projects were read", () => {
  const none = create(ListBoxesResponseSchema, { newBoxImage: "image:new" });
  const draw = (loaded: boolean, error: string | null) => {
    Object.assign(S, { loaded, error, projects: [] });
    S.roots.clear();
    return card({ boxes: none });
  };
  expect(draw(false, null)).toContain("Loading…");
  expect(draw(false, "Read refused")).toBe(draw(true, "Read refused"));
  expect(draw(true, "Read refused")).not.toContain("No projects and no boxes yet.");
  expect(draw(true, null)).toContain("No projects and no boxes yet.");
});
