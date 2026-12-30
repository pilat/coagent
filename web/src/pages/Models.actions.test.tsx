import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { Autocomplete, Button, Menu, Select, TagsInput } from "@mantine/core";
import { Children, isValidElement, useEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ChangeConfigurationResponseSchema, ConfiguredModelSchema, GetConfigurationResponseSchema, ListProviderModelsResponseSchema, ProviderSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration } from "../lib/client";
import { C } from "../lib/configuration";
import { modelRows } from "../lib/configuredModels";
import { Change } from "../lib/differences";
import { render } from "../test/render";
import { useConnectionTest } from "./ConnectionTest";
import { ModelForm } from "./ModelForm";
import { ModelTable } from "./ModelTable";
import { ProviderCard, ProvidersPage } from "./ProvidersPage";
import { ProviderForm } from "./ProviderForm";
import { KindFields } from "./ProviderFields";
import { RemoveModel } from "./RemoveModel";
import { holdRows } from "../ui/useHeldRows";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn(), useRef: vi.fn(), useEffect: vi.fn() }));
vi.mock("../lib/token", () => ({ getToken: () => "test" }));
vi.mock("../ui/DataTable", async (original) => ({ ...await original<typeof import("../ui/DataTable")>(), showRow: vi.fn() }));

type Node = ReactElement<Record<string, any>>;
const nodes = (node: ReactNode): Node[] => Children.toArray(node).flatMap((child) => isValidElement(child)
  ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);

function hooks<T>(draw: () => T) {
  const state: unknown[] = [];
  const refs: unknown[] = [];
  return () => {
    let index = 0, ref = 0;
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const field = index++;
      if (!(field in state)) state[field] = typeof initial === "function" ? initial() : initial;
      return [state[field], (next: unknown) => { state[field] = typeof next === "function" ? next(state[field]) : next; }] as never;
    });
    vi.mocked(useRef).mockImplementation((initial?: unknown) => {
      const field = ref++;
      refs[field] ??= { current: initial };
      return refs[field] as never;
    });
    return draw();
  };
}

function settings() {
  C.value = create(GetConfigurationResponseSchema, { revision: "opened", saved: {
    defaultModel: "one", models: [{ id: "one", provider: "main" }, { id: "two", provider: "main" }], providers: [{ name: "main", driver: "openai" }],
  } });
  vi.spyOn(configuration, "getConfiguration").mockImplementation(async () => C.value!);
  return vi.spyOn(configuration, "changeConfiguration").mockResolvedValue(create(ChangeConfigurationResponseSchema));
}

afterEach(() => {
  C.value = null;
  C.restart = { state: "no", since: 0, changes: [] };
  vi.restoreAllMocks();
});

it("a default removal sends the chosen default first and stops when it is refused", async () => {
  const send = settings().mockRejectedValue(new ConnectError("catalog refused", Code.FailedPrecondition));
  const closed = vi.fn();
  const draw = hooks(() => RemoveModel({ id: "one", onClose: closed }));
  const picker = nodes(draw()).find((node) => node.type === Select)!;
  picker.props.onChange("two");
  draw().props.onConfirm();
  await vi.waitFor(() => expect(draw().props.busy).toBe(false));
  expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "defaultModel", value: "two" } });
  expect(draw().props.error).toBe("Catalog refused");
  expect(closed).not.toHaveBeenCalled();
});

it("a default removal uses the fresh revision for removal and retries only removal after a refusal", async () => {
  const send = settings();
  send.mockImplementationOnce(async () => {
    C.value!.revision = "new-default";
    C.value!.saved!.defaultModel = "two";
    return create(ChangeConfigurationResponseSchema, { revision: "new-default" });
  }).mockRejectedValueOnce(new ConnectError("remove refused", Code.FailedPrecondition));
  const closed = vi.fn();
  const draw = hooks(() => RemoveModel({ id: "one", onClose: closed }));
  draw().props.onConfirm();
  await vi.waitFor(() => expect(draw().props.error).toBe("Remove refused"));
  expect(send.mock.calls.map(([request]) => request)).toEqual([
    { revision: "opened", change: { case: "defaultModel", value: "two" } },
    { revision: "new-default", change: { case: "removeModel", value: "one" } },
  ]);
  expect(C.value!.saved!.defaultModel).toBe("two");
  draw().props.onConfirm();
  await vi.waitFor(() => expect(closed).toHaveBeenCalledOnce());
  expect(send.mock.calls[2][0]).toEqual({ revision: "new-default", change: { case: "removeModel", value: "one" } });
});

