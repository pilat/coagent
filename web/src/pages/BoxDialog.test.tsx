import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema, RunSchema } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { C } from "../lib/configuration";
import { storedRoot } from "../lib/sessionRows";
import { useWorkingRuns } from "../lib/workingRuns";
import { render } from "../test/render";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { BoxDialog, questionOf } from "./BoxDialog";

vi.mock("../lib/workingRuns", async (original) => ({
  ...await original<typeof import("../lib/workingRuns")>(),
  useWorkingRuns: vi.fn(() => ({ runs: [], images: new Map(), error: "", pending: false, retry: vi.fn() })),
}));

afterEach(() => { C.value = null; });

function drawBoxDialog(props: Parameters<typeof BoxDialog>[0]) {
  const dialog = BoxDialog(props);
  return dialog.type === ConfirmDialog ? dialog : dialog.type(dialog.props);
}

it("names work that Stop ends and keeps Recreate blocked", () => {
  const work = {
    runs: [create(RunSchema, { id: 3n, title: "Build shop" })],
    images: new Map(), error: "", pending: false, retry: vi.fn(),
  };
  vi.mocked(useWorkingRuns).mockReturnValueOnce(work).mockReturnValueOnce(work);
  const row = { name: "shop", workDir: "/shop", image: "", shared: false };
  const props = { defaultBoxImage: "image:used", onClose: vi.fn() };
  const stop = drawBoxDialog({ ...props, asked: { act: "stop", row } });
  const html = render(stop.props.children);
  expect(html).toContain("Ends now");
  expect(html).toContain("Build shop");
  expect(html).toContain("This work does not continue by itself.");
  expect(stop.props.blocked).toBeFalsy();

  const recreate = drawBoxDialog({ ...props, asked: { act: "recreate", row } });
  expect(recreate.props.blocked).toBe(true);
  expect(render(recreate.props.children)).toContain("Stop it first");
});

it("blocks Stop and offers a retry when the work cannot be read", () => {
  vi.mocked(useWorkingRuns).mockReturnValueOnce({
    runs: [], images: new Map(), error: "Run list interrupted", pending: false, retry: vi.fn(),
  });
  const row = { name: "shop", workDir: "/shop", image: "", shared: false };
  const stop = drawBoxDialog({ asked: { act: "stop", row }, defaultBoxImage: "image:used", onClose: vi.fn() });
  expect(stop.props.blocked).toBe(true);
  const html = render(stop.props.children);
  expect(html).toContain("Run list interrupted");
  expect(html).toContain("Try again");
});

it("offers Create box without asking what would be interrupted", () => {
  const root = { ...storedRoot(7n), projectDir: "/shop", over: false };
  S.roots.set(root.key, root);
  vi.mocked(useWorkingRuns).mockClear();
  try {
    const row = { name: "shop", workDir: "/shop", image: "", shared: false };
    const dialog = BoxDialog({ asked: { act: "create", row }, defaultBoxImage: "image:used", onClose: vi.fn() });
    expect(dialog.props.blocked).toBeFalsy();
    expect(render(dialog.props.children)).not.toContain("Stop it first");
    expect(useWorkingRuns).not.toHaveBeenCalled();
  } finally {
    S.roots.delete(root.key);
  }
});

it("names what each act on a box destroys and what it leaves", () => {
  const [recreate, remove, all] = (["recreate", "remove", "removeAll"] as const).map((act) => questionOf(act, { name: "shop", image: "" }, false));
  for (const question of [recreate, remove, all]) {
    expect(question.title).toContain("shop");
    expect(question.stays).toContain("The project's folder");
    expect(question.lost).toContain("Everything installed or written in the box outside its home directory and the project's folder");
  }
  for (const question of [recreate, remove]) expect(question.stays.join()).toContain("home directory");
  expect(all.lost.join()).toContain("home directory");
  expect(all.stays.join()).not.toContain("home directory");
  expect([recreate, remove, all].map((question) => !!question.destructive)).toEqual([false, true, true]);
  expect([recreate, remove, all].map((question) => !!question.tick)).toEqual([false, false, true]);
});

it("does not promise the new image while it waits for the restart", () => {
  expect(questionOf("recreate", { name: "shop", image: "" }, true).confirm).toBe("Recreate from the old image");
});

it.each(["create", "recreate"] as const)("names the saved and in-use images while %s waits for the restart", (act) => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { defaultBoxImage: "image:saved" }, inUse: { defaultBoxImage: "image:used" },
    pending: [{ kind: 1, change: 2 }],
  });
  const dialog = drawBoxDialog({ asked: { act, row: { name: "shop", workDir: "/shop", image: "", shared: false } }, defaultBoxImage: "image:used", onClose: vi.fn() });
  const html = render(dialog.props.children);
  expect(html).toContain("waits for the restart");
  const text = html.replace(/<[^>]*>/g, "");
  expect(text).toContain("image:saved");
  expect(text).toContain("image:used");
});

it("blocks an open box dialog while Docker data is stale and releases it after a good read", () => {
  const props = {
    asked: { act: "recreate" as const, row: { name: "shop", workDir: "/shop", image: "", shared: false } },
    defaultBoxImage: "image:used",
    readError: "Docker is unavailable",
    onClose: vi.fn(),
  };
  const stale = drawBoxDialog(props);
  expect(stale.props.opened).toBe(true);
  expect(stale.props.blocked).toBe(true);
  expect(render(stale.props.children)).toContain("Boxes could not be read");
  expect(props.onClose).not.toHaveBeenCalled();
  const fresh = drawBoxDialog({ ...props, readError: "" });
  expect(fresh.props.opened).toBe(true);
  expect(fresh.props.blocked).toBe(false);
  expect(render(fresh.props.children)).not.toContain("Boxes could not be read");
});

it.each(["recreate", "remove", "removeAll"] as const)("names all files lost by %s outside the preserved folders", (act) => {
  expect(questionOf(act, { name: "shop", image: "" }, false).lost).toContain("Everything installed or written in the box outside its home directory and the project's folder");
});

it("calls a failed read a server outage when the server's other reads also failed", () => {
  S.error = "server unavailable";
  try {
    const dialog = drawBoxDialog({ asked: { act: "remove", row: { name: "shop", workDir: "/shop", image: "", shared: false } }, defaultBoxImage: "image:used", readError: "server unavailable", onClose: vi.fn() });
    const html = render(dialog.props.children);
    expect(html).toContain("server does not answer");
    expect(html).not.toContain("Docker does not answer");
    expect(dialog.props.blocked).toBe(true);
  } finally {
    S.error = null;
  }
});

it("does not blame Docker or server availability when only a configuration read failed", () => {
  C.error = "the configuration cannot be shown right now";
  try {
    const dialog = drawBoxDialog({ asked: { act: "remove", row: { name: "shop", workDir: "/shop", image: "", shared: false } }, defaultBoxImage: "image:used", readError: "boxes could not be read", onClose: vi.fn() });
    const html = render(dialog.props.children);
    expect(html).toContain("Boxes could not be read");
    expect(html).not.toContain("Docker does not answer");
    expect(html).not.toContain("server does not answer");
    expect(dialog.props.blocked).toBe(true);
  } finally {
    C.error = "";
  }
});
