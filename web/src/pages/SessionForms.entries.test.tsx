import { create } from "@bufbuild/protobuf";
import { SegmentedControl, Select, TextInput } from "@mantine/core";
import { Children, isValidElement, useMemo, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { discovery, pipelines, sessions } from "../lib/client";
import { P } from "../lib/pipelines";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { saveToken } from "../lib/token";
import { usePipelines } from "../lib/usePipelines";
import { render } from "../test/render";
import { DataTable } from "../ui/DataTable";
import { Empty } from "../ui/States";
import { NewSessionButton, NewSessionForm } from "./NewSession";
import { NewRunForm } from "../pipeline/run/NewRun";
import { ProjectPage } from "./ProjectPage";
import { ProjectsPage } from "./ProjectsPage";
import { SessionEnd } from "./SessionEnd";
import { SessionsCard } from "./SessionsCard";
import { SessionsPage } from "./SessionsPage";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useMemo: vi.fn(react.useMemo), useState: vi.fn(react.useState), useRef: () => ({ current: false }) };
});
vi.mock("@mantine/hooks", async (original) => {
  const hooks = await original<typeof import("@mantine/hooks")>();
  const react = await import("react");
  return { ...hooks, useDisclosure: (initial = false) => {
    const [opened, setOpened] = react.useState(initial);
    return [opened, {
      open: () => setOpened(true),
      close: () => setOpened(false),
      toggle: () => setOpened((value) => !value),
    }];
  } };
});
vi.mock("../lib/boxes", async (original) => ({
  ...await original<typeof import("../lib/boxes")>(),
  useBoxes: () => ({ boxes: null, error: "" }),
}));
vi.mock("../lib/sessionRows", async (original) => ({
  ...await original<typeof import("../lib/sessionRows")>(),
  useDetails: () => ({ details: [], ended: [], error: null }),
}));
vi.mock("../lib/usePipelines", () => ({
  usePipelines: vi.fn(() => ({ pipelines: [], known: () => false, ready: false, error: "", retry: vi.fn() })),
}));
vi.mock("../ui/SidePanel", () => ({
  SidePanelForm: ({ title, opened, children, submitLabel }: {
    title: string; opened: boolean; children: ReactNode; submitLabel: string;
  }) => opened ? <section aria-label={title}>{children}<button>{submitLabel}</button></section> : null,
}));
vi.mock("../ui/FormDialog", () => ({
  FormDialog: ({ title, children }: { title: string; children: ReactNode }) =>
    <section aria-label={title}>{children}</section>,
  DialogForm: ({ children, submitLabel }: { children: ReactNode; submitLabel: string }) =>
    <form>{children}<button>{submitLabel}</button></form>,
}));

type Node = ReactElement<Record<string, any>>;
const actualState = vi.mocked(useState).getMockImplementation()!;
const actualMemo = vi.mocked(useMemo).getMockImplementation()!;

function hooks(draw: () => Node) {
  const state: unknown[] = [];
  return () => {
    let index = 0;
    vi.mocked(useMemo).mockImplementation((calculate) => calculate());
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const field = index++;
      if (!(field in state)) state[field] = typeof initial === "function" ? initial() : initial;
      return [state[field], (next: unknown) => {
        state[field] = typeof next === "function" ? next(state[field]) : next;
      }] as never;
    });
    const result = draw();
    vi.mocked(useState).mockImplementation(actualState);
    vi.mocked(useMemo).mockImplementation(actualMemo);
    return result;
  };
}

function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}

const formOf = (page: Node) => nodes(page).find((node) => node.type === NewSessionForm && node.props.opened)!;
const textOf = (html: string) => html.replace(/<[^>]*>/g, "").trim();

function asks(form: Node) {
  const html = render(form);
  return {
    title: html.match(/<section aria-label="([^"]*)"/)?.[1],
    labels: [...html.matchAll(/<label\b[^>]*>([\s\S]*?)<\/label>/g)].map((match) => textOf(match[1])),
    files: html.includes('aria-label="Add files"'),
    switch: html.includes("mantine-Switch-root"),
  };
}

