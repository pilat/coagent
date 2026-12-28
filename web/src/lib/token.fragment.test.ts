import { useSyncExternalStore } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { currentRoute } from "./route";
import { forgetToken, getToken, saveToken, useAuth } from "./token";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useSyncExternalStore: vi.fn(),
}));

afterEach(() => {
  forgetToken();
  location.hash = "";
  vi.restoreAllMocks();
});

it("adopts a token fragment while signed out, tells auth listeners and removes it from history", () => {
  forgetToken();
  location.hash = "#/projects";
  const notified = vi.fn();
  let off: (() => void) | undefined;
  vi.mocked(useSyncExternalStore).mockImplementation((subscribe, snapshot) => {
    off = subscribe(notified);
    return snapshot();
  });
  useAuth();
  const replace = vi.spyOn(history, "replaceState");
  try {
    location.hash = "#token=fresh";
    expect(getToken()).toBe("fresh");
    expect(localStorage.getItem("coagent.token")).toBe("fresh");
    expect(notified).toHaveBeenCalledOnce();
    expect(currentRoute()).toEqual({ page: "runs" });
    expect(location.hash).toBe("");
    expect(replace).toHaveBeenCalledExactlyOnceWith(null, "", "/");
    expect(String(replace.mock.calls[0][2])).not.toContain("fresh");
  } finally {
    off?.();
  }
});

it("never swaps a signed-in token through a fragment and removes that anchor from the history entry", () => {
  saveToken("kept");
  location.hash = "#/runs/12";
  const replace = vi.spyOn(history, "replaceState");
  location.hash = "#token=other";
  expect(getToken()).toBe("kept");
  expect(localStorage.getItem("coagent.token")).toBe("kept");
  expect(currentRoute()).toEqual({ page: "run", id: "12", pane: null });
  expect(location.hash).toBe("#/runs/12");
  expect(replace).toHaveBeenCalledExactlyOnceWith(null, "", "#/runs/12");
  expect(String(replace.mock.calls[0][2])).not.toContain("other");
});
