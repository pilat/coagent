import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { questionOf } from "../pages/BoxDialog";
import { closeBoxError } from "./boxWork";
import { discovery } from "./client";

afterEach(() => {
  closeBoxError("/work/shop");
  vi.restoreAllMocks();
});

it.each(["create", "recreate", "remove", "removeAll"] as const)("sends the exact %s box request promised by the dialog", async (act) => {
  const createBox = vi.spyOn(discovery, "createBox").mockResolvedValue({} as never);
  const removeBox = vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  vi.spyOn(discovery, "listBoxes").mockResolvedValue(create(ListBoxesResponseSchema));
  await questionOf(act, "shop", false).run("/work/shop");
  if (act === "create" || act === "recreate") {
    expect(createBox).toHaveBeenCalledExactlyOnceWith(act === "create" ? { workDir: "/work/shop" } : { workDir: "/work/shop", replace: true });
    expect(removeBox).not.toHaveBeenCalled();
  } else {
    expect(removeBox).toHaveBeenCalledExactlyOnceWith({ workDir: "/work/shop", homeFiles: act === "removeAll" });
    expect(createBox).not.toHaveBeenCalled();
  }
});