const projectShape = (title: string) => ({
  title, labels: ["Model", "Task"], files: true, switch: false,
});

beforeEach(() => {
  S.loaded = true;
  S.error = null;
  S.roots.clear();
  S.projects = [create(ProjectSchema, { name: "shop", workDir: "/work/shop" })];
  S.roots.set("7", { ...storedRoot(7n), project: "shop", projectDir: "/work/shop" });
});

afterEach(() => {
  vi.mocked(useState).mockImplementation(actualState);
  vi.mocked(useMemo).mockImplementation(actualMemo);
  S.loaded = false;
  S.projects = [];
  S.roots.clear();
});

it("a project's page asks for its session, without asking for the project again", () => {
  const draw = hooks(() => ProjectPage({ workDir: "/work/shop", tab: "sessions" }));
  const action = nodes(draw()).find((node) => node.type === SessionsCard)!.props.actions.props;
  expect(action).toMatchObject({ label: "New session", variant: "default" });
  action.onClick();
  const form = formOf(draw());
  expect(asks(form)).toEqual(projectShape("New session in shop"));
  expect(form.props.place).toEqual({ kind: "project", value: "/work/shop" });
});

it("a project's row starts in that project without a place picker", () => {
  const draw = hooks(ProjectsPage);
  const table = nodes(draw()).find((node) => node.type === DataTable)!;
  const action = table.props.columns.find((column: { title: string }) => column.title === "Actions");
  action.cell({ project: S.projects[0] }).props.onClick();
  const form = nodes(draw()).find((node) => node.type === NewRunForm)!;
  expect(form.props.workDir).toBe("/work/shop");
});

it("an ended session offers a new session in its project without a place picker", () => {
  const root = { ...storedRoot(7n), project: "shop", projectDir: "/work/shop" };
  const button = nodes(SessionEnd({ root, next: 0n })).find((node) => node.type === NewSessionButton)!;
  const draw = hooks(() => NewSessionButton(button.props as Parameters<typeof NewSessionButton>[0]));
  nodes(draw()).find((node) => node.props.label === "New session in shop")!.props.onClick();
  expect(asks(formOf(draw()))).toEqual(projectShape("New session in shop"));
});

it("opens a new session in the unlisted folder of a killed temporary root", () => {
  const root = { ...storedRoot(7n), project: "temporary", projectDir: "/work/temporary" };
  S.roots.delete(root.key);
  const button = nodes(SessionEnd({ root, next: 0n })).find((node) => node.type === NewSessionButton)!;
  const draw = hooks(() => NewSessionButton(button.props as Parameters<typeof NewSessionButton>[0]));
  nodes(draw()).find((node) => node.props.label === "New session in temporary")!.props.onClick();
  const form = formOf(draw());
  expect(form?.props.place).toEqual({ kind: "folder", value: "/work/temporary" });
  expect(asks(form)).toEqual(projectShape("New session in temporary"));
});

it("Sessions asks only for a project and a task, with no preset or mode switch", () => {
  const live = { ...storedRoot(8n), project: "new arrival", projectDir: "/work/new-arrival" };
  S.roots.set(live.key, live);
  const draw = hooks(SessionsPage);
  draw().props.actions.props.onClick();
  const form = formOf(draw());
  expect(asks(form)).toEqual({
    title: "New session", labels: ["Project", "Model", "Task"], files: true, switch: false,
  });
  expect(form.props.place).toEqual({ kind: "project", value: "" });
  const field = nodes(form.props.children).find((node) => node.type === Select)!;
  expect(field.props.value).toBeNull();
  expect(field.props["data-autofocus"]).toBe(true);
  expect(field.props.data).toContainEqual({ value: "/work/new-arrival", label: "new arrival · /work/new-arrival" });
});

