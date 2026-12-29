import { afterEach, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { useBoxes } from "../lib/boxes";
import type { ProjectTab } from "../lib/route";
import { useDetails } from "../lib/runs";
import { S } from "../lib/store";
import { render } from "../test/render";
import { ProjectPage } from "./ProjectPage";

vi.mock("../lib/boxes", () => ({ useBoxes: vi.fn(() => ({ boxes: null, error: "" })) }));
vi.mock("../lib/runs", async (original) => ({
  ...await original<typeof import("../lib/runs")>(),
  useDetails: vi.fn(() => ({ details: null, ended: [], error: null })),
}));

afterEach(() => {
  vi.restoreAllMocks();
  S.loaded = false;
  S.error = null;
  S.projects = [];
  S.roots.clear();
  vi.mocked(useBoxes).mockReturnValue({ boxes: null, error: "" });
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: null });
});

it.each<ProjectTab>(["runs", "pipeline", "environment"])("keeps loading, errors and empty state apart on %s", (tab) => {
  const html = () => render(<ProjectPage workDir="/work/shop" tab={tab} />);
  expect(html()).toMatch(/Loading|mantine-Loader-root/);
  expect(html()).not.toMatch(/No live runs|No pipeline|No box/);
  S.error = "Read refused";
  expect(html()).toContain("Read refused");
  expect(html()).not.toMatch(/Loading|mantine-Loader-root|No live runs|No pipeline|No box/);
});

it.each<ProjectTab>(["pipeline", "environment"])("keeps stored-run errors out of the %s tab", (tab) => {
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: "Stored read refused" });
  expect(render(<ProjectPage workDir="/work/shop" tab={tab} />)).not.toContain("Stored read refused");
});

it("shows the box refusal without inventing a box", () => {
  vi.mocked(useBoxes).mockReturnValue({ boxes: null, error: "Boxes refused" });
  const html = render(<ProjectPage workDir="/work/shop" tab="environment" />);
  expect(html).toContain("Boxes refused");
  expect(html).not.toMatch(/Loading|No box/);
});

it("names the folder copied from the head", () => {
  expect(render(<ProjectPage workDir="/work/shop" tab="runs" />)).toContain('aria-label="Copy folder"');
});

const figure = (html: string, label: string) =>
  html.match(new RegExp(`${label}<span[^>]*>(.*?)</span>`))?.[1].replace(/<[^>]*>/g, "");

it.each([null, "Read refused"])("keeps the unread live count unknown: %s", (error) => {
  S.error = error;
  expect(figure(render(<ProjectPage workDir="/work/shop" tab="runs" />), "Live runs")).toBe("–");
  S.loaded = true;
  expect(figure(render(<ProjectPage workDir="/work/shop" tab="runs" />), "Live runs")).toBe("0");
});

it.each([null, "Read refused"])("keeps unread last activity unknown: %s", (error) => {
  vi.spyOn(Date, "now").mockReturnValue(601_000);
  S.error = error;
  S.projects = [create(ProjectSchema, { name: "shop", workDir: "/work/shop", lastActivity: timestampFromDate(new Date(1000)) })];
  expect(figure(render(<ProjectPage workDir="/work/shop" tab="runs" />), "Last activity")).toBe("–");
  S.loaded = true;
  expect(figure(render(<ProjectPage workDir="/work/shop" tab="runs" />), "Last activity")).toBe("10m");
});
