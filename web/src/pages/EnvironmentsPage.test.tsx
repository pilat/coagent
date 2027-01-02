import { create } from "@bufbuild/protobuf";
import { MantineProvider, Tooltip } from "@mantine/core";
import { afterEach, expect, it } from "vitest";
import type { ReactNode } from "react";
import { GetConfigurationResponseSchema, InputSender, ListBoxesResponseSchema, ProjectSchema, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { boxKey, boxMatches, projectBoxes, type BoxesRead } from "../lib/boxes";
import { works } from "../lib/boxWorkState";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { projectList } from "../lib/projects";
import { S } from "../lib/store";
import { render as draw } from "../test/render";
import { BoxImage, BoxState } from "./BoxFacts";
import { BoxCard } from "./BoxCard";
import { BoxesCard, EnvironmentsPage } from "./EnvironmentsPage";

const render = (node: ReactNode) => draw(node).replace(
  /(<code\b[^>]*>)(.*?)<\/code>/g,
  (_, open: string, value: string) => `${open}${value.replace(/<[^>]*>/g, "")}</code>`,
);

const project = (name: string) => create(ProjectSchema, { name, workDir: `/work/${name}` });
const card = (read: Partial<BoxesRead>) =>
  render(<BoxesCard read={{ boxes: null, readAt: null, error: "", ...read }} onAsk={() => {}} />);
const boxes = create(ListBoxesResponseSchema, {
  defaultBoxImage: "image:new",
  boxes: [
    { workDir: "/work/unlisted", projectName: "unlisted", image: "image:old" },
    { workDir: "/work/shop", projectName: "shop", image: "image:shop", running: true },
  ],
});

afterEach(() => {
  C.value = null;
  P.ready = false;
  P.pipelines = [];
  P.workDirs = [];
  S.loaded = false;
  S.error = null;
  S.projects = [];
  S.roots = new Map();
  works.clear();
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
  const row = { workDir: "/work/notes", name: "notes", image: "", shared: false };
  expect(render(<BoxState row={row} known />)).toContain("No box");
  expect(render(<BoxImage row={row} defaultBoxImage="image:new" />)).toBe(render(null));
  const html = render(<BoxCard row={row} read={{
    boxes: create(ListBoxesResponseSchema, { defaultBoxImage: "image:new" }), readAt: null, error: "",
  }} />);
  expect(html).toContain("No box");
  expect(html).toContain("Default image");
  expect(html).toContain("image:new");
  expect(html).not.toContain("next run");
});

it("names the default image in the environments card before a project has a box", () => {
  S.projects = [project("notes")];
  C.value = create(GetConfigurationResponseSchema, {
    saved: { defaultBoxImage: "image:new" }, inUse: { defaultBoxImage: "image:new" },
  });
  const html = render(<EnvironmentsPage />);
  expect(html).toContain("Default image");
  expect(html).toContain("image:new");
});

it("marks only a box made from another image than new boxes get", () => {
  const [old, current] = ["image:old", "image:new"].map((image) => {
    const { boxes: [box] } = create(ListBoxesResponseSchema, { boxes: [{ workDir: "/work/shop", image }] });
    return render(<BoxImage row={{ workDir: "/work/shop", name: "shop", image: "", shared: false, box }} defaultBoxImage="image:new" />);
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
    const image = cells[4][1].replace(/<a\b[^>]*aria-hidden="true"[^>]*><\/a>/g, "");
    expect(image).toBe("");
  }
});

it("shows a short copyable container id in the table and card", () => {
  const containerId = "a".repeat(64);
  const listed = create(ListBoxesResponseSchema, { boxes: [{ workDir: "/work/shop", image: "image:used", containerId }] });
  S.projects = [project("shop")];
  const [row] = projectBoxes(S.projects, listed.boxes);
  for (const html of [card({ boxes: listed }), render(<BoxCard row={row} read={{ boxes: listed, readAt: null, error: "" }} />)]) {
    expect(html).toContain(`>${containerId.slice(0, 12)}</code>`);
    expect(html).toContain('aria-label="Copy container ID"');
    expect(html).not.toContain(containerId);
  }
});

it.each([true, false])("keeps the image and disables Stop while the box is stopping (Docker running: %s)", (running) => {
  S.projects = [project("shop")];
  const listed = create(ListBoxesResponseSchema, { boxes: [{ workDir: "/work/shop", image: "image:shop", running }] });
  const [row] = projectBoxes(S.projects, listed.boxes);
  works.set(boxKey(row), { target: row, word: "Stopping…", since: Date.now(), error: "" });
  const html = card({ boxes: listed });
  expect(html).toContain("Stopping…");
  expect(html).toContain("image:shop");
  const stop = html.match(/<button\b[^>]*aria-label="Stop the box of shop"[^>]*>/)?.[0];
  expect(stop).toContain(' disabled=""');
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
  P.ready = true;
  const none = create(ListBoxesResponseSchema, { defaultBoxImage: "image:new" });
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

it("does not claim there are no boxes when the first box read failed", () => {
  P.ready = true;
  S.loaded = true;
  const html = card({ error: "Box read refused" });
  expect(html).not.toContain("No projects and no boxes yet.");
  expect(html).not.toContain("Loading…");
});

const several = create(ListBoxesResponseSchema, {
  defaultBoxImage: "image:new",
  boxes: [
    { workDir: "/work/shop", projectName: "shop", image: "node:22", forImage: "node:22", running: true },
    { workDir: "/work/shop", projectName: "shop", image: "image:new" },
    { workDir: "/work/shop", projectName: "shop", image: "sha256:" + "a".repeat(16), forImage: "golang:1.25" },
  ],
});

it("lists a project's box for the default image first and one for each image that pipelines name", () => {
  const rows = projectBoxes([project("shop"), project("notes")], several.boxes);
  expect(rows.map((row) => [row.name, row.image, !!row.box, row.shared])).toEqual([
    ["shop", "", true, true],
    ["shop", "golang:1.25", true, true],
    ["shop", "node:22", true, true],
    ["notes", "", false, false],
  ]);
  expect(new Set(rows.map(boxKey)).size).toBe(4);
});

it("calls a named image old only when its name means another image by now", () => {
  const rows = projectBoxes([project("shop")], several.boxes);
  expect(rows.filter((row) => boxMatches(row, "old", "image:new")).map((row) => row.image)).toEqual(["golang:1.25"]);
  expect(render(<BoxImage row={rows[1]} defaultBoxImage="image:new" />)).toContain("golang:1.25");
});

it("keeps a named box distinct from a folder containing a newline", () => {
  expect(boxKey({ workDir: "/work/shop", image: "node:22" })).not.toBe(boxKey({ workDir: "/work/shop\nnode:22", image: "" }));
});

it.each(["", "sha256:"])("shortens a Docker-reported %s image id in the table and card with its full tooltip", (prefix) => {
  const image = prefix + "a".repeat(64);
  const listed = create(ListBoxesResponseSchema, { defaultBoxImage: "image:new", boxes: [{ workDir: "/work/shop", image }] });
  const [row] = projectBoxes([project("shop")], listed.boxes);
  S.projects = [project("shop")];
  const theme = { components: { Tooltip: Tooltip.extend({ defaultProps: { opened: true, withinPortal: false } }) } };
  for (const view of [
    <BoxesCard read={{ boxes: listed, readAt: null, error: "" }} onAsk={() => {}} />,
    <BoxCard row={row} read={{ boxes: listed, readAt: null, error: "" }} />,
  ]) {
    const html = render(<MantineProvider theme={theme}>{view}</MantineProvider>);
    expect(html).toContain(`>${"a".repeat(12)}</code>`);
    expect(html).not.toContain(`>${image}</code>`);
    expect(html).toContain(`role="tooltip">${image}</div>`);
    expect(html).not.toContain('aria-label="Copy image"');
  }
});

it.each(["", "sha256:"])("shows a pipeline's %s image name as written with a copy button in the table and card", (prefix) => {
  const image = prefix + "a".repeat(64);
  const listed = create(ListBoxesResponseSchema, { boxes: [{ workDir: "/work/shop", forImage: image, image: "image:used" }] });
  const [row] = projectBoxes([project("shop")], listed.boxes).filter((row) => row.image);
  S.projects = [project("shop")];
  const table = card({ boxes: listed });
  const detail = render(<BoxCard row={row} read={{ boxes: listed, readAt: null, error: "" }} />);
  for (const html of [table, detail]) {
    expect(html).toContain(`>${image}</code>`);
    expect(html).toContain('aria-label="Copy image"');
  }
});
