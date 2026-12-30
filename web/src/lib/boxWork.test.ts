import { expect, it, vi } from "vitest";
import { discovery } from "./client";
import { boxWork, closeBoxError, removeBox } from "./boxWork";

it("keeps a box refusal until it is closed", async () => {
  const remove = vi.spyOn(discovery, "removeBox").mockRejectedValue(new Error("Still at work"));
  await removeBox({ workDir: "/work/refused", image: "" }, false);
  expect(boxWork("/work/refused")).toMatchObject({ word: "", error: "Not removed: Still at work" });
  expect(boxWork("/work/refused")?.error).toContain("Still at work");
  closeBoxError("/work/refused");
  expect(boxWork("/work/refused")).toBeUndefined();
  remove.mockRestore();
});

it("keeps the acts on two boxes of one project apart", async () => {
  const remove = vi.spyOn(discovery, "removeBox").mockRejectedValue(new Error("Still at work"));
  await removeBox({ workDir: "/work/shop", image: "node:22" }, false);
  expect(remove).toHaveBeenCalledExactlyOnceWith({ workDir: "/work/shop", forImage: "node:22", homeFiles: false });
  expect(boxWork("/work/shop")).toBeUndefined();
  expect(boxWork(JSON.stringify(["/work/shop", "node:22"]))?.error).toContain("Still at work");
  closeBoxError(JSON.stringify(["/work/shop", "node:22"]));
  remove.mockRestore();
});
