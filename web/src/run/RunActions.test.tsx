import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { sessions } from "../lib/client";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { killOf, orchestratorOf } from "./RunActions";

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
  const mode = vi.spyOn(sessions, "setOrchestratorMode").mockResolvedValue({} as never);
  expect(killOf(root).title).toBe("Kill “Fix the login”?");
  expect(killOf(root).text).toContain("You can still read its output.");
  await killOf(root).call();
  expect(kill).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
  const off = orchestratorOf({ ...root, orch: true });
  expect(off).toMatchObject({ title: "Turn orchestrator mode off for “Fix the login”?", confirm: "Turn off" });
  await off.call();
  expect(mode).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n, on: false });
});

it("grants orchestrator mode from the run's menu question", async () => {
  const mode = vi.spyOn(sessions, "setOrchestratorMode").mockResolvedValue({} as never);
  const action = orchestratorOf(root);
  expect(action).toMatchObject({ title: "Turn orchestrator mode on for “Fix the login”?", confirm: "Turn on" });
  await action.call();
  expect(mode).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n, on: true });
});

