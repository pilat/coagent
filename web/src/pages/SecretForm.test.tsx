import { create } from "@bufbuild/protobuf";
import { Select, TagsInput, TextInput } from "@mantine/core";
import { Children, isValidElement, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { render } from "../test/render";
import { SecretNameSelect } from "../ui/SecretNameSelect";
import { SecretForm } from "./SecretForm";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn() }));
vi.mock("../lib/configuration", async (original) => ({
  ...await original<typeof import("../lib/configuration")>(),
  useConfigurationAct: () => ({ busy: false, refusal: null, run: () => {} }),
}));
vi.mock("../ui/SidePanel", () => ({
  SAVED_NOTE: "Saved after restart",
  SidePanelForm: ({ children }: { children: ReactNode }) => <form>{children}</form>,
}));

type Node = ReactElement<Record<string, any>>;
const nodes = (node: ReactNode): Node[] => Children.toArray(node).flatMap((child) => isValidElement(child)
  ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);

afterEach(() => {
  C.value = null;
  vi.restoreAllMocks();
});

it("lists already added secret names as disabled and provides no password field", () => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, () => {}] as never);
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [{ name: "ADDED", hosts: ["api.example.com"] }] },
    secretNames: ["ADDED", "AVAILABLE"],
  });
  const form = SecretForm({ onClose: () => {} });
  const picker = nodes(form).find((node) => node.type === SecretNameSelect)!;
  const fields = SecretNameSelect(picker.props as Parameters<typeof SecretNameSelect>[0]);
  const select = nodes(fields).find((node) => node.type === Select)!;
  expect(select.props.data).toEqual([
    { value: "ADDED", label: "ADDED", disabled: true },
    { value: "AVAILABLE", label: "AVAILABLE", disabled: false },
  ]);
  expect(picker.props.taken("ADDED")).toBe("already added");
  const inputTypes = [...render(form).matchAll(/<input\b[^>]*type="([^"]+)"/g)].map(([, type]) => type);
  expect(inputTypes).not.toContain("password");
  const valueLabel = /<label\b[^>]*>Value<\/label>/;
  expect(render(<TextInput label="Value" />)).toMatch(valueLabel);
  expect(render(form)).not.toMatch(valueLabel);
});

function form(name?: string) {
  const state: unknown[] = [];
  return () => {
    let field = 0;
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const index = field++;
      if (!(index in state)) state[index] = typeof initial === "function" ? initial() : initial;
      return [state[index], (next: unknown) => { state[index] = next; }] as never;
    });
    return SecretForm({ name, onClose: () => {} });
  };
}

it("protects uncommitted and refused host text even while the accepted hosts stay unchanged", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [{ name: "ADDED", hosts: ["api.example.com"] }] },
  });
  const draw = form("ADDED");
  const hosts = () => nodes(draw()).find((node) => node.type === TagsInput)!;
  expect(draw().props.dirty).toBe(false);
  hosts().props.onSearchChange("next.example.com");
  expect(draw().props.dirty).toBe(true);
  hosts().props.onSearchChange("");
  expect(draw().props.dirty).toBe(false);
  hosts().props.onChange(["api.example.com", "*.example.com"]);
  expect(hosts().props.value).toEqual(["api.example.com"]);
  expect(hosts().props.error).toContain("*.example.com cannot be used");
  expect(draw().props.dirty).toBe(true);
});

it("protects an unselected name search and becomes clean again when it is cleared", () => {
  const draw = form();
  const names = () => nodes(draw()).find((node) => node.type === SecretNameSelect)!;
  expect(draw().props.dirty).toBe(false);
  names().props.onSearchChange("UNLISTED");
  expect(draw().props.dirty).toBe(true);
  names().props.onSearchChange("");
  expect(draw().props.dirty).toBe(false);
});

it("clears the raw name search once an entry is selected", () => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => [initial, () => {}] as never);
  const onSearchChange = vi.fn();
  const onChange = vi.fn();
  const field = SecretNameSelect({ label: "Name", value: "", onChange, onSearchChange, taken: () => "" });
  const select = nodes(field).find((node) => node.type === Select)!;
  select.props.onSearchChange("AVAIL");
  select.props.onChange("AVAILABLE");
  expect(onSearchChange).toHaveBeenLastCalledWith("");
  expect(onChange).toHaveBeenCalledExactlyOnceWith("AVAILABLE");
});

it("opens a fresh secret form with current hosts after the previous form was closed", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [{ name: "ADDED", hosts: ["before.example.com"] }] },
  });
  const previous = form("ADDED");
  const hosts = (draw: ReturnType<typeof form>) => nodes(draw()).find((node) => node.type === TagsInput)!;
  hosts(previous).props.onChange(["typed.example.com"]);
  previous().props.onClose();
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [{ name: "ADDED", hosts: ["current.example.com"] }] },
  });
  const next = form("ADDED");
  expect(hosts(next).props.value).toEqual(["current.example.com"]);
  expect(next().props.dirty).toBe(false);
});
