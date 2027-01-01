import { MantineProvider } from "@mantine/core";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import { S } from "../lib/store";
import { SessionsCard, useSessionsView } from "./SessionsCard";
import { SessionsPage } from "./SessionsPage";
import { SessionsTable } from "./SessionsTable";

const controls = vi.hoisted(() => ({
  filter: undefined as ((value: string) => void) | undefined,
  text: undefined as ((event: { currentTarget: { value: string } }) => void) | undefined,
}));
vi.mock("@mantine/core", async (original) => ({
  ...await original<typeof import("@mantine/core")>(),
  SegmentedControl: (props: { value: string; onChange: (value: string) => void }) => {
    if (["live", "ended", "working", "needs"].includes(props.value)) controls.filter = props.onChange;
    return null;
  },
  TextInput: (props: { "aria-label"?: string; onChange: typeof controls.text }) => {
    if (props["aria-label"] === "Search by name, number or project") controls.text = props.onChange;
    return null;
  },
}));
vi.mock("../lib/sessionRows", async (original) => ({
  ...await original<typeof import("../lib/sessionRows")>(),
  useDetails: () => ({ details: [], ended: [], error: null }),
}));
vi.mock("./SessionsTable", () => ({ SessionsTable: vi.fn(() => null) }));

it("remembers the Sessions page after reopening and resets it when text or filter changes", () => {
  S.loaded = true;
  S.error = null;
  S.roots.clear();
  const render = () => renderToStaticMarkup(<MantineProvider env="test"><SessionsPage /></MantineProvider>);
  const table = () => vi.mocked(SessionsTable).mock.calls.at(-1)![0];
  render();
  table().onPageChange(2);
  render();
  expect(table().page).toBe(2);
  controls.text!({ currentTarget: { value: "task" } });
  render();
  expect(table().page).toBe(1);
  table().onPageChange(3);
  render();
  controls.filter!("ended");
  render();
  expect(table().page).toBe(1);
});

it("keeps the order of a list after reopening, and each project's list by itself", () => {
  S.loaded = true;
  const render = (workDir?: string) => {
    const Card = () => <SessionsCard stored={{ details: [], ended: [], error: null }} list={useSessionsView(workDir)} workDir={workDir} />;
    renderToStaticMarkup(
      <MantineProvider env="test"><Card /></MantineProvider>,
    );
    return vi.mocked(SessionsTable).mock.calls.at(-1)![0];
  };
  const byName = { by: "Run", desc: false };
  render("/src/tool").onSort(byName);
  expect(render("/src/tool")).toMatchObject({ sort: byName, page: 1 });
  expect(render("/src/other").sort).toEqual({ by: "State", desc: true });
});
