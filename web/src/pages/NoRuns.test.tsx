import { afterEach, expect, it, vi } from "vitest";
import type { Sort } from "../lib/listView";
import { storedRoot, type SessionRow } from "../lib/sessionRows";
import { S } from "../lib/store";
import { render } from "../test/render";
import { SessionsCard } from "./SessionsCard";

const view = vi.hoisted(() => ({ filter: "live", text: "" }));
vi.mock("../lib/listView", () => ({
  useListView: (_name: string, first: { sort: Sort; page: number }) => [{ ...first, ...view }, vi.fn()],
}));

afterEach(() => {
  S.roots.clear();
  S.loaded = false;
});

const past: SessionRow = { id: "3", title: "Fix the login", project: "shop", workDir: "/shop", model: "", started: null, last: null };

function card(filter: string, text: string, live: string[], ended: SessionRow[]): string {
  S.loaded = true;
  S.roots.clear();
  live.forEach((title, i) => S.roots.set(String(i + 7), { ...storedRoot(BigInt(i + 7)), title }));
  Object.assign(view, { filter, text });
  return render(<SessionsCard stored={{ details: [], ended, error: null }} onNewSession={() => {}} />);
}

it.each([
  { filter: "live", text: "", live: [], ended: [past], says: "No live runs.", offers: "New run" },
  { filter: "live", text: "login", live: ["Tests"], ended: [past], says: "No live runs match “login”.", offers: "Show 1 ended" },
  { filter: "ended", text: "tests", live: ["Tests"], ended: [past], says: "No ended runs match “tests”.", offers: "Show 1 live" },
  { filter: "working", text: "", live: ["Tests"], ended: [], says: "No run is working.", offers: "Show 1 live" },
  { filter: "live", text: "zebra", live: ["Tests"], ended: [past], says: "No runs match “zebra”.", offers: "Clear the search" },
])("an empty list says $says and offers $offers", ({ filter, text, live, ended, says, offers }) => {
  const html = card(filter, text, live, ended);
  expect(html).toContain(says);
  expect(html).toContain(offers);
});
