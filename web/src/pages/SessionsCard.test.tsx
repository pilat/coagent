import { afterEach, expect, it, vi } from "vitest";
import { storedRoot, type SessionRow } from "../lib/sessionRows";
import { S, saveLocalMsgs } from "../lib/store";
import { render } from "../test/render";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { SessionsCard, useSessionsView } from "./SessionsCard";
import { SessionsTable } from "./SessionsTable";

vi.mock("../ui/SearchInput", () => ({ SearchInput: vi.fn(() => null) }));
vi.mock("../ui/StateFilter", () => ({ StateFilter: vi.fn(() => null) }));
vi.mock("./SessionsTable", () => ({ SessionsTable: vi.fn(() => null) }));

afterEach(() => {
  S.roots.clear();
  S.loaded = false;
  S.error = null;
  localStorage.clear();
  vi.clearAllMocks();
});

it.each(["/work/coagent", undefined])("searches the fields named by its label: %s", (workDir) => {
  S.loaded = true;
  const titles = ["Agent logging", "Formatting", "Agent output", "Awaiting input", "Agent outside"];
  for (const [index, title] of titles.entries()) {
    const root = {
      ...storedRoot(BigInt(index + 1)), title, project: index === 4 ? "other" : "coagent",
      projectDir: index === 4 ? "/work/other" : "/work/coagent", over: index === 2 || index === 3,
    };
    S.roots.set(root.key, root);
    if (index === 2 || index === 3) {
      saveLocalMsgs(root.key, [{ ikey: "draft", text: "retry", at: 0, after: "0", status: "failed" }]);
    }
  }
  const ended: SessionRow[] = ["Agent history", "Formatting history", "Agent outside"].map((title, index) => ({
    id: String(index + 6), title, project: index === 2 ? "other" : "coagent",
    workDir: index === 2 ? "/work/other" : "/work/coagent", model: "", started: null, last: null,
  }));
  const Card = () => <SessionsCard stored={{ details: [], ended, error: null }} list={useSessionsView(workDir)} workDir={workDir} />;
  const draw = () => render(<Card />);
  draw();
  vi.mocked(SearchInput).mock.calls.at(-1)![0].onChange("agent");
  draw();
  const input = vi.mocked(SearchInput).mock.calls.at(-1)![0];
  const rows = vi.mocked(SessionsTable).mock.calls.at(-1)![0].runs;
  const options = vi.mocked(StateFilter).mock.calls.at(-1)![0].options;
  expect.soft(input.label).toBe(workDir ? "Search by name or number" : "Search by name, number or project");
  expect.soft(rows.map((run) => run.id).sort()).toEqual(workDir ? ["1", "3"] : ["1", "2", "3", "4", "5"]);
  expect.soft(options.map(({ value, count }) => [value, count])).toEqual([
    ["live", workDir ? 2 : 5], ["working", workDir ? 1 : 3], ["needs", workDir ? 1 : 2], ["ended", workDir ? 1 : 3],
  ]);
});
