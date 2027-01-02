import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { questionOf } from "../pages/BoxDialog";
import { closeBoxError } from "./boxWork";
import { discovery } from "./client";

afterEach(() => {
  closeBoxError(JSON.stringify(["/work/shop", "node:22"]));
  closeBoxError("/work/shop");
  vi.restoreAllMocks();
});

it.each(["", "node:22"])("sends the exact stop request for image %j", async (image) => {
  const stopBox = vi.spyOn(discovery, "stopBox").mockResolvedValue({} as never);
  vi.spyOn(discovery, "listBoxes").mockResolvedValue(create(ListBoxesResponseSchema));
  const row = { name: "shop", workDir: "/work/shop", image, shared: false };
  await questionOf("stop", row, false).run(row);
  expect(stopBox).toHaveBeenCalledExactlyOnceWith({ workDir: "/work/shop", forImage: image });
});

it.each(["create", "recreate", "remove", "removeAll"] as const)("sends the exact %s default box request promised by the dialog", async (act) => {
  const createBox = vi.spyOn(discovery, "createBox").mockResolvedValue({} as never);
  const removeBox = vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  vi.spyOn(discovery, "listBoxes").mockResolvedValue(create(ListBoxesResponseSchema));
  const row = { name: "shop", workDir: "/work/shop", image: "", shared: false };
  await questionOf(act, row, false).run(row);
  const box = { workDir: "/work/shop", forImage: "" };
  if (act === "create" || act === "recreate") {
    expect(createBox).toHaveBeenCalledExactlyOnceWith(act === "create" ? box : { ...box, replace: true });
    expect(removeBox).not.toHaveBeenCalled();
  } else {
    expect(removeBox).toHaveBeenCalledExactlyOnceWith({ ...box, homeFiles: act === "removeAll" });
    expect(createBox).not.toHaveBeenCalled();
  }
});

it.each(["create", "recreate", "remove", "removeAll"] as const)("sends the exact %s box request promised by the dialog", async (act) => {
  const createBox = vi.spyOn(discovery, "createBox").mockResolvedValue({} as never);
  const removeBox = vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  vi.spyOn(discovery, "listBoxes").mockResolvedValue(create(ListBoxesResponseSchema));
  const row = { name: "shop", workDir: "/work/shop", image: "node:22", shared: false };
  await questionOf(act, row, false).run(row);
  const box = { workDir: "/work/shop", forImage: "node:22" };
  if (act === "create" || act === "recreate") {
    expect(createBox).toHaveBeenCalledExactlyOnceWith(act === "create" ? box : { ...box, replace: true });
    expect(removeBox).not.toHaveBeenCalled();
  } else {
    expect(removeBox).toHaveBeenCalledExactlyOnceWith({ ...box, homeFiles: act === "removeAll" });
    expect(createBox).not.toHaveBeenCalled();
  }
});
