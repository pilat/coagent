import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { discovery, pipelines, sessions } from "../lib/client";
import * as send from "../lib/send";
import { S } from "../lib/store";
import { forgetToken, saveToken } from "../lib/token";
import { NewSessionForm } from "./NewSession";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(),
}));

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  forgetToken();
  localStorage.clear();
  location.hash = "";
  S.loaded = false;
  S.error = null;
  S.projects = [];
  S.roots.clear();
});

it("opens a started session while ListPipelines is still pending", async () => {
  vi.useFakeTimers();
  saveToken("present");
  vi.spyOn(discovery, "listProjects").mockResolvedValue({ projects: [] } as never);
  vi.spyOn(sessions, "listSessions").mockResolvedValue({ sessions: [] } as never);
  vi.spyOn(sessions, "createSession").mockResolvedValue({ sessionId: 7n } as never);
  vi.spyOn(send, "sendLocal").mockResolvedValue();
  let answer!: (value: never) => void;
  const read = vi.spyOn(pipelines, "listPipelines").mockImplementation(() => new Promise((done) => { answer = done; }));
  const place = { kind: "project" as const, value: "/work/shop" };
  const state: unknown[] = ["", "Check the login", [], false, { place, text: "" }];
  let index = 0;
  vi.mocked(useState).mockImplementation(() => {
    const field = index++;
    return [state[field], (next: unknown) => { state[field] = next; }] as never;
  });
  const close = vi.fn();
  const form = NewSessionForm({ place, title: "New session", opened: true, onClose: close });
  form.props.onSubmit();
  try {
    await vi.advanceTimersByTimeAsync(0);
    expect(read).toHaveBeenCalledOnce();
    expect(close).toHaveBeenCalledOnce();
    expect(location.hash).toBe("#/sessions/7");
  } finally {
    answer({ pipelines: [] } as never);
    await vi.advanceTimersByTimeAsync(0);
  }
});
