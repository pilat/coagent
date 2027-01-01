import { MantineProvider } from "@mantine/core";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, expect, it, vi } from "vitest";
import { useDetails } from "../lib/sessionRows";
import { S } from "../lib/store";
import { ProjectPage } from "./ProjectPage";
import { SessionsPage } from "./SessionsPage";

const view = vi.hoisted(() => ({ filter: "ended" as "live" | "ended" }));
vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: (initial: unknown) => react.useState(
    initial && typeof initial === "object" && "filter" in initial ? { ...initial, filter: view.filter } : initial,
  ) };
});
vi.mock("../lib/sessionRows", async (original) => ({
  ...await original<typeof import("../lib/sessionRows")>(), useDetails: vi.fn(),
}));

beforeEach(() => {
  S.loaded = true;
  S.error = null;
  S.roots.clear();
  S.projects = [];
  view.filter = "ended";
});

it.each(["sessions", "project"])("keeps unread, failed and empty details apart on %s", (page) => {
  const html = () => renderToStaticMarkup(<MantineProvider env="test">
    {page === "sessions" ? <SessionsPage /> : <ProjectPage workDir="/src/tool" tab="sessions" />}
  </MantineProvider>);
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: null });
  expect(html()).toContain("mantine-Loader-root");
  expect(html()).not.toContain("No ended sessions.");
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: "Read refused" });
  expect(html()).toContain("Read refused");
  expect(html()).not.toContain("mantine-Loader-root");
  expect(html()).not.toContain("No ended sessions.");
  vi.mocked(useDetails).mockReturnValue({ details: [], ended: [], error: null });
  expect(html()).toContain("No ended sessions.");
  view.filter = "live";
  vi.mocked(useDetails).mockReturnValue({ details: null, ended: [], error: null });
  expect(html()).not.toContain("mantine-Loader-root");
});
