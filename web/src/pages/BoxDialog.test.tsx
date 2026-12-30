import { expect, it, vi } from "vitest";
import { render } from "../test/render";
import { BoxDialog, questionOf } from "./BoxDialog";

it("names what each act on a box destroys and what it leaves", () => {
  const [recreate, remove, all] = (["recreate", "remove", "removeAll"] as const).map((act) => questionOf(act, "shop", false));
  for (const question of [recreate, remove, all]) {
    expect(question.title).toContain("shop");
    expect(question.stays).toContain("The project's folder");
    expect(question.lost).toContain("Packages installed in the box");
  }
  for (const question of [recreate, remove]) expect(question.stays.join()).toContain("home directory");
  expect(all.lost.join()).toContain("home directory");
  expect(all.stays.join()).not.toContain("home directory");
  expect([recreate, remove, all].map((question) => !!question.destructive)).toEqual([false, true, true]);
  expect([recreate, remove, all].map((question) => !!question.tick)).toEqual([false, false, true]);
});

it("does not promise the new image while it waits for the restart", () => {
  expect(questionOf("recreate", "shop", true).confirm).toBe("Recreate from the old image");
});

it("blocks an open box dialog while Docker data is stale and releases it after a good read", () => {
  const props = {
    asked: { act: "recreate" as const, row: { name: "shop", workDir: "/shop" } },
    newBoxImage: "image:used",
    readError: "Docker is unavailable",
    onClose: vi.fn(),
  };
  const stale = BoxDialog(props);
  expect(stale.props.opened).toBe(true);
  expect(stale.props.blocked).toBe(true);
  expect(render(stale.props.children)).toContain("Docker does not answer");
  expect(props.onClose).not.toHaveBeenCalled();
  const fresh = BoxDialog({ ...props, readError: "" });
  expect(fresh.props.opened).toBe(true);
  expect(fresh.props.blocked).toBe(false);
  expect(render(fresh.props.children)).not.toContain("Docker does not answer");
});
