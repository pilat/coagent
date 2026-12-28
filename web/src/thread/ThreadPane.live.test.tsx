import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { InputSender, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { Composer } from "./Composer";
import { useStatus } from "./Status";
import { ThreadPane } from "./ThreadPane";
import { useLog } from "./useLog";

vi.mock("./useLog", () => ({ useLog: vi.fn() }));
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
  { sid: 1n, live: false },
  { sid: 1n, live: true },
  { sid: 2n, live: true },
])("reads Status and commands only for the followed session: $sid, live $live", ({ sid, live }) => {
  S.open = "1";
  S.roots.clear();
  if (live) S.roots.set(String(sid), {
    id: sid, key: String(sid), name: "", project: "tool", projectDir: "/src/tool", title: "Task",
    scheduled: false, workDir: "/src/tool", model: "model", effort: "", status: "active",
    over: true, orch: false, temp: false, at: 0, state: RuntimeState.IDLE,
    ctx: 0, win: 0, ask: InputSender.HUMAN, askFrom: 0n,
  });
  vi.mocked(useLog).mockReturnValue({
    rows: [], inputs: [], loading: false, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: !live, error: null, sid, loadEarlier: vi.fn(),
  });
  renderToStaticMarkup(<ThreadPane phone place="chip" />);
  expect(useStatus).toHaveBeenCalledWith("1", sid, false, live);
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ sid, live, disabled: !live });
});