it("the temporary choice is distinct from a listed namesake, last, and never preset", () => {
  S.projects.push(create(ProjectSchema, { name: "A temporary project", workDir: "/work/temporary" }));
  const draw = hooks(SessionsPage);
  draw().props.actions.props.onClick();
  const field = nodes(formOf(draw()).props.children).find((node) => node.type === Select);
  expect(field).toBeDefined();
  const choices = field!.props.data;
  expect(choices.map((choice: { label: string }) => choice.label)).toEqual([
    "shop · /work/shop", "A temporary project · /work/temporary", "A temporary project",
  ]);
  expect(new Set(choices.map((choice: { value: string }) => choice.value)).size).toBe(3);
  expect(field!.props.value).toBeNull();
  field!.props.onChange(choices.at(-1).value);
  expect(formOf(draw()).props.place).toEqual({ kind: "temporary", value: "" });
});

it.each(["notes", "no such project"])("forgets a chosen project as soon as the field shows %s", (search) => {
  const draw = hooks(SessionsPage);
  draw().props.actions.props.onClick();
  const field = () => nodes(formOf(draw()).props.children).find((node) => node.type === Select)!;
  field().props.onChange("/work/shop");
  field().props.onSearchChange(search);
  expect(formOf(draw()).props.place).toEqual({ kind: "project", value: "" });
});

it("keeps a freshly picked option through its search callback and later redraws", () => {
  const draw = hooks(SessionsPage);
  draw().props.actions.props.onClick();
  const field = () => nodes(formOf(draw()).props.children).find((node) => node.type === Select)!;
  const previous = field().props;
  previous.onChange("/work/shop", { value: "/work/shop", label: "shop · /work/shop" });
  previous.onSearchChange("shop · /work/shop");
  expect(formOf(draw()).props.place).toEqual({ kind: "project", value: "/work/shop" });
  expect(field().props.value).toBe("/work/shop");
});

it("never submits Enter from the Project field, leaving option navigation to Select", () => {
  const draw = hooks(SessionsPage);
  draw().props.actions.props.onClick();
  const field = nodes(formOf(draw()).props.children).find((node) => node.type === Select)!;
  const preventDefault = vi.fn();
  field.props.onKeyDown?.({ key: "Enter", preventDefault });
  expect(preventDefault).toHaveBeenCalledOnce();
});

it("clears an unmatched field on blur, also after a temporary choice", () => {
  const draw = hooks(SessionsPage);
  draw().props.actions.props.onClick();
  const field = () => nodes(formOf(draw()).props.children).find((node) => node.type === Select)!;
  field().props.onChange(field().props.data.at(-1).value);
  field().props.onSearchChange("unmatched");
  expect(formOf(draw()).props.place).toEqual({ kind: "project", value: "" });
  field().props.onBlur();
  expect(field().props.value).toBeNull();
  expect(field().props.searchValue).toBe("");
});

const projectForm = (page: Node) => nodes(page).find((node) => node.props.place && node.props.onChange)!;
const projectField = (form: Node, field: unknown) =>
  nodes((form.type as (props: Node["props"]) => Node)(form.props)).find((node) => node.type === field)!;

function newProject(fromEmpty: boolean) {
  if (fromEmpty) S.projects = [];
  const draw = hooks(ProjectsPage);
  const page = draw();
  if (fromEmpty) {
    const table = nodes(page).find((node) => node.type === DataTable)!;
    const none = table.props.empty;
    const empty = none.type(none.props) as Node;
    expect(empty.type).toBe(Empty);
    empty.props.action.props.onClick();
  } else page.props.actions.props.onClick();
  const form = projectForm(draw());
  expect(asks(form)).toEqual({
    title: "New project", labels: ["New folder", "Existing folder", "Name"],
    files: false, switch: false,
  });
  expect(render(form)).toContain("Create");
  expect(form.props.place).toEqual({ kind: "name", value: "" });
  expect(projectField(form, TextInput).props["data-autofocus"]).toBe(true);
  return { draw, form };
}

it("the Projects header opens New project without a first session", () => newProject(false));
it("the empty Projects list opens the same New project form", () => newProject(true));

