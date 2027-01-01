import { Select, Textarea } from "@mantine/core";
import { Children, isValidElement, useState, type FormEvent } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { FileField } from "../FileField";
import { startSession, type SessionPlace } from "../lib/startSession";
import { FormPanel } from "../ui/SidePanel";
import { NewSessionForm } from "./NewSession";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useState: vi.fn(),
}));
vi.mock("../lib/startSession", () => ({ startSession: vi.fn() }));

afterEach(() => vi.resetAllMocks());

function form(place: SessionPlace, opened = true) {
  const value = vi.fn();
  const state: unknown[] = ["", "Check the login", [], false, { place, text: "" }];
  let index = 0;
  vi.mocked(useState).mockImplementation(() => {
    const field = index++;
    return [state[field], (next: unknown) => {
      state[field] = typeof next === "function" ? next(state[field]) : next;
    }] as never;
  });
  const draw = (nextPlace = place, nextOpened = opened) => {
    place = nextPlace;
    opened = nextOpened;
    index = 0;
    return NewSessionForm({ place, title: "New run", opened, onClose: value }).props;
  };
  const fields = () => {
    const children = Children.toArray(draw().children).filter(isValidElement);
    const model = children.find((child) => child.type === Select)!;
    const files = children.find((child) => child.type === FileField)!;
    const task = Children.toArray((files.props as any).children(null).props.children)
      .filter(isValidElement).find((child) => child.type === Textarea)!;
    return { model: model.props as any, files: files.props as any, task: task.props as any };
  };
  const submit = () => {
    const panel = FormPanel({ ...draw(), asking: false, onAsk: () => {} });
    panel.props.children.props.onSubmit({ preventDefault: vi.fn() } as unknown as FormEvent);
  };
  return { draw, fields, submit };
}

it("cannot submit a task until a project is chosen, also through Enter", () => {
  const current = form({ kind: "project", value: "" });
  expect(current.draw().ready).toBe(false);
  current.submit();
  expect(startSession).not.toHaveBeenCalled();
});

it("does not start a session from a closed form during its exit", () => {
  const current = form({ kind: "project", value: "/work/shop" }, false);
  current.submit();
  expect(startSession).not.toHaveBeenCalled();
});

it("starts one session across separate submit events while its answer is pending", async () => {
  let refuse!: (error: Error) => void;
  vi.mocked(startSession).mockImplementation(() => new Promise((_, reject) => { refuse = reject; }));
  const current = form({ kind: "project", value: "/work/shop" });
  current.submit();
  current.submit();
  expect(startSession).toHaveBeenCalledExactlyOnceWith(
    { kind: "project", value: "/work/shop" }, "", "Check the login", [],
  );
  refuse(new Error("not available"));
  await Promise.resolve();
  current.submit();
  expect(startSession).toHaveBeenCalledTimes(2);
  refuse(new Error("not available"));
  await Promise.resolve();
});

it("keeps the typed draft, model and files after closing and choosing another project row", async () => {
  const shop: SessionPlace = { kind: "project", value: "/work/shop" };
  const notes: SessionPlace = { kind: "project", value: "/work/notes" };
  const current = form(shop);
  const file = new File(["notes"], "notes.txt");
  current.fields().task.onChange({ currentTarget: { value: "Keep the draft" } });
  current.fields().model.onChange("chosen-model");
  current.fields().files.onChange([file]);
  current.draw(shop, false);
  current.draw(notes, true);
  expect(current.fields().task.value).toBe("Keep the draft");
  expect(current.fields().model.value).toBe("chosen-model");
  expect(current.fields().files.files).toEqual([file]);
  vi.mocked(startSession).mockRejectedValue(new Error("folder refused"));
  current.submit();
  await Promise.resolve();
  expect(startSession).toHaveBeenCalledExactlyOnceWith(notes, "chosen-model", "Keep the draft", [file]);
});

it("keeps a refusal with its project when the form closes and hides it on another row", async () => {
  const shop: SessionPlace = { kind: "project", value: "/work/shop" };
  const current = form(shop);
  vi.mocked(startSession).mockRejectedValue(new Error("folder refused"));
  current.submit();
  await Promise.resolve();
  expect(current.draw().error).toBe("folder refused");
  current.draw(shop, false);
  expect(current.draw(shop, true).error).toBe("folder refused");
  expect(current.draw({ kind: "project", value: "/work/notes" }).error).toBe("");
  expect(current.fields().task.value).toBe("Check the login");
});
