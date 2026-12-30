import { create } from "@bufbuild/protobuf";
import { useRef, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import {
  ConfigurationDifference_Change as Change,
  ConfigurationDifference_Kind as Kind,
  GetConfigurationResponseSchema,
} from "../gen/coagent/v1/coagent_pb";
import type { ModelRow } from "../lib/configuredModels";
import { render } from "../test/render";

vi.mock("react", async (original) => {
  const actual = await original<typeof import("react")>();
  return { ...actual, useRef: vi.fn(actual.useRef) };
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("draws a vanished held model as gone without old tags, edit link or menu, then releases it", async () => {
  vi.resetModules();
  const listeners = new Map<string, (event: object) => void>();
  vi.spyOn(window, "addEventListener").mockImplementation((name, listener) => {
    listeners.set(name, listener as (event: object) => void);
  });
  const { C } = await import("../lib/configuration");
  const { modelRows } = await import("../lib/configuredModels");
  const { ModelTable } = await import("./ModelTable");
  const { DataTable } = await import("../ui/DataTable");
  C.value = create(GetConfigurationResponseSchema, {
    saved: { defaultModel: "one", models: [
      { id: "one", provider: "main" }, { id: "temporary", provider: "main", tags: ["temporary-tag"] },
    ] },
    inUse: { defaultModel: "one", models: [{ id: "one", provider: "main" }] },
    pending: [{ kind: Kind.MODEL, name: "temporary", change: Change.ADDED }],
  });
  let pointed = false;
  const body = { current: { matches: () => pointed, querySelector: () => null } };
  const drawn = { current: { rows: [] as ModelRow[], view: undefined } };
  const draw = () => {
    const table = ModelTable({ rows: modelRows(), busy: "", refused: { key: "", text: "" },
      onClear: vi.fn(), onEdit: vi.fn(), onRemove: vi.fn(), onChange: vi.fn() });
    vi.stubGlobal("document", { hidden: false });
    vi.mocked(useRef).mockReturnValueOnce(body).mockReturnValueOnce(drawn);
    const content = DataTable(table.props) as ReactElement<{ children: ReactNode }>;
    vi.unstubAllGlobals();
    return render(content);
  };
  expect(draw()).toContain("temporary-tag");
  pointed = true;
  listeners.get("pointermove")!({ pointerType: "mouse" });
  C.value.saved!.models.pop();
  C.value.pending = [];
  const html = draw();
  const row = html.match(/<tr[^>]*data-row="temporary"[^>]*>(.*?)<\/tr>/)![1];
  expect(row).toMatch(/<span[^>]*class="[^"]*gone[^"]*"[^>]*>temporary<\/span>/);
  expect(row).not.toContain("temporary-tag");
  expect(row).not.toContain("Actions on temporary");
  expect(row).not.toContain("After the restart");
  expect(row).not.toContain("<button");
  pointed = false;
  expect(draw()).not.toContain('data-row="temporary"');
  C.value = null;
});
