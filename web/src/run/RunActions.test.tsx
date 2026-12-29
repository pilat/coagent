import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { sessions } from "../lib/client";
import { storedRoot } from "../lib/runs";
import { refreshList, S } from "../lib/store";
import { render } from "../test/render";
import { DialogForm } from "../ui/FormDialog";
import { killOf, orchestratorOf, RenameForm } from "./RunActions";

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

it("closes a rename only once the server took it", async () => {
  const set = vi.spyOn(sessions, "setSessionTitle").mockRejectedValueOnce(new Error("offline"));
  const onClose = vi.fn();
  render(<RenameForm root={root} opened onClose={onClose} />);
  const form = vi.mocked(DialogForm).mock.calls.at(-1)![0];
  form.onSubmit();
  await vi.waitFor(() => expect(set).toHaveBeenCalledWith({ sessionId: 7n, title: "Fix the login" }));
  await new Promise((done) => setTimeout(done));
  expect(onClose).not.toHaveBeenCalled();
  set.mockResolvedValueOnce({ $typeName: "coagent.v1.SetSessionTitleResponse" });
  form.onSubmit();
  await vi.waitFor(() => expect(onClose).toHaveBeenCalledOnce());
  expect(refreshList).toHaveBeenCalledWith(0);
});

it("asks about the run by its name and calls for that run", async () => {
  const kill = vi.spyOn(sessions, "killSession").mockResolvedValue({} as never);
  const mode = vi.spyOn(sessions, "setOrchestratorMode").mockResolvedValue({} as never);
  expect(killOf(root).text).toBe("“Fix the login” ends for good. Its output stays readable.");
  await killOf(root).call();
  expect(kill).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
  const off = orchestratorOf({ ...root, orch: true });
  expect(off.title).toBe("Turn orchestrator mode off");
  await off.call();
  expect(mode).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n, on: false });
});

