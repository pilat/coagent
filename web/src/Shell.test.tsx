import { afterEach, expect, it } from "vitest";
import { create } from "@bufbuild/protobuf";
import { GetConfigurationResponseSchema, InputSender, RuntimeState } from "./gen/coagent/v1/coagent_pb";
import { C } from "./lib/configuration";
import type { Route } from "./lib/route";
import { storedRoot } from "./lib/sessionRows";
import { S } from "./lib/store";
import { Shell } from "./Shell";
import { render } from "./test/render";

afterEach(() => {
  S.roots.clear();
  S.conn = "connecting";
  S.error = null;
  localStorage.clear();
  C.value = null;
});

const shell = () => render(<Shell route={{ page: "run", id: "1", pane: null }}>The page</Shell>);

it.each([["12", "runs"], [undefined, "sessions"]] as const)("marks %s's conversation under %s", (runId, section) => {
  S.roots.set("7", { ...storedRoot(7n), runId });
  const html = render(<Shell route={{ page: "session", id: "7", pane: null }}>The page</Shell>);
  expect(html.match(/<a[^>]*data-active="true"[^>]*>/g)).toEqual([expect.stringContaining(`href="#/${section}"`)]);
  const legacy = render(<Shell route={{ page: "run", id: "7", pane: null }}>The page</Shell>);
  expect(legacy.match(/<a[^>]*data-active="true"[^>]*>/g)).toEqual([expect.stringContaining(`href="#/${section}"`)]);
});

it("lists every section, marks the open one and shows the page", () => {
  const html = shell();
  for (const page of ["projects", "runs", "sessions", "pipelines", "environments", "secrets", "ssh", "providers", "models"]) expect(html).toContain(`href="#/${page}"`);
  expect([...html.matchAll(/class="[^"]*heading[^"]*">([^<]+)/g)].map((match) => match[1])).toEqual(["Work", "Infrastructure", "Models"]);
  expect(html.match(/<a[^>]*data-active="true"[^>]*>/g)).toEqual([expect.stringContaining('href="#/runs"')]);
  expect(html).toContain("The page");
  expect(html).toContain("Sign out");
});

it("links the whole brand to the client's home", () => {
  const brand = shell().match(/<a\b(?=[^>]*href="#\/runs")(?=[^>]*aria-label="coagent, home")[^>]*>([\s\S]*?)<\/a>/);
  expect(brand?.[1].replace(/<[^>]*>/g, "")).toBe("coagent");
  expect(brand?.[1]).toContain("tabler-icon-terminal-2");
});

it("counts the sessions that wait for the operator and names the connection", () => {
  S.roots.set("1", {
    id: 1n, key: "1", title: "Sample", project: "sample", projectDir: "/work/sample", model: "", effort: "", scheduled: false,
    temp: false, at: 0, over: true, state: RuntimeState.ERROR, ask: InputSender.HUMAN, status: "active",
    latest: { id: 2n } as never,
  });
  localStorage.setItem("coagent.seen.1", "1");
  S.conn = "retry";
  const html = shell();
  expect(html).toMatch(/title="1 session needs you"[^>]*>1<\/span>/);
  expect(html).toContain("Reconnecting…");
  S.conn = "live";
  expect(shell()).toContain("Connected");
  S.error = "Read refused";
  expect(shell()).toContain("Reconnecting…");
});

it.each<Route>([
  { page: "projects" },
  { page: "project", workDir: "/shop", tab: "runs" },
  { page: "project", workDir: "/shop", tab: "environment" },
  { page: "project", workDir: "/shop", tab: "pipelines" },
  { page: "pipelines" },
  { page: "pipeline", workDir: "/shop", id: "7" },
  { page: "runs" },
  { page: "run", id: "1", pane: null },
  { page: "environments" },
  { page: "secrets" },
  { page: "ssh" },
  { page: "providers" },
  { page: "models" },
])("keeps the pending configuration bar under the header on $page", (route) => {
  C.value = create(GetConfigurationResponseSchema, {
    restartPending: true, pending: [{ kind: 1, change: 2 }],
  });
  const html = render(<Shell route={route}>The page</Shell>);
  const header = html.match(/<header\b[^>]*>([\s\S]*?)<\/header>/)?.[1];
  expect(header).toContain("waits for a restart");
  expect(header).toContain("Restart…");
  expect(html).toContain("The page");
});