it("keeps a refused New project in its form without creating a session", async () => {
  const { draw, form } = newProject(false);
  const createProject = vi.spyOn(discovery, "createProject").mockRejectedValue(new Error("Project refused"));
  const createSession = vi.spyOn(sessions, "createSession");
  try {
    projectField(form, TextInput).props.onChange({ currentTarget: { value: "tool" } });
    const address = location.hash;
    projectForm(draw()).props.onSubmit();
    await vi.waitFor(() => expect(projectForm(draw()).props.error).toContain("Project refused"));
    expect(projectForm(draw()).props.place.value).toBe("tool");
    expect(createProject).toHaveBeenCalledExactlyOnceWith({ name: "tool" });
    expect(createSession).not.toHaveBeenCalled();
    expect(location.hash).toBe(address);
  } finally {
    createProject.mockRestore();
    createSession.mockRestore();
  }
});

it("New project asks for an existing folder without a first task", () => {
  const { draw, form } = newProject(false);
  projectField(form, SegmentedControl).props.onChange("folder");
  const folder = projectField(projectForm(draw()), TextInput);
  expect(folder.props.label).toBe("Folder");
  folder.props.onChange({ currentTarget: { value: "/work/existing" } });
  const current = projectForm(draw());
  expect(current.props.place).toEqual({ kind: "folder", value: "/work/existing" });
  expect(asks(current)).toEqual({
    title: "New project", labels: ["New folder", "Existing folder", "Folder"],
    files: false, switch: false,
  });
});

it.each([
  { kind: "name", value: "tool", request: { name: "tool" }, path: "/work/tool" },
  { kind: "folder", value: "/srv/tool", request: { workDir: "/srv/tool" }, path: "/srv/tool" },
])("creates an empty project from a $kind and opens Pipelines", async ({ kind, value, request, path }) => {
  const { draw, form } = newProject(false);
  const createProject = vi.spyOn(discovery, "createProject").mockResolvedValue({ path } as never);
  const createSession = vi.spyOn(sessions, "createSession");
  const project = create(ProjectSchema, { workDir: path, name: "tool" });
  const listProjects = vi.spyOn(discovery, "listProjects").mockResolvedValue({ projects: [project] } as never);
  const listSessions = vi.spyOn(sessions, "listSessions").mockResolvedValue({ sessions: [] } as never);
  const listPipelines = vi.spyOn(pipelines, "listPipelines").mockResolvedValue({ pipelines: [] } as never);
  const old = { ...P };
  saveToken("present");
  try {
    if (kind === "folder") projectField(form, SegmentedControl).props.onChange(kind);
    projectField(projectForm(draw()), TextInput).props.onChange({ currentTarget: { value } });
    location.hash = "#/projects";
    projectForm(draw()).props.onSubmit();
    await vi.waitFor(() => expect(location.hash).toBe(`#/projects/${encodeURIComponent(path)}/pipelines`));
    expect(projectForm(draw())).toBeUndefined();
    expect(createProject).toHaveBeenCalledExactlyOnceWith(request);
    expect(createSession).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(P.workDirs).toEqual([path]));
    vi.mocked(usePipelines).mockReturnValueOnce({
      pipelines: P.pipelines, known: (folder) => P.workDirs.includes(folder), ready: true, error: "", retry: vi.fn(),
    });
    expect(render(<ProjectPage workDir={path} tab="pipelines" />)).toContain("Blank pipeline");
  } finally {
    localStorage.clear();
    Object.assign(P, old);
    createProject.mockRestore();
    createSession.mockRestore();
    listProjects.mockRestore();
    listSessions.mockRestore();
    listPipelines.mockRestore();
  }
});

it("an unlisted project opens New project with its folder filled in", () => {
  const draw = hooks(() => ProjectPage({ workDir: "/work/gone", tab: "sessions" }));
  const action = nodes(draw()).find((node) => node.type === SessionsCard)!.props.actions.props;
  expect(action.label).toBe("New project");
  action.onClick();
  const form = projectForm(draw());
  expect(render(form)).toContain('value="/work/gone"');
  expect(form.props.place).toEqual({ kind: "folder", value: "/work/gone" });
  projectField(form, TextInput).props.onChange({
    currentTarget: { value: "/work/corrected" },
  });
  expect(projectForm(draw()).props.place).toEqual({ kind: "folder", value: "/work/corrected" });
  expect(asks(projectForm(draw())).title).toBe("New project");
});