it("a nondefault removal sends only its id and keeps the dialog busy through the fresh read", async () => {
  const send = settings();
  let answer!: (value: typeof C.value) => void;
  vi.mocked(configuration.getConfiguration).mockImplementationOnce(() => new Promise((resolve) => { answer = resolve as typeof answer; }));
  const closed = vi.fn();
  const draw = hooks(() => RemoveModel({ id: "two", onClose: closed }));
  draw().props.onConfirm();
  await vi.waitFor(() => expect(answer).toBeTypeOf("function"));
  expect(draw().props.busy).toBe(true);
  expect(closed).not.toHaveBeenCalled();
  answer(C.value);
  await vi.waitFor(() => expect(closed).toHaveBeenCalledOnce());
  expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "removeModel", value: "two" } });
});

it("a removed provider offers only Keep it and restores it on the server", async () => {
  const send = settings();
  const draw = hooks(() => ProviderCard({ row: { provider: create(ProviderSchema, { name: "gone", driver: "openai", keyInFile: true }), change: Change.REMOVED }, onEdit: vi.fn(), onRemove: vi.fn() }));
  expect(draw().props.actions).toBeNull();
  const buttons = nodes(draw().props.foot).filter((node) => node.type === Button);
  expect(buttons.map((node) => node.props.children)).toEqual(["Keep it"]);
  buttons[0].props.onClick();
  await vi.waitFor(() => expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "restoreProvider", value: "gone" } }));
});

it("a provider removal pins its name and revision and requires acknowledgement for an inline key", async () => {
  const send = settings();
  C.value!.saved!.models = [];
  const page = hooks(ProvidersPage);
  const provider = create(ProviderSchema, { name: "local", driver: "openai", keyInFile: true });
  const cards = nodes(page()).find((node) => node.type === ProviderCard)!;
  cards.props.onRemove();
  const removal = nodes(page()).find((node) => typeof node.type === "function" && node.type.name === "RemoveProvider")!;
  const question = hooks(() => (removal.type as (props: any) => Node)({ ...removal.props, provider }));
  expect(question().props.tick).toBe("Remove the key of local for good");
  expect(render(question().props.children)).toContain("Its key, which is written in config.yaml itself");
  question().props.onConfirm();
  await vi.waitFor(() => expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "removeProvider", value: "local" } }));
});

it("a removed model's only menu act restores its id, and the saved default cannot be made default again", async () => {
  const send = settings();
  const onChange = vi.fn();
  const table = ModelTable({ rows: modelRows(), refused: { key: "", text: "" }, onClear: vi.fn(), onEdit: vi.fn(), onRemove: vi.fn(), onChange, busy: "" });
  const cell = table.props.columns.at(-1).cell;
  const menu = (row: unknown) => { const element = cell(row); return element.type(element.props); };
  expect(nodes(menu(modelRows()[0])).filter((node) => node.type === Menu.Item).map((node) => node.props.children).flat()).not.toContain("Make default");
  const removed = { ...modelRows()[1], change: Change.REMOVED };
  const keep = nodes(menu(removed)).filter((node) => node.type === Menu.Item);
  expect(keep).toHaveLength(1);
  keep[0].props.onClick();
  expect(onChange).toHaveBeenCalledExactlyOnceWith("two", { case: "restoreModel", value: "two" });
  const pageChange = (await import("../lib/configuration")).changeConfiguration;
  await pageChange(onChange.mock.calls[0][1]);
  expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "restoreModel", value: "two" } });
});

it("an already configured model id cannot be saved", () => {
  settings();
  const draw = hooks(() => ModelForm({ onClose: vi.fn() }));
  const id = nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!;
  id.props.onId("one");
  expect(draw().props.ready).toBe(false);
  const field = nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!;
  const drawField = hooks(() => (field.type as (props: any) => Node)(field.props));
  expect(nodes(drawField()).find((node) => node.type === Autocomplete)!.props.error).toBe("This model is added already");
});

