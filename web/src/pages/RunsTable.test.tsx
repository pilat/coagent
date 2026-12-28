import { MantineProvider } from "@mantine/core";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import type { Run } from "../lib/runs";
import { RunsTable } from "./RunsTable";

const runs: Run[] = Array.from({ length: 60 }, (_, i) => ({
  id: String(i + 1), title: `Task ${i + 1}`, project: "tool", workDir: "/src/tool", model: "model",
  started: null, last: null,
}));

it("limits a project's table to 50 runs and shows the remaining page", () => {
  const html = renderToStaticMarkup(<MantineProvider env="test"><RunsTable runs={runs} /></MantineProvider>);
  expect(html.match(/href="#\/runs\//g)).toHaveLength(50);
  expect(html.includes("mantine-Pagination-root")).toBe(true);
  expect(html).not.toContain('href="#/runs/51"');
});

it("shows the requested remembered page and clamps it after rows disappear", () => {
  const html = (rows: Run[]) => renderToStaticMarkup(
    <MantineProvider env="test"><RunsTable runs={rows} page={2} onPageChange={() => {}} /></MantineProvider>,
  );
  expect(html(runs).match(/href="#\/runs\//g)).toHaveLength(10);
  expect(html(runs)).toContain('href="#/runs/51"');
  expect(html(runs.slice(0, 3)).match(/href="#\/runs\//g)).toHaveLength(3);
});
