import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { C } from "../lib/configuration";
import { render } from "../test/render";
import { BoxDialog, questionOf } from "./BoxDialog";

afterEach(() => { C.value = null; });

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
  const dialog = BoxDialog({ asked: { act, row: { name: "shop", workDir: "/shop", image: "", shared: false } }, defaultBoxImage: "image:used", onClose: vi.fn() });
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
  const stale = BoxDialog(props);
  expect(stale.props.opened).toBe(true);
  expect(stale.props.blocked).toBe(true);
  expect(render(stale.props.children)).toContain("Boxes could not be read");
  expect(props.onClose).not.toHaveBeenCalled();
  const fresh = BoxDialog({ ...props, readError: "" });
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
    const dialog = BoxDialog({ asked: { act: "remove", row: { name: "shop", workDir: "/shop", image: "", shared: false } }, defaultBoxImage: "image:used", readError: "server unavailable", onClose: vi.fn() });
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
    const dialog = BoxDialog({ asked: { act: "remove", row: { name: "shop", workDir: "/shop", image: "", shared: false } }, defaultBoxImage: "image:used", readError: "boxes could not be read", onClose: vi.fn() });
    const html = render(dialog.props.children);
    expect(html).toContain("Boxes could not be read");
    expect(html).not.toContain("Docker does not answer");
    expect(html).not.toContain("server does not answer");
    expect(dialog.props.blocked).toBe(true);
  } finally {
    C.error = "";
  }
});