it("a card shows the key's name or the inline-key fact and has no field for its value", () => {
  settings();
  const props = { onEdit: vi.fn(), onRemove: vi.fn() };
  for (const key of [{ keySecret: "CHOSEN_NAME" }, { keyInFile: true }]) {
    const draw = hooks(() => ProviderCard({ ...props, row: { provider: create(ProviderSchema, { name: "local", driver: "openai", baseUrl: "https://user:pass@example.com/v1?query=visible", ...key }) } }));
    const view = draw();
    const detail = nodes(view).find((node) => typeof node.type === "function" && node.type.name === "ProviderDetails")!;
    const html = render(detail);
    expect(html).toContain("keySecret" in key ? "CHOSEN_NAME" : "In config.yaml, not shown");
    expect(html).toContain("https://user:pass@example.com/v1?query=visible");
    expect(html).not.toContain("<input");
    expect(JSON.stringify(view.props)).not.toContain("apiKey");
  }
});

it("a connection result is discarded when the shown provider changes, even when it changes back", async () => {
  settings();
  vi.spyOn(configuration, "listProviderModels").mockResolvedValue({ modelIds: ["one"], $typeName: "coagent.v1.ListProviderModelsResponse" });
  let shown = { name: "main", driver: "openai", keySecret: "FIRST" };
  const draw = hooks(() => useConnectionTest(shown));
  await draw().test();
  expect(draw().result?.headline).toContain("1 model");
  shown = { ...shown, keySecret: "SECOND" };
  expect(draw().result).toBeNull();
  const effect = vi.mocked(useEffect).mock.calls.at(-1)![0];
  effect();
  shown = { ...shown, keySecret: "FIRST" };
  expect(draw().result).toBeNull();
});

it("an inline key edit sends no key text or key name until one is selected", async () => {
  const send = settings();
  const provider = create(ProviderSchema, { name: "local", driver: "openai", baseUrl: "https://models.example.com/v1", keyInFile: true });
  const draw = hooks(() => ProviderForm({ provider, onClose: vi.fn() }));
  expect(draw().props.dirty).toBe(false);
  nodes(draw()).find((node) => node.type === KindFields)!.props.onSearch("UNPICKED");
  expect(draw().props.dirty).toBe(true);
  nodes(draw()).find((node) => node.type === KindFields)!.props.onSearch("");
  expect(draw().props.dirty).toBe(false);
  nodes(draw()).find((node) => node.type === KindFields)!.props.edit({ catalog: "chosen" });
  expect(draw().props.ready).toBe(true);
  nodes(draw()).find((node) => node.type === KindFields)!.props.onReplacing(true);
  expect(draw().props.ready).toBe(false);
  nodes(draw()).find((node) => node.type === KindFields)!.props.onReplacing(false);
  expect(draw().props.ready).toBe(true);
  draw().props.onSubmit();
  await vi.waitFor(() => expect(send).toHaveBeenCalledOnce());
  expect(send.mock.calls[0][0]).toEqual({ revision: "opened", change: { case: "putProvider", value: {
    name: "local", driver: "openai", baseUrl: provider.baseUrl, catalog: "chosen", saFile: undefined, keySecret: undefined,
  } } });
  expect(JSON.stringify(send.mock.calls[0][0])).not.toContain("keySecret");
});

it("editing a provider sends its original name including surrounding spaces", async () => {
  const send = settings();
  const provider = create(ProviderSchema, { name: " main ", driver: "anthropic", keySecret: "CHOSEN" });
  const draw = hooks(() => ProviderForm({ provider, onClose: vi.fn() }));
  nodes(draw()).find((node) => node.type === KindFields)!.props.edit({ catalog: "changed" });
  draw().props.onSubmit();
  await vi.waitFor(() => expect(send).toHaveBeenCalledOnce());
  expect(send.mock.calls[0][0].change).toMatchObject({ case: "putProvider", value: { name: " main " } });
});

