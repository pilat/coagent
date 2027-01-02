import { afterEach, describe, expect, it, vi } from "vitest";
import { cameFrom, currentRoute, go, holdRoute, hrefOf, onRoute, parseRoute, type Route } from "./route";

afterEach(() => {
  location.hash = "";
});

describe("page addresses", () => {
  it.each<Route>([
    { page: "projects" },
    { page: "environments" },
    { page: "secrets" },
    { page: "ssh" },
    { page: "providers" },
    { page: "models" },
    { page: "models", provider: "router/eu" },
    { page: "pipelines" },
    { page: "pipeline", workDir: "/srv/a project/100%#проект", id: "7" },
    { page: "pipeline", workDir: "/srv/shop", id: "new" },
    { page: "pipeline", workDir: "/srv/shop", id: "example" },
    { page: "project", workDir: "/srv/a project/100%#проект", tab: "runs" },
    { page: "project", workDir: "/srv/a project/100%#проект", tab: "pipelines" },
    { page: "project", workDir: "/srv/a project/100%#проект", tab: "environment" },
    { page: "runs" },
    { page: "sessions" },
    { page: "project", workDir: "/srv/shop", tab: "sessions" },
    { page: "project", workDir: "/srv/shop", tab: "chat", pane: null },
    { page: "project", workDir: "/srv/shop", tab: "chat", chatSession: "12", pane: { kind: "subagent", id: "13" } },
    { page: "project", workDir: "/srv/shop", tab: "chat", chatSession: "12", pane: { kind: "process", id: "process/one%" } },
    { page: "project", workDir: "/srv/shop", tab: "chat", chatSession: "12", pane: { kind: "call", owner: "13", id: "call/one%" } },
    { page: "session", id: "12", pane: { kind: "process", id: "process/one%" } },
    { page: "run", id: "12", pane: { kind: "block", name: "Lint/a%", attempt: "2" } },
    { page: "run", id: "12", pane: null },
    { page: "run", id: "12", pane: { kind: "subagent", id: "13" } },
    { page: "run", id: "12", pane: { kind: "process", id: "process/one%" } },
    { page: "run", id: "12", pane: { kind: "call", owner: "12", id: "call/one%" } },
    { page: "run", id: "12", pane: { kind: "call", owner: "13", id: "call/two%" } },
  ])("round trips $page", (route) => {
    expect(parseRoute(hrefOf(route))).toEqual(route);
  });

  it("percent-encodes folders and call ids as one address part", () => {
    expect(hrefOf({ page: "models", provider: "router/eu" })).toBe("#/models/router%2Feu");
    expect(hrefOf({ page: "project", workDir: "/srv/100%", tab: "runs" })).toBe("#/projects/%2Fsrv%2F100%25/runs");
    expect(hrefOf({ page: "run", id: "12", pane: { kind: "call", owner: "13", id: "call/100%" } }))
      .toBe("#/runs/12/call/13/call%2F100%25");
  });

  it.each([
    "#/projects/%",
    "#/pipelines/not-a-page",
    "#/pipelines/%",
    "#/pipelines//not-a-page",
    "#/environments/not-a-page",
    "#/environments/%",
    "#/environments//not-a-page",
    "#/secrets/not-a-page",
    "#/secrets/%",
    "#/secrets//not-a-page",
    "#/ssh/not-a-page",
    "#/runs/x",
    "#/s/12",
    "#/nothing",
    "",
  ])("opens Runs for %s", (hash) => {
    expect(parseRoute(hash)).toEqual({ page: "runs" });
  });

  it.each(["subagent", "process", "call", "call/13", "call/13/%"])
    ("keeps the run open when %s names no pane", (pane) => {
      expect(parseRoute(`#/runs/12/${pane}`)).toEqual({ page: "run", id: "12", pane: null });
    });

  it("keeps the project open when its tab is unknown", () => {
    expect(parseRoute("#/projects/%2Fsrv/billing")).toEqual({ page: "project", workDir: "/srv", tab: "pipelines" });
  });

  it("opens a project's pipelines from its former pipeline address", () => {
    expect(parseRoute("#/projects/%2Fwork%2Fshop/pipeline"))
      .toEqual({ page: "project", workDir: "/work/shop", tab: "pipelines" });
  });

  it("returns from a pipeline to its own list and keeps that list after visiting a run", () => {
    const fallback: Route = { page: "project", workDir: "/work/shop", tab: "pipelines" };
    location.hash = "#/pipelines";
    location.hash = "#/projects/%2Fwork%2Fshop/pipelines/7";
    expect(cameFrom(fallback)).toEqual({ page: "pipelines" });
    location.hash = "#/runs/8";
    location.hash = "#/projects/%2Fwork%2Fshop/pipelines/7";
    expect(cameFrom(fallback)).toEqual({ page: "pipelines" });
    location.hash = "#/models";
    location.hash = "#/projects/%2Fwork%2Fshop/pipelines/7";
    expect(cameFrom(fallback)).toEqual(fallback);
  });

  it("a call whose owner is no session leaves the run open", () => {
    expect(parseRoute("#/runs/7/call/abc/x")).toEqual({ page: "run", id: "7", pane: null });
  });

  it("moves the current route and tells listeners on go and hash changes", () => {
    const changed = vi.fn();
    const off = onRoute(changed);
    try {
      go({ page: "project", workDir: "/srv/tool", tab: "runs" });
      expect(location.hash).toBe("#/projects/%2Fsrv%2Ftool/runs");
      expect(currentRoute()).toEqual({ page: "project", workDir: "/srv/tool", tab: "runs" });
      expect(changed).toHaveBeenCalledTimes(1);
      location.hash = "#/runs/12";
      expect(currentRoute()).toEqual({ page: "run", id: "12", pane: null });
      expect(changed).toHaveBeenCalledTimes(2);
      location.hash = "#part";
      expect(currentRoute()).toEqual({ page: "run", id: "12", pane: null });
      expect(changed).toHaveBeenCalledTimes(2);
      location.hash = "";
      expect(currentRoute()).toEqual({ page: "runs" });
      expect(changed).toHaveBeenCalledTimes(3);
    } finally {
      off();
    }
    go({ page: "projects" });
    expect(changed).toHaveBeenCalledTimes(3);
  });

  it("replaces a message anchor with the current page without notifying listeners", () => {
    location.hash = "#/runs/12";
    const changed = vi.fn();
    const off = onRoute(changed);
    const replace = vi.spyOn(history, "replaceState");
    try {
      location.hash = "#part";
      expect(replace).toHaveBeenCalledExactlyOnceWith(null, "", "#/runs/12");
      expect(currentRoute()).toEqual({ page: "run", id: "12", pane: null });
      expect(changed).not.toHaveBeenCalled();
    } finally {
      off();
      replace.mockRestore();
    }
  });
});

describe("a held address", () => {
  it("stays and hands the next one over until it is released", () => {
    go({ page: "pipeline", workDir: "/srv/shop", id: "7" });
    const away = vi.fn();
    const release = holdRoute(away);
    go({ page: "secrets" });
    expect(away).toHaveBeenCalledWith({ page: "secrets" }, expect.any(Function));
    expect(currentRoute()).toEqual({ page: "pipeline", workDir: "/srv/shop", id: "7" });
    expect(location.hash).toBe("#/projects/%2Fsrv%2Fshop/pipelines/7");
    release();
    go({ page: "secrets" });
    expect(currentRoute()).toEqual({ page: "secrets" });
    expect(away).toHaveBeenCalledTimes(1);
  });
});
