import { useEffect } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { App } from "../App";
import { sessions } from "../lib/client";
import { rememberOpenedChat, useProjectChat } from "../lib/projectChat";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { forgetToken, saveToken } from "../lib/token";
import { render } from "../test/render";
import { ProjectChat } from "./ProjectChat";
import { SessionPage } from "./SessionPage";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useEffect: vi.fn(),
  useSyncExternalStore: (_subscribe: unknown, getSnapshot: () => unknown) => getSnapshot(),
}));
vi.mock("../lib/configuration", async (original) => ({
  ...await original<typeof import("../lib/configuration")>(), useConfigurationReads: vi.fn(),
}));
vi.mock("../lib/live", () => ({ startLive: vi.fn() }));
vi.mock("../lib/send", async (original) => ({
  ...await original<typeof import("../lib/send")>(), recoverInterruptedUploads: vi.fn(),
}));
vi.mock("../Shell", () => ({ Shell: () => null }));
vi.mock("./SessionPage", () => ({ SessionPage: vi.fn(() => null) }));

const folder = "/work/shop";

function knowChat() {
  S.roots.set("9", { ...storedRoot(9n), projectDir: folder, chat: true });
}

function runEffects() {
  const cleanups = vi.mocked(useEffect).mock.calls.splice(0).map(([effect]) => effect());
  return () => cleanups.forEach((cleanup) => cleanup?.());
}

afterEach(() => {
  vi.clearAllMocks();
  vi.restoreAllMocks();
  S.roots.clear();
  forgetToken();
  location.hash = "";
});

it("replaces a live chat's session address with its stable project address", () => {
  knowChat();
  saveToken("present");
  location.hash = "#/sessions/9/process/check";
  render(<App />);
  const clean = runEffects();
  try {
    expect(location.hash).toBe("#/projects/%2Fwork%2Fshop/chat/process/check");
  } finally {
    clean();
  }
});

it("replaces the old chat's pane address when /clear follows its successor", () => {
  knowChat();
  location.hash = "#/projects/%2Fwork%2Fshop/chat/process/check";
  const replace = vi.spyOn(location, "replace");
  render(<ProjectChat workDir={folder} pane={{ kind: "process", id: "check" }} />);
  vi.mocked(SessionPage).mock.lastCall?.[0].chat?.onNext("10");
  expect(replace).toHaveBeenCalledExactlyOnceWith("#/projects/%2Fwork%2Fshop/chat");
  expect(location.hash).toBe("#/projects/%2Fwork%2Fshop/chat");
});

it.each(["session list", "New project"])("does not reopen a chat already known from %s", (source) => {
  if (source === "session list") knowChat();
  else rememberOpenedChat(folder, 9n);
  const open = vi.spyOn(sessions, "openProjectChat").mockRejectedValue(new Error("Chat refused"));
  const Chat = () => <span>{useProjectChat(folder).id}</span>;
  expect(render(<Chat />)).toContain("<span>9</span>");
  const clean = runEffects();
  try {
    expect(open).not.toHaveBeenCalled();
  } finally {
    clean();
  }
});
