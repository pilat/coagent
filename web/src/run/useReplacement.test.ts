import { useEffect, useRef } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { go } from "../lib/route";
import { saveLocalMsgs } from "../lib/store";
import { carryUnsent } from "./Composer";
import { useReplacement } from "./useRunPage";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useEffect: vi.fn(), useRef: vi.fn(),
}));
vi.mock("../lib/route", () => ({ go: vi.fn() }));
vi.mock("./Composer", () => ({ carryUnsent: vi.fn(() => true) }));

function page() {
  const refs = [{ current: false }, { current: false }];
  return (next: bigint, live: boolean) => {
    refs.forEach((ref) => vi.mocked(useRef).mockReturnValueOnce(ref));
    vi.mocked(useEffect).mockImplementationOnce((effect) => { effect(); });
    useReplacement("1", next, live);
  };
}
afterEach(() => {
  localStorage.clear();
  vi.clearAllMocks();
});

it("waits for sending to finish, carries once and follows a replacement seen live without its pane", () => {
  const draw = page();
  draw(0n, true);
  saveLocalMsgs("1", [{ ikey: "pending", text: "/clear", status: "sending", at: 0, after: "0" }]);
  draw(2n, false);
  expect(go).not.toHaveBeenCalled();
  expect(carryUnsent).not.toHaveBeenCalled();
  saveLocalMsgs("1", []);
  draw(2n, false);
  expect(go).toHaveBeenCalledExactlyOnceWith({ page: "run", id: "2", pane: null });
  draw(2n, false);
  expect(carryUnsent).toHaveBeenCalledOnce();
  expect(carryUnsent).toHaveBeenLastCalledWith("1", "2");
});

it("carries an already cleared run's unsent things once and leaves its address alone", () => {
  const draw = page();
  draw(2n, false);
  draw(2n, false);
  expect(carryUnsent).toHaveBeenCalledExactlyOnceWith("1", "2");
  expect(go).not.toHaveBeenCalled();
});
