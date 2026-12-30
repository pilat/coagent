import { expect, it, vi } from "vitest";
import { discovery } from "./client";
import { boxWork, closeBoxError, removeBox } from "./boxWork";

it("keeps a box refusal until it is closed", async () => {
  const remove = vi.spyOn(discovery, "removeBox").mockRejectedValue(new Error("Still at work"));
  await removeBox("/work/refused", false);
  expect(boxWork("/work/refused")).toMatchObject({ word: "", error: "Not removed: Still at work" });
  expect(boxWork("/work/refused")?.error).toContain("Still at work");
  closeBoxError("/work/refused");
  expect(boxWork("/work/refused")).toBeUndefined();
  remove.mockRestore();
});
