import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema, ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { BoxCard } from "../pages/BoxCard";
import { BoxImage } from "../pages/BoxFacts";
import { render } from "../test/render";
import { boxKey, projectBoxes } from "./boxes";
import { boxWork, closeBoxError, recreateBox } from "./boxWork";
import { discovery } from "./client";
import { forgetToken, saveToken } from "./token";

const target = { workDir: "/work/shop", name: "Shop", image: "node:22" };

afterEach(() => {
  closeBoxError(boxKey(target));
  forgetToken();
  vi.restoreAllMocks();
});

it.each([true, false])("keeps a named box's refusal and retry visible after its container disappears (listed: %s)", async (listed) => {
  saveToken("present".repeat(4));
  const boxes = create(ListBoxesResponseSchema, { defaultBoxImage: "image:new" });
  const read = vi.spyOn(discovery, "listBoxes").mockResolvedValue(boxes);
  vi.spyOn(discovery, "createBox").mockRejectedValue(new Error("the old box is removed, but the new one could not be made: no bash"));
  const projects = listed ? [create(ProjectSchema, { workDir: target.workDir, name: target.name })] : [];
  await recreateBox(target);
  expect(read).toHaveBeenCalledOnce();
  const row = projectBoxes(projects, boxes.boxes).find((row) => row.image === target.image);
  expect(row).toBeDefined();
  expect(row).toMatchObject({ name: "Shop", image: "node:22", box: undefined });
  const html = render(<BoxCard row={row!} read={{ boxes, readAt: null, error: "" }} />);
  expect(html).toContain("Not recreated: the old box is removed");
  expect(html).toContain("no bash");
  expect(html).toContain("Create box");
  const image = render(<BoxImage row={row!} defaultBoxImage="image:new" />).replace(/<[^>]*>/g, "");
  expect(image).toContain("node:22");
  closeBoxError(boxKey(target));
  expect(projectBoxes(projects, boxes.boxes).some((row) => row.image === target.image)).toBe(false);
});

it("keeps a named box's busy state visible until its fresh answer arrives", async () => {
  saveToken("present".repeat(4));
  const boxes = create(ListBoxesResponseSchema);
  let answer!: (boxes: ReturnType<typeof create<typeof ListBoxesResponseSchema>>) => void;
  const read = vi.spyOn(discovery, "listBoxes").mockImplementation(() => new Promise(resolve => { answer = resolve; }));
  vi.spyOn(discovery, "createBox").mockResolvedValue({} as never);
  const pending = recreateBox(target);
  await vi.waitFor(() => expect(read).toHaveBeenCalledOnce());
  const row = projectBoxes([], []).find((row) => row.image === target.image);
  try {
    expect(row).toBeDefined();
    expect(boxWork(boxKey(row!))?.word).toBe("Recreating…");
    const image = render(<BoxImage row={row!} defaultBoxImage="image:new" />).replace(/<[^>]*>/g, "");
    expect(image).toContain("node:22");
  } finally {
    answer(boxes);
    await pending;
  }
  expect(projectBoxes([], [])).toEqual([]);
});