it("editing a model sends its original id including surrounding spaces", async () => {
  const send = settings();
  const model = create(ConfiguredModelSchema, { id: " spaced ", provider: "main" });
  const draw = hooks(() => ModelForm({ model, onClose: vi.fn() }));
  nodes(draw()).find((node) => node.type === TagsInput)!.props.onChange(["changed"]);
  draw().props.onSubmit();
  await vi.waitFor(() => expect(send).toHaveBeenCalledOnce());
  expect(send.mock.calls[0][0].change).toMatchObject({ case: "putModel", value: { id: " spaced " } });
});

it("a new model id is still trimmed", async () => {
  const send = settings();
  const draw = hooks(() => ModelForm({ onClose: vi.fn() }));
  nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!.props.onId(" new ");
  draw().props.onSubmit();
  await vi.waitFor(() => expect(send).toHaveBeenCalledOnce());
  expect(send.mock.calls[0][0].change).toMatchObject({ case: "putModel", value: { id: "new" } });
});

it("the selected provider key label is not unsaved typing", () => {
  settings();
  const provider = create(ProviderSchema, { name: "main", driver: "openai", keySecret: "CURRENT" });
  const draw = hooks(() => ProviderForm({ provider, onClose: vi.fn() }));
  nodes(draw()).find((node) => node.type === KindFields)!.props.onSearch("CURRENT");
  expect(draw().props.dirty).toBe(false);
});

it.each([false, true])("a kind switch sends only the new defaults or the explicitly picked key: picked %s", async (picked) => {
  const send = settings();
  C.value!.providerKeyNames = ["OPENAI_KEY", "OPENROUTER_KEY"];
  const probe = vi.spyOn(configuration, "listProviderModels").mockResolvedValue(create(ListProviderModelsResponseSchema));
  const draw = hooks(() => ProviderForm({ onClose: vi.fn() }));
  const choose = (driver: string) => {
    const head = nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "NewProviderFields")!;
    const fields = (head.type as (props: any) => Node)(head.props);
    nodes(fields).find((node) => node.type === Select)!.props.onChange(driver);
  };
  choose("openrouter");
  if (picked) nodes(draw()).find((node) => node.type === KindFields)!.props.edit({ keySecret: "OPENROUTER_KEY" });
  nodes(draw()).find((node) => node.type === KindFields)!.props.edit({ catalog: "old-price-source" });
  choose("openai");
  const value = {
    name: "openai", driver: "openai", keySecret: picked ? "OPENROUTER_KEY" : "OPENAI_KEY",
    baseUrl: "https://api.openai.com/v1", saFile: undefined, catalog: "",
  };
  draw().props.footStart.props.onClick();
  await vi.waitFor(() => expect(probe).toHaveBeenCalledExactlyOnceWith({ provider: value }));
  draw().props.onSubmit();
  await vi.waitFor(() => expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "putProvider", value } }));
});

it.each(["id", "provider"])("clears a refused model when its %s changes, including when it changes back", async (field) => {
  const send = settings().mockRejectedValue(new ConnectError("not present in its catalog", Code.FailedPrecondition));
  C.value!.saved!.providers.push(create(ProviderSchema, { name: "other", driver: "openai" }));
  const draw = hooks(() => ModelForm({ provider: "main", onClose: vi.fn() }));
  const id = () => nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!;
  id().props.onId("gpt-55");
  draw().props.onSubmit();
  await vi.waitFor(() => expect(draw().props.busy).toBe(false));
  expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "putModel", value: {
    id: "gpt-55", provider: "main", tags: [], timeoutSeconds: 0,
  } } });
  expect(id().props.refusal).toMatch(/not present in its catalog/i);
  if (field === "id") id().props.onId("gpt-5");
  else nodes(draw()).find((node) => node.type === Select)!.props.onChange("other");
  expect(id().props.refusal).toBe("");
  if (field === "id") id().props.onId("gpt-55");
  else nodes(draw()).find((node) => node.type === Select)!.props.onChange("main");
  expect(id().props.refusal).toBe("");
});

