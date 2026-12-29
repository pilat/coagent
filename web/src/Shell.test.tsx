import { afterEach, expect, it } from "vitest";
import { InputSender, RuntimeState } from "./gen/coagent/v1/coagent_pb";
import { S } from "./lib/store";
import { Shell } from "./Shell";
import { render } from "./test/render";

afterEach(() => {
  S.roots.clear();
  S.conn = "connecting";
  S.error = null;
  localStorage.clear();
});

const shell = () => render(<Shell route={{ page: "run", id: "1", pane: null }}>The page</Shell>);

it("lists every section, marks the open one and shows the page", () => {
  const html = shell();
  for (const page of ["projects", "runs", "pipelines", "environments", "secrets"]) expect(html).toContain(`href="#/${page}"`);
  expect(html.match(/<a[^>]*data-active="true"[^>]*>/g)).toEqual([expect.stringContaining('href="#/runs"')]);
  expect(html).toContain("The page");
  expect(html).toContain("Sign out");
});

it("links the whole brand to the client's home", () => {
  const brand = shell().match(/<a\b(?=[^>]*href="#\/runs")(?=[^>]*aria-label="coagent, home")[^>]*>([\s\S]*?)<\/a>/);
  expect(brand?.[1].replace(/<[^>]*>/g, "")).toBe("coagent");
  expect(brand?.[1]).toContain("tabler-icon-terminal-2");
});

it("counts the runs that wait for the operator and names the connection", () => {
  S.roots.set("1", {
    id: 1n, key: "1", title: "Sample", project: "sample", projectDir: "/work/sample", model: "", effort: "", scheduled: false,
    orch: false, temp: false, at: 0, over: true, state: RuntimeState.ERROR, ask: InputSender.HUMAN, status: "active",
    latest: { id: 2n } as never,
  });
  localStorage.setItem("coagent.seen.1", "1");
  S.conn = "retry";
  const html = shell();
  expect(html).toMatch(/title="1 run needs you"[^>]*>1<\/span>/);
  expect(html).toContain("Reconnecting…");
  S.conn = "live";
  expect(shell()).toContain("Connected");
  S.error = "Read refused";
  expect(shell()).toContain("Reconnecting…");
});
