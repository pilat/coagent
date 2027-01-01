import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { render } from "../test/render";
import { ProjectsPage } from "./ProjectsPage";

afterEach(() => {
  S.projects = [];
  S.roots.clear();
  S.loaded = false;
  S.error = null;
});

it("shows each project's state, folder and its own New run", () => {
  S.loaded = true;
  S.projects = [
    create(ProjectSchema, { name: "shop", workDir: "/work/shop", temporary: true }),
    create(ProjectSchema, { name: "notes", workDir: "/work/notes" }),
  ];
  S.roots.set("7", { ...storedRoot(7n), projectDir: "/work/shop", project: "shop", over: false });
  const html = render(<ProjectsPage />);
  for (const text of ["1 working", "/work/shop", "temporary", 'aria-label="New run in shop"', 'aria-label="New run in notes"']) {
    expect(html).toContain(text);
  }
  expect(html.match(/ working</g)).toHaveLength(1);
});

it.each([null, "Read refused"])("does not call an unread project list empty: %s", (error) => {
  S.error = error;
  expect(render(<ProjectsPage />)).not.toContain("No projects yet.");
  S.loaded = true;
  S.error = null;
  expect(render(<ProjectsPage />)).toContain("No projects yet.");
});

it("waits for the project list before showing filter counts, even with live folders", () => {
  S.roots.set("7", { ...storedRoot(7n), projectDir: "/work/shop", project: "shop" });
  expect(render(<ProjectsPage />)).not.toContain("filterCount");
  S.loaded = true;
  expect(render(<ProjectsPage />)).toContain("filterCount");
});

it("keeps a long project's name and folder in reach", () => {
  S.loaded = true;
  const name = "customer-portal-frontend-monorepo";
  S.projects = [create(ProjectSchema, { name, workDir: "/work/portal", temporary: true })];
  expect(render(<ProjectsPage />)).toContain(`title="${name} · /work/portal"`);
});
