import { afterEach, expect, it, vi } from "vitest";
import type { Sort } from "../lib/listView";
import { storedRoot, type SessionRow } from "../lib/sessionRows";
import { S } from "../lib/store";
import { render } from "../test/render";
import { SessionsCard, useSessionsView } from "./SessionsCard";
import { SessionsPage } from "./SessionsPage";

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
  const Card = () => <SessionsCard stored={{ details: [], ended, error: null }} list={useSessionsView()} />;
  return render(<Card />);
}

it.each([
  { filter: "live", text: "", live: [], ended: [past], says: "No live sessions.", offers: "Open a project&#x27;s chat" },
  { filter: "live", text: "login", live: ["Tests"], ended: [past], says: "No live sessions match “login”.", offers: "Show 1 ended" },
  { filter: "ended", text: "tests", live: ["Tests"], ended: [past], says: "No ended sessions match “tests”.", offers: "Show 1 live" },
  { filter: "working", text: "", live: ["Tests"], ended: [], says: "No session is working.", offers: "Show 1 live" },
  { filter: "live", text: "zebra", live: ["Tests"], ended: [past], says: "No sessions match “zebra”.", offers: "Clear the search" },
])("an empty list says $says and offers $offers", ({ filter, text, live, ended, says, offers }) => {
  const html = card(filter, text, live, ended);
  expect(html).toContain(says);
  expect(html).toContain(offers);
});

it("sends an empty Sessions list to Projects to choose a chat", () => {
  S.loaded = true;
  Object.assign(view, { filter: "live", text: "" });
  expect(render(<SessionsPage />)).toMatch(/href="#\/projects"[^>]*>.*?Open a project&#x27;s chat/);
});

it.each([
  { filter: "live", text: "", inHeader: false },
  { filter: "ended", text: "", inHeader: true },
  { filter: "working", text: "", inHeader: true },
  { filter: "live", text: "missing", inHeader: true },
])("places the project link with no live sessions under $filter and search '$text'", ({ filter, text, inHeader }) => {
  S.loaded = true;
  Object.assign(view, { filter, text });
  const html = render(<SessionsPage />);
  expect(html.match(/>Open a project&#x27;s chat<\/span>/g)).toHaveLength(1);
  expect(html.match(/<h1[\s\S]*?<section/)?.[0].includes("Open a project&#x27;s chat")).toBe(inHeader);
});
