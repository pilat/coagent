import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { InputSender, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { Composer } from "./Composer";
import { useStatus } from "./Status";
import { ThreadPane } from "./ThreadPane";
import { useLog } from "../run/useLog";

vi.mock("../run/useLog", () => ({ useLog: vi.fn() }));
vi.mock("./Status", async (original) => ({
  ...await original<typeof import("./Status")>(), useStatus: vi.fn(),
}));
vi.mock("./Composer", () => ({ Composer: vi.fn(() => null) }));

afterEach(() => {
  S.roots.clear();
  S.open = "";
  vi.clearAllMocks();
});

it.each([
  { sid: 1n, live: false, next: 0n },
  { sid: 1n, live: true, next: 0n },
  { sid: 2n, live: false, next: 2n },
  { sid: 1n, live: false, next: 2n },
])("reads Status and commands only for the addressed run: listed $sid, live $live", ({ sid, live, next }) => {
  S.open = "1";
  S.roots.clear();
  if (live || next) S.roots.set(String(sid), {
    id: sid, key: String(sid), name: "", project: "tool", projectDir: "/src/tool", title: "Task",
    scheduled: false, workDir: "/src/tool", model: "model", effort: "", status: "active",
    over: true, orch: false, temp: false, at: 0, state: RuntimeState.IDLE,
    ctx: 0, win: 0, ask: InputSender.HUMAN, askFrom: 0n,
  });
  vi.mocked(useLog).mockReturnValue({
    rows: [], inputs: [], loading: false, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: !live, error: null, next, loadEarlier: vi.fn(),
  });
  renderToStaticMarkup(<ThreadPane phone place="chip" />);
  expect(useStatus).toHaveBeenCalledWith("1", 1n, false, live);
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ sid: 1n, live, disabled: !live });
});
