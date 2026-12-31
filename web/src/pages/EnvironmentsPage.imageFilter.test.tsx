import { create } from "@bufbuild/protobuf";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema, ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { P } from "../lib/pipelines";
import { render } from "../test/render";
import { BoxesCard } from "./EnvironmentsPage";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn() }));

afterEach(() => {
  vi.restoreAllMocks();
  S.loaded = false;
  S.projects = [];
  S.roots.clear();
  P.ready = false;
  P.pipelines = [];
  P.workDirs = [];
});

it("does not call a filtered box list empty before the pipeline images are known", () => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const value = typeof initial === "function" ? initial() : initial;
    return [value === "" ? "not-yet-read-image" : value, () => {}] as never;
  });
  S.loaded = true;
  S.projects = [create(ProjectSchema, { workDir: "/work/shop", name: "shop" })];
  const boxes = create(ListBoxesResponseSchema, {
    boxes: [{ workDir: "/work/shop", projectName: "shop", image: "image:old" }],
  });
  const page = () => render(<BoxesCard read={{ boxes, readAt: null, error: "" }} onAsk={() => {}} />);
  expect(page()).not.toContain("No boxes match.");
  P.ready = true;
  P.workDirs = ["/work/shop"];
  expect(page()).toContain("No boxes match.");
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
  const images = html.match(/<code[^>]*>(.*?)<\/code>/g)?.map((code) => code.replace(/<[^>]*>/g, ""));
  expect(images).toContain("image:old");
  expect(html).not.toContain("node:22");
});
