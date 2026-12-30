import { create } from "@bufbuild/protobuf";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { render } from "../test/render";
import { BoxesCard } from "./EnvironmentsPage";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn() }));

afterEach(() => {
  vi.restoreAllMocks();
  S.loaded = false;
  S.projects = [];
  S.roots.clear();
});

it("filters the visible image of a default box as well as a named box", () => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const value = typeof initial === "function" ? initial() : initial;
    return [value === "" ? "image:old" : value, () => {}] as never;
  });
  S.loaded = true;
  const boxes = create(ListBoxesResponseSchema, {
    defaultBoxImage: "image:new",
    boxes: [
      { workDir: "/work/shop", projectName: "shop", image: "image:old" },
      { workDir: "/work/shop", projectName: "shop", image: "node:22", forImage: "node:22" },
    ],
  });
  const html = render(<BoxesCard read={{ boxes, readAt: null, error: "" }} onAsk={() => {}} />);
  expect(html).toContain("image:old</code>");
  expect(html).not.toContain("node:22");
});
