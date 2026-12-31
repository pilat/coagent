import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { ListBoxesResponseSchema, ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { P } from "../lib/pipelines";
import { S } from "../lib/store";
import { render } from "../test/render";
import { MonoValue } from "../ui/Values";
import { BoxesCard } from "./EnvironmentsPage";

afterEach(() => {
  Object.assign(P, { ready: false, pipelines: [], workDirs: [] });
  Object.assign(S, { loaded: false, projects: [] });
  S.roots.clear();
});

it("keeps image pieces whole, permits a break after delimiters and preserves selected text", () => {
  const image = "registry.example.com/infra/box:terraform-1.15";
  const html = render(<MonoValue image copy="Copy image">{image}</MonoValue>);
  const code = html.match(/<code[^>]*>(.*?)<\/code>/)![1];
  expect(code.replace(/<[^>]*>/g, "")).toBe(image);
  expect(code).toContain("registry.example.com/</span><wbr/>");
  expect(code).toContain("terraform-</span><wbr/>");
  expect(code.match(/<wbr\//g)).toHaveLength(4);
  expect(code).toContain("max-width:100%;overflow-wrap:anywhere");
  expect(html).toContain('aria-label="Copy image"');
  expect(code).not.toContain("\u200b");
});

it("leaves unused project-column space for the image", () => {
  Object.assign(P, { ready: true, workDirs: ["/work/shop"] });
  S.loaded = true;
  S.projects = [create(ProjectSchema, { workDir: "/work/shop", name: "shop" })];
  const boxes = create(ListBoxesResponseSchema, {
    boxes: [{ workDir: "/work/shop", image: "registry.example.com/infra/box:terraform-1.15" }],
  });
  const html = render(<BoxesCard read={{ boxes, error: "", readAt: null }} onAsk={() => {}} />);
  const project = html.match(/<th\b[^>]*width:([\d.]+)%[^>]*>Project<\/th>/);
  expect(Number(project?.[1])).toBeLessThanOrEqual(18);
});
