import { useEffect, useSyncExternalStore } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { App } from "../App";
import { Gate } from "../Gate";
import { C, retryConfiguration, useConfigurationReads } from "./configuration";
import { forgetToken, getToken, saveToken } from "./token";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useEffect: vi.fn(), useSyncExternalStore: vi.fn(),
}));

const cleanups: (() => void)[] = [];

function Probe() {
  useConfigurationReads();
  return null;
}

function mount() {
  const effects: (() => void | (() => void))[] = [];
  vi.mocked(useEffect).mockImplementation((effect) => { effects.push(effect); });
  renderToStaticMarkup(<Probe />);
  for (const effect of effects) {
    const cleanup = effect();
    if (cleanup) cleanups.push(cleanup);
  }
}

function unmount() {
  cleanups.splice(0).forEach((cleanup) => cleanup());
}

afterEach(() => {
  unmount();
  forgetToken();
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("returns to sign-in and ends configuration reads when a token is revoked", async () => {
  vi.useFakeTimers();
  vi.mocked(useSyncExternalStore).mockImplementation((_subscribe, snapshot) => snapshot());
  const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValueOnce(new Response(
    JSON.stringify({ code: "unauthenticated", message: "invalid bearer token" }),
    { status: 401, headers: { "Content-Type": "application/json" } },
  ));
  vi.stubGlobal("fetch", fetch);
  saveToken("revoked".repeat(4));
  mount();
  await vi.advanceTimersByTimeAsync(0);

  expect(fetch).toHaveBeenCalledOnce();
  expect(fetch.mock.calls[0][0]).toBe(`${location.origin}/coagent.v1.ConfigurationService/GetConfiguration`);
  expect(new Headers(fetch.mock.calls[0][1]?.headers).get("Authorization")).toBe(`Bearer ${"revoked".repeat(4)}`);
  expect(getToken()).toBeNull();
  expect(localStorage.getItem("coagent.token")).toBeNull();
  const page = App();
  expect(page.type).toBe(Gate);
  expect(page.props.notice).toContain("The server did not accept this token.");
  unmount();
  expect(fetch.mock.calls[0][1]?.signal?.aborted).toBe(true);
  retryConfiguration();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(fetch).toHaveBeenCalledOnce();
  expect(C.value).toBeNull();
  expect(C.error).toBe("");

  fetch.mockResolvedValue(new Response(JSON.stringify({ revision: "signed-in-again" }), {
    headers: { "Content-Type": "application/json" },
  }));
  saveToken("current".repeat(4));
  expect(App().type).not.toBe(Gate);
  mount();
  await vi.advanceTimersByTimeAsync(0);
  expect(fetch).toHaveBeenCalledTimes(2);
  expect(new Headers(fetch.mock.calls[1][1]?.headers).get("Authorization")).toBe(`Bearer ${"current".repeat(4)}`);
  expect(C.value?.revision).toBe("signed-in-again");
  expect(C.error).toBe("");
});