it.each([
  { kind: "stale", code: Code.Aborted },
  { kind: "general", code: Code.Unavailable },
])("keeps a $kind refusal when the model id or provider changes", async ({ code }) => {
  const send = settings().mockRejectedValue(new ConnectError("try again", code));
  C.value!.saved!.providers.push(create(ProviderSchema, { name: "other", driver: "openai" }));
  const draw = hooks(() => ModelForm({ provider: "main", onClose: vi.fn() }));
  const id = () => nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!;
  id().props.onId("gpt-55");
  draw().props.onSubmit();
  await vi.waitFor(() => expect(draw().props.busy).toBe(false));
  expect(send).toHaveBeenCalledExactlyOnceWith({ revision: "opened", change: { case: "putModel", value: {
    id: "gpt-55", provider: "main", tags: [], timeoutSeconds: 0,
  } } });
  const error = draw().props.error;
  expect(error).not.toBe("");
  id().props.onId("gpt-5");
  expect(draw().props.error).toBe(error);
  nodes(draw()).find((node) => node.type === Select)!.props.onChange("other");
  expect(draw().props.error).toBe(error);
});

it("keeps the model-field refusal when the same id is chosen again", async () => {
  settings().mockRejectedValue(new ConnectError("not present in its catalog", Code.FailedPrecondition));
  const draw = hooks(() => ModelForm({ provider: "main", onClose: vi.fn() }));
  const id = () => nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!;
  id().props.onId("gpt-55");
  draw().props.onSubmit();
  await vi.waitFor(() => expect(draw().props.busy).toBe(false));
  const refusal = id().props.refusal;
  expect(refusal).not.toBe("");
  id().props.onId("gpt-55");
  expect(id().props.refusal).toBe(refusal);
  nodes(draw()).find((node) => node.type === Select)!.props.onChange("main");
  expect(id().props.refusal).toBe(refusal);
});

it("holds model positions with fresh facts across default changes, removals and restores", () => {
  settings();
  const rows = modelRows();
  const table = ModelTable({ rows, refused: { key: "", text: "" }, onClear: vi.fn(), onEdit: vi.fn(), onRemove: vi.fn(), onChange: vi.fn(), busy: "" });
  expect(table.props.hold).toBeDefined();
  C.value!.saved!.models.reverse();
  C.value!.saved!.defaultModel = "two";
  const held = holdRows(rows, modelRows(), table.props.rowKey, table.props.hold!.current);
  expect(held.map((row) => row.model.id)).toEqual(["one", "two"]);
  expect(held[1].isDefault).toBe(true);
  C.value!.inUse = C.value!.saved;
  C.value!.saved = create(GetConfigurationResponseSchema, { saved: { models: [rows[1].model] } }).saved;
  expect(table.props.hold!.current(rows[0]).model.id).toBe("one");
});

it("formats model facts with the shared compact token format", () => {
  settings();
  const row = { ...modelRows()[0], known: { contextWindow: 1048576n } };
  const table = ModelTable({ rows: [row] as any, refused: { key: "", text: "" }, onClear: vi.fn(), onEdit: vi.fn(), onRemove: vi.fn(), onChange: vi.fn(), busy: "" });
  const fact = table.props.columns.find((column: { title: string }) => column.title === "Context")!.cell(row as any) as Node;
  expect(fact.props.children).toBe("1M");
});

it("a removed provider has no invitation to add a model", () => {
  settings();
  const draw = hooks(() => ProviderCard({ row: { provider: create(ProviderSchema, { name: "gone", driver: "openai" }), change: Change.REMOVED }, onEdit: vi.fn(), onRemove: vi.fn() }));
  const details = nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ProviderDetails")!;
  expect(render(details)).not.toContain("add a model");
  expect(render(details)).not.toContain("#/models/");
});

it.each([false, true])("a model form explains a missing provider, including a provider removed while open: %s", (afterOpening) => {
  settings();
  const provider = afterOpening ? "main" : "missing";
  const draw = hooks(() => ModelForm({ provider, onClose: vi.fn() }));
  draw();
  if (afterOpening) C.value!.saved!.providers = [];
  const field = nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!;
  field.props.onId("new");
  expect(draw().props.ready).toBe(false);
  const current = nodes(draw()).find((node) => typeof node.type === "function" && node.type.name === "ModelIdField")!;
  const drawField = hooks(() => (current.type as (props: any) => Node)(current.props));
  const input = nodes(drawField()).find((node) => node.type === Autocomplete)!;
  expect(input.props.description).toContain("not in the saved providers");
  expect(input.props.rightSection).toBeNull();
});
