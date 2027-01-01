import { afterEach, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { ModelSchema, OutputPreviewSchema, OutputType } from "../gen/coagent/v1/coagent_pb";
import type { Sort } from "../lib/listView";
import { storedRoot, type SessionRow } from "../lib/sessionRows";
import { S, saveLocalMsgs } from "../lib/store";
import { render } from "../test/render";
import { SessionsTable } from "./SessionsTable";
import { StopButton } from "../run/StopButton";

vi.mock("../run/StopButton", async (original) => {
  const module = await original<typeof import("../run/StopButton")>();
  return { ...module, StopButton: vi.fn(module.StopButton) };
});

const NEWEST: Sort = { by: "Last activity", desc: true };
const run = (id: number, change: Partial<SessionRow> = {}): SessionRow => ({
  id: String(id), title: `Task ${id}`, project: "tool", workDir: "/src/tool", model: "vendor/model",
  started: null, last: null, ...change,
});
const runs = Array.from({ length: 60 }, (_, i) => run(i + 1));
const dated = runs.map((r, i) => ({ ...r, last: i === 7 ? null : new Date(1000 + i) }));
const html = (rows: SessionRow[], page = 1, sort = NEWEST) =>
  render(<SessionsTable runs={rows} sort={sort} onSort={() => {}} page={page} onPageChange={() => {}} />);
const shownIds = (text: string) => [...text.matchAll(/<a\b(?![^>]*aria-hidden="true")[^>]*href="#\/sessions\/(\d+)"/g)].map((match) => match[1]);

afterEach(() => {
  S.models = [];
  vi.clearAllMocks();
});

it("limits a project's table to 50 sessions and shows the remaining page", () => {
  const first = html(runs);
  expect(shownIds(first)).toHaveLength(50);
  expect(first).toContain("mantine-Pagination-root");
  expect(shownIds(first)).not.toContain("51");
});

it("shows the requested remembered page and clamps it after rows disappear", () => {
  const second = shownIds(html(runs, 2));
  expect(second).toHaveLength(10);
  expect(second).toContain("51");
  expect(shownIds(html(runs.slice(0, 3), 2))).toHaveLength(3);
});

it("orders all sessions before it takes a page, with undated ones as the newest", () => {
  expect(shownIds(html(dated)).slice(0, 3)).toEqual(["8", "60", "59"]);
});

it("orders names before it takes a page", () => {
  expect(shownIds(html(dated, 1, { by: "Session", desc: false })).slice(0, 2)).toEqual(["1", "10"]);
});

it("puts what waits for the operator above what works and what rests", () => {
  const live = (id: number, change: object) => run(id, { root: { ...storedRoot(BigInt(id)), ...change } });
  const list = [live(1, {}), live(2, { over: false }), live(3, { scheduled: true }), run(4)];
  expect(shownIds(html(list, 1, { by: "State", desc: true }))).toEqual(["2", "3", "1", "4"]);
});

it("counts a working session with an unsent message among those that need the operator", () => {
  saveLocalMsgs("1", [{ ikey: "k", text: "x", at: 0, after: "0", status: "failed" }]);
  const list = [2, 1].map((id) => run(id, { root: { ...storedRoot(BigInt(id)), over: false } }));
  expect(shownIds(html(list, 1, { by: "State", desc: true }))).toEqual(["1", "2"]);
  localStorage.clear();
});

it("offers Stop only while a session works, the menu while it is live, and nothing once it ended", () => {
  const root = storedRoot(1n);
  const working = html([run(1, { root: { ...root, over: false } })]);
  expect(working).toContain('aria-label="Stop"');
  expect(vi.mocked(StopButton).mock.calls.at(-1)?.[0].inRow).toBe(true);
  expect(working).toContain("Actions on the session");
  const idle = html([run(1, { root })]);
  expect(idle).not.toContain('aria-label="Stop"');
  expect(idle).toContain("Actions on the session");
  expect(render(<SessionsTable ended runs={[run(1)]} sort={NEWEST} onSort={() => {}} page={1} onPageChange={() => {}} />))
    .not.toContain("Actions");
});

it("gives ended sessions the date they ended and no state, and orders them by it", () => {
  const list = [run(1, { last: new Date(1000) }), run(2, { last: new Date(2000) })];
  const ended = render(
    <SessionsTable ended runs={list} sort={{ by: "State", desc: true }} onSort={() => {}} page={1} onPageChange={() => {}} />,
  );
  expect(ended).not.toMatch(/State|Last activity/);
  expect(ended).toMatch(/aria-sort="descending"[^>]*>.*?Ended/);
  expect(shownIds(ended)).toEqual(["2", "1"]);
});

it("starts each second line with the session's number", () => {
  const latest = create(OutputPreviewSchema, { id: 1n, type: OutputType.MESSAGE, preview: "Two pull requests are open." });
  expect(html([run(7, { root: { ...storedRoot(7n), latest } })])).toContain("#7 · Two pull requests are open.");
  expect(html([run(8, { title: "" })])).toMatch(/>Untitled<.*>#8</);
});

it("shows a model's short name and keeps its id in reach", () => {
  S.models = [create(ModelSchema, { id: "vendor/model", displayName: "Model One" })];
  expect(html([run(1)])).toMatch(/title="vendor\/model"[^>]*>Model One</);
  expect(html([run(1, { model: "host/vendor/other-2" })])).toMatch(/title="host\/vendor\/other-2"[^>]*>other-2</);
});
