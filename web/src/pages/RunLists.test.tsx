import { MantineProvider } from "@mantine/core";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, expect, it, vi } from "vitest";
import { useDetails } from "../lib/runs";
import { S } from "../lib/store";
import { ProjectPage } from "./ProjectPage";
import { RunsPage } from "./RunsPage";

const view = vi.hoisted(() => ({ filter: "ended" as "live" | "ended" }));
vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: (initial: unknown) => react.useState(
    initial === "live" ? view.filter : initial && typeof initial === "object" && "filter" in initial
      ? { ...initial, filter: view.filter } : initial,
  ) };
});
vi.mock("../lib/runs", async (original) => ({
  ...await original<typeof import("../lib/runs")>(), useDetails: vi.fn(),
}));

beforeEach(() => {
  S.loaded = true;
  S.error = null;
  S.roots.clear();
  S.projects = [];
  view.filter = "ended";
});

it.each(["runs", "project"])("keeps unread, failed and empty details apart on %s", (page) => {
  const html = () => renderToStaticMarkup(<MantineProvider env="test">
    {page === "runs" ? <RunsPage /> : <ProjectPage workDir="/src/tool" />}
  </MantineProvider>);
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: null });
  expect(html()).toContain("mantine-Loader-root");
  expect(html()).not.toContain("No runs here.");
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: "Read refused" });
  expect(html()).toContain("Read refused");
  expect(html()).not.toContain("mantine-Loader-root");
  expect(html()).not.toContain("No runs here.");
  vi.mocked(useDetails).mockReturnValue({ details: [], ended: [], error: null });
  expect(html()).toContain("No runs here.");
  view.filter = "live";
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: null });
  expect(html()).not.toContain("mantine-Loader-root");
});
