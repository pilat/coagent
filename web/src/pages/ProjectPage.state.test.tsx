import { afterEach, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { useBoxes } from "../lib/boxes";
import type { ProjectTab } from "../lib/route";
import { storedRoot, useDetails } from "../lib/sessionRows";
import { S } from "../lib/store";
import { render } from "../test/render";
import { ProjectPage } from "./ProjectPage";

vi.mock("../lib/boxes", async (original) => ({
  ...await original<typeof import("../lib/boxes")>(),
  useBoxes: vi.fn(() => ({ boxes: null, readAt: null, error: "" })),
}));
vi.mock("../lib/sessionRows", async (original) => ({
  ...await original<typeof import("../lib/sessionRows")>(),
  useDetails: vi.fn(() => ({ details: null, ended: [], error: null })),
}));

afterEach(() => {
  vi.restoreAllMocks();
  S.loaded = false;
  S.error = null;
  S.projects = [];
  S.roots.clear();
  vi.mocked(useBoxes).mockReturnValue({ boxes: null, readAt: null, error: "" });
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: null });
});

it.each<ProjectTab>(["sessions", "pipelines", "environment"])("keeps loading, errors and empty state apart on %s", (tab) => {
  const html = () => render(<ProjectPage workDir="/work/shop" tab={tab} />);
  expect(html()).toMatch(/Loading|mantine-Loader-root/);
  expect(html()).not.toMatch(/No live sessions|No box/);
  S.error = "Read refused";
  expect(html()).toContain("Read refused");
  expect(html()).not.toMatch(/Loading|mantine-Loader-root|No live sessions|No box/);
  expect(html()).toContain("Try again");
});

it.each<ProjectTab>(["pipelines", "environment"])("keeps stored-run errors out of the %s tab", (tab) => {
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: "Stored read refused" });
  expect(render(<ProjectPage workDir="/work/shop" tab={tab} />)).not.toContain("Stored read refused");
});

it("shows the box refusal without inventing a box", () => {
  vi.mocked(useBoxes).mockReturnValue({ boxes: null, readAt: null, error: "Boxes refused" });
  const html = render(<ProjectPage workDir="/work/shop" tab="environment" />);
  expect(html).toContain("Boxes refused");
  expect(html).not.toMatch(/Loading|No box/);
});

it("names the folder copied from the head", () => {
  expect(render(<ProjectPage workDir="/work/shop" tab="runs" />)).toContain('aria-label="Copy the folder&#x27;s path"');
});

const figure = (html: string, label: string) =>
  html.match(new RegExp(`${label}<span[^>]*>(.*?)</span>`))?.[1].replace(/<[^>]*>/g, "");

it("says what a folder the server does not list means", () => {
  S.loaded = true;
  const html = render(<ProjectPage workDir="/work/shop" tab="runs" />);
  expect(html).toContain(">unlisted</span>");
  expect(html.match(/The server does not list this folder\./g)).toHaveLength(1);
  expect(html).toContain("It lists a temporary project only while it has a live session. Another folder may have been moved, deleted or hidden.");
});

it("makes every tab a link to its address", () => {
  const html = render(<ProjectPage workDir="/work/shop" tab="runs" />);
  for (const tab of ["/pipelines", "/runs", "/sessions", "/environment"]) {
    expect(html).toMatch(new RegExp(`<a\\b(?=[^>]*role="tab")(?=[^>]*href="#/projects/%2Fwork%2Fshop${tab}")`));
  }
  expect(html).not.toContain('/pipeline"');
});

it("names a live root's project when discovery does not list it", () => {
  S.loaded = true;
  S.roots.set("7", { ...storedRoot(7n), projectDir: "/work/shop", project: "Live project" });
  const html = render(<ProjectPage workDir="/work/shop" tab="runs" />);
  expect(html).toContain("Live project");
  expect(html).not.toContain("unlisted");
});

it("names a temporary project and one that the server does not list", () => {
  S.loaded = true;
  S.projects = [create(ProjectSchema, { name: "shop", workDir: "/work/shop", temporary: true })];
  const html = render(<ProjectPage workDir="/work/shop" tab="runs" />);
  expect(html).toContain("temporary");
  expect(html).not.toContain("unlisted");
  expect(render(<ProjectPage workDir="/work/gone" tab="runs" />)).toContain("unlisted");
  S.loaded = false;
  expect(render(<ProjectPage workDir="/work/gone" tab="runs" />)).not.toContain("unlisted");
});

it.each([null, "Read refused"])("keeps unread last activity unknown: %s", (error) => {
  vi.spyOn(Date, "now").mockReturnValue(601_000);
  S.error = error;
  S.projects = [create(ProjectSchema, { name: "shop", workDir: "/work/shop", lastActivity: timestampFromDate(new Date(1000)) })];
  expect(figure(render(<ProjectPage workDir="/work/shop" tab="runs" />), "Last activity")).toBe("–");
  S.loaded = true;
  expect(figure(render(<ProjectPage workDir="/work/shop" tab="runs" />), "Last activity")).toBe("10m");
});
