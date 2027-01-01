import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { sessions } from "../lib/client";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { killOf } from "./RunActions";

vi.mock("../ui/FormDialog", () => ({ DialogForm: vi.fn(() => null) }));
vi.mock("../lib/store", async (original) => ({
  ...await original<typeof import("../lib/store")>(), refreshList: vi.fn(),
}));

const root = { ...storedRoot(7n), title: "Fix the login" };

beforeEach(() => S.roots.set(root.key, root));
afterEach(() => {
  S.roots.clear();
  vi.restoreAllMocks();
});

it("asks about the run by its name and calls for that run", async () => {
  const kill = vi.spyOn(sessions, "killSession").mockResolvedValue({} as never);
  expect(killOf(root).title).toBe("Kill “Fix the login”?");
  expect(killOf(root).text).toContain("You can still read its output.");
  await killOf(root).call();
  expect(kill).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
});
