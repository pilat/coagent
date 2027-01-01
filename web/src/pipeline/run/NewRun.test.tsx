import { create } from "@bufbuild/protobuf";
import { Children, isValidElement, useRef, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ListPipelinesResponseSchema, type ListPipelinesResponse } from "../../gen/coagent/v1/coagent_pb";
import { pipelines } from "../../lib/client";
import { usePipelines } from "../../lib/usePipelines";
import { checkedChange } from "../../test/pipeline";
import { NewRunForm } from "./NewRun";
import { RunInputFields } from "./RunInputFields";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(), useRef: vi.fn(), useEffect: vi.fn(), useLayoutEffect: vi.fn((effect) => effect()) };
});

vi.mock("../../lib/usePipelines", () => ({ usePipelines: vi.fn() }));

afterEach(() => vi.restoreAllMocks());

type Form = ReactElement<{ onSubmit: () => void; busy: boolean; error: string; title: string; children: ReactNode }>;
type Inputs = ReactElement<Parameters<typeof RunInputFields>[0]>;

function renderForm() {
  const states: unknown[] = [];
  const refs: { current: unknown }[] = [];
  let state = 0;
  let ref = 0;
  vi.mocked(useRef).mockImplementation((initial) => {
    const index = ref++;
    return refs[index] ?? (refs[index] = { current: initial });
  });
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const index = state++;
    if (!(index in states)) states[index] = typeof initial === "function" ? initial() : initial;
    return [states[index], (value: unknown) => {
      states[index] = typeof value === "function" ? value(states[index]) : value;
    }] as never;
  });
  return (workDir: string, only?: Parameters<typeof NewRunForm>[0]["only"]) => {
    let form!: Form;
    for (let pass = 0; pass < 3; pass++) {
      state = 0;
      ref = 0;
      form = NewRunForm({ workDir, only, onClose: vi.fn() }) as Form;
    }
    const fields = Children.toArray(form.props.children).find((child): child is Inputs =>
      isValidElement(child) && child.type === RunInputFields,
    )!;
    return { form, fields };
  };
}

it("keeps edits after a delayed Start answer and leaves a new project's fields alone", async () => {
  const shop = checkedChange();
  const notes = { ...shop, id: shop.id + 1n, workDir: "/work/notes" };
  vi.mocked(usePipelines).mockReturnValue({
    pipelines: [shop, notes], known: () => true, ready: true, error: "", retry: vi.fn(),
  });
  let answer!: (result: ListPipelinesResponse) => void;
  vi.spyOn(pipelines, "listPipelines").mockImplementation(() => new Promise((resolve) => { answer = resolve; }));
  const draw = renderForm();
  const first = draw(shop.workDir);
  first.fields.props.onEdit("task", "Before the read");
  draw(shop.workDir).form.props.onSubmit();
  draw(shop.workDir).fields.props.onEdit("task", "Edited during the read");
  const changed = { ...shop, name: "Changed in another tab" };
  answer(create(ListPipelinesResponseSchema, { pipelines: [changed] }));
  await vi.waitFor(() => expect(draw(shop.workDir).form.props.busy).toBe(false));
  const updated = draw(shop.workDir);
  expect(updated.fields.props.inputs.task).toBe("Edited during the read");

  updated.fields.props.onEdit("task", "Review the changed pipeline");
  draw(shop.workDir).form.props.onSubmit();
  draw(notes.workDir).fields.props.onEdit("task", "Keep the new project's text");
  answer(create(ListPipelinesResponseSchema));
  await vi.waitFor(() => expect(draw(notes.workDir).form.props.busy).toBe(false));
  const other = draw(notes.workDir);
  expect(other.fields.props.inputs.task).toBe("Keep the new project's text");
  expect(other.form.props.error).toBe("");
});

it("rereads after removal and shows a pipeline added while the drawer stays open", async () => {
  const old = checkedChange();
  const added = { ...old, id: old.id + 1n, name: "Added meanwhile" };
  const read = { pipelines: [old], known: () => true, ready: true, error: "", retry: vi.fn() };
  vi.mocked(usePipelines).mockReturnValue(read);
  vi.spyOn(pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
  const draw = renderForm();
  draw(old.workDir, old).form.props.onSubmit();
  await vi.waitFor(() => expect(draw(old.workDir, old).form.props.error).toBe("This pipeline was removed."));
  expect(draw(old.workDir, old).fields).toBeUndefined();
  read.pipelines = [old, added];
  expect(draw(old.workDir, old).form.props.title).toBe("Run Added meanwhile in shop");
  expect(read.retry).toHaveBeenCalledOnce();
});
