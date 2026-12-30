import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { Select, TagsInput, TextInput } from "@mantine/core";
import { Children, isValidElement, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration } from "../lib/client";
import { C, changeConfiguration } from "../lib/configuration";
import { boxSecretReason } from "../lib/providers";
import { render } from "../test/render";
import { SecretNameSelect } from "../ui/SecretNameSelect";
import { SecretForm } from "./SecretForm";
import { ImageForm } from "./BoxImageCard";

const acted = vi.hoisted(() => ({ refusal: null as { text: string; stale: boolean; general?: boolean } | null, run: vi.fn() }));

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn(), useRef: () => ({ current: null }) }));
vi.mock("../lib/configuration", async (original) => ({
  ...await original<typeof import("../lib/configuration")>(),
  useConfigurationAct: () => ({ busy: false, refusal: acted.refusal, run: acted.run }),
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
  acted.refusal = null;
  acted.run.mockClear();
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

it("keeps provider and box names visible but disabled for the other use", () => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, () => {}] as never);
  C.value = create(GetConfigurationResponseSchema, {
    saved: { providers: [{ name: "main", keySecret: "MODEL_NAME" }], boxSecrets: [{ name: "BOX_NAME", hosts: ["api.example.com"] }] },
    secretNames: ["BOX_NAME", "AVAILABLE"], providerKeyNames: ["MODEL_NAME", "AVAILABLE"],
  });
  const form = SecretForm({ onClose: vi.fn() });
  const picker = nodes(form).find((node) => node.type === SecretNameSelect)!;
  const field = SecretNameSelect(picker.props as Parameters<typeof SecretNameSelect>[0]);
  expect(nodes(field).find((node) => node.type === Select)!.props.data).toContainEqual({ value: "MODEL_NAME", label: "MODEL_NAME", disabled: true });
  expect(picker.props.taken("MODEL_NAME")).toBe("used by provider main");
  const provider = SecretNameSelect({ label: "Key", value: "", onChange: vi.fn(), taken: boxSecretReason, forProvider: true });
  expect(nodes(provider).find((node) => node.type === Select)!.props.data).toContainEqual({ value: "BOX_NAME", label: "BOX_NAME", disabled: true });
  expect(boxSecretReason("BOX_NAME")).toBe("used in the boxes");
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

it.each([undefined, "AVAILABLE"])("keeps a pasted refused host when Save is pressed: edited %s", (edited) => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [{ name: "AVAILABLE", hosts: ["before.example.com"] }] },
  });
  const draw = form(edited);
  if (!edited) nodes(draw()).find((node) => node.type === SecretNameSelect)!.props.onChange("AVAILABLE");
  const hosts = () => nodes(draw()).find((node) => node.type === TagsInput)!;
  hosts().props.onChange(["next.example.com", "*.example.com"]);
  hosts().props.onSearchChange("");
  const view = draw();
  const input = nodes(view).find((node) => node.type === TagsInput)!;
  const focus = vi.fn();
  if (input.props.ref) input.props.ref.current = { focus };
  expect(view.props.ready).toBe(true);
  expect(input.props.error).toContain("*.example.com cannot be used");
  view.props.onSubmit();
  expect(acted.run).not.toHaveBeenCalled();
  expect(focus).toHaveBeenCalledOnce();
  expect(hosts().props.error).toContain("*.example.com cannot be used");
  hosts().props.onInput();
  hosts().props.onSearchChange("");
  draw().props.onSubmit();
  expect(acted.run).toHaveBeenCalledOnce();
});

it("focuses unaccepted host text on Save and permits it after it is accepted", () => {
  const draw = form("AVAILABLE");
  const hosts = () => nodes(draw()).find((node) => node.type === TagsInput)!;
  hosts().props.onChange(["next.example.com"]);
  hosts().props.onSearchChange("another.example.com");
  const view = draw();
  const input = nodes(view).find((node) => node.type === TagsInput)!;
  const focus = vi.fn();
  if (input.props.ref) input.props.ref.current = { focus };
  view.props.onSubmit();
  expect(acted.run).not.toHaveBeenCalled();
  expect(focus).toHaveBeenCalledOnce();
  hosts().props.onChange(["next.example.com", "another.example.com"]);
  hosts().props.onSearchChange("");
  draw().props.onSubmit();
  expect(acted.run).toHaveBeenCalledOnce();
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

it.each(["secret", "image"])("puts a network Save failure on the %s form, not its field", async (kind) => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, () => {}] as never);
  vi.spyOn(configuration, "changeConfiguration").mockRejectedValue(new ConnectError("network unavailable", Code.Unavailable));
  vi.spyOn(configuration, "getConfiguration").mockResolvedValue(create(GetConfigurationResponseSchema));
  acted.refusal = await changeConfiguration({ case: "defaultBoxImage", value: "image:safe" });
  C.value = create(GetConfigurationResponseSchema, { saved: { defaultBoxImage: "image:safe" } });
  const view = kind === "secret" ? SecretForm({ onClose: vi.fn() }) : ImageForm({ onClose: vi.fn() });
  expect(view.props.error).toBe("Network unavailable");
  const field = nodes(view).find((node) => node.type === (kind === "secret" ? SecretNameSelect : TextInput))!;
  expect(field.props.error).toBeUndefined();
});

it.each([
  { field: "name", edited: undefined, reason: "config: box.secrets.INVALID-NAME: name is not an environment variable name" },
  { field: "host", edited: undefined, reason: 'config: box.secrets.AVAILABLE: "https://invalid.example.com" is not a plain lower-case DNS name' },
  { field: "host", edited: "AVAILABLE", reason: 'config: box.secrets.AVAILABLE: "https://invalid.example.com" is not a plain lower-case DNS name' },
  { field: "host", edited: undefined, reason: "config: box.secrets.AVAILABLE: at least one host is required" },
])("shows an existing-validation $field refusal on its field", async ({ field, edited, reason }) => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, () => {}] as never);
  vi.spyOn(configuration, "changeConfiguration").mockRejectedValue(new ConnectError(reason, Code.FailedPrecondition));
  vi.spyOn(configuration, "getConfiguration").mockResolvedValue(create(GetConfigurationResponseSchema));
  acted.refusal = await changeConfiguration({ case: "putBoxSecret", value: { name: edited ?? "AVAILABLE", hosts: ["api.example.com"] } });
  const view = SecretForm({ name: edited, onClose: vi.fn() });
  const input = nodes(view).find((node) => node.type === (field === "name" ? SecretNameSelect : TagsInput))!;
  expect(input.props.error).toBe(acted.refusal?.text);
  expect(view.props.error).toBe("");
});
