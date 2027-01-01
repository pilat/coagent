import { create } from "@bufbuild/protobuf";
import { SegmentedControl, TextInput } from "@mantine/core";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProjectSchema } from "../gen/coagent/v1/coagent_pb";
import { discovery, pipelines, sessions } from "../lib/client";
import { P } from "../lib/pipelines";
import { storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { saveToken } from "../lib/token";
import { render } from "../test/render";
import { DataTable } from "../ui/DataTable";
import { Empty } from "../ui/States";
import { usePicker } from "../ui/usePicker";
import { NewRunForm } from "../pipeline/run/NewRun";
import { ProjectPage } from "./ProjectPage";
import { ProjectsPage } from "./ProjectsPage";
import { SessionsCard } from "./SessionsCard";
import { hooks, nodes, type Node } from "./SessionForms.fixture";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useMemo: vi.fn(react.useMemo), useState: vi.fn(react.useState), useRef: vi.fn(react.useRef) };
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

beforeEach(() => {
  S.loaded = true;
  S.error = null;
  S.roots.clear();
  S.projects = [create(ProjectSchema, { name: "shop", workDir: "/work/shop" })];
  S.roots.set("7", { ...storedRoot(7n), project: "shop", projectDir: "/work/shop" });
});

afterEach(() => {
  S.loaded = false;
  S.projects = [];
  S.roots.clear();
});

it("links a project's Sessions to its chat", () => {
  expect(render(<ProjectPage workDir="/work/shop" tab="sessions" />)).toContain('href="#/projects/%2Fwork%2Fshop/chat"');
});

it("a project's row starts in that project without a place picker", () => {
  const draw = hooks(ProjectsPage);
  const table = nodes(draw()).find((node) => node.type === DataTable)!;
  const action = table.props.columns.find((column: { title: string }) => column.title === "Actions");
  action.cell({ project: S.projects[0] }).props.onClick();
  const form = nodes(draw()).find((node) => node.type === NewRunForm)!;
  expect(form.props.workDir).toBe("/work/shop");
});

function picker() {
  const option = { value: "/work/shop", label: "shop · /work/shop" };
  const draw = hooks(() => {
    const { field, value } = usePicker({ label: "Project", data: [option] });
    return <div data-value={value}>{field}</div>;
  });
  const field = () => nodes(draw()).at(-1)!.props;
  return { option, field, value: () => draw().props["data-value"] };
}

it.each(["notes", "no such project"])("does not keep a chosen project while the search shows %s", (search) => {
  const { field, option, value } = picker();
  field().onChange(option.value);
  field().onSearchChange(search);
  expect(value()).toBe("");
  field().onBlur();
  expect(field()).toMatchObject({ value: null, searchValue: "" });
});

it("keeps a picked project through its search callback and redraws", () => {
  const { field, option, value } = picker();
  const previous = field();
  previous.onChange(option.value);
  previous.onSearchChange(option.label);
  expect(value()).toBe(option.value);
  expect(field().value).toBe(option.value);
});

it("does not submit the form on Enter in the Project picker", () => {
  const { field } = picker();
  const preventDefault = vi.fn();
  field().onKeyDown({ key: "Enter", preventDefault });
  expect(preventDefault).toHaveBeenCalledOnce();
});

const projectForm = (page: Node) => nodes(page).find((node) => node.props.place && node.props.onChange)!;
const projectField = (form: Node, field: unknown) =>
  nodes((form.type as (props: Node["props"]) => Node)(form.props)).find((node) => node.type === field)!;

it("a temporary project opens on its chat", async () => {
  const draw = hooks(ProjectsPage);
  draw().props.actions.props.onClick();
  const path = "/work/temporary";
  const make = vi.spyOn(discovery, "createProject").mockResolvedValue({ path } as never);
  const open = vi.spyOn(sessions, "openProjectChat").mockResolvedValue({ sessionId: 7n } as never);
  try {
    const choice = projectField(projectForm(draw()), SegmentedControl);
    expect(choice.props.data.map(({ value }: { value: string }) => value)).toContain("temporary");
    choice.props.onChange("temporary");
    projectForm(draw()).props.onSubmit();
    await vi.waitFor(() => expect(location.hash).toBe("#/projects/%2Fwork%2Ftemporary/chat"));
    expect(make).toHaveBeenCalledExactlyOnceWith({ temporary: true });
    expect(open).toHaveBeenCalledExactlyOnceWith({ workDir: path });
  } finally {
    make.mockRestore();
    open.mockRestore();
  }
});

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
    title: "New project", labels: ["New folder", "Existing folder", "Temporary", "Name"],
    files: false, switch: false,
  });
  expect(render(form)).toContain("Create");
  expect(form.props.place).toEqual({ kind: "name", value: "" });
  expect(projectField(form, TextInput).props["data-autofocus"]).toBe(true);
  return { draw, form };
}

it("the Projects header opens New project without a first session", () => newProject(false));
it("the empty Projects list opens the same New project form", () => newProject(true));

it("keeps a refused New project in its form without opening a chat", async () => {
  const { draw, form } = newProject(false);
  const createProject = vi.spyOn(discovery, "createProject").mockRejectedValue(new Error("Project refused"));
  const openChat = vi.spyOn(sessions, "openProjectChat").mockResolvedValue({ sessionId: 7n } as never);
  try {
    projectField(form, TextInput).props.onChange({ currentTarget: { value: "tool" } });
    const address = location.hash;
    projectForm(draw()).props.onSubmit();
    await vi.waitFor(() => expect(projectForm(draw()).props.error).toContain("Project refused"));
    expect(projectForm(draw()).props.place.value).toBe("tool");
    expect(createProject).toHaveBeenCalledExactlyOnceWith({ name: "tool" });
    expect(openChat).not.toHaveBeenCalled();
    expect(location.hash).toBe(address);
  } finally {
    createProject.mockRestore();
    openChat.mockRestore();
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
    title: "New project", labels: ["New folder", "Existing folder", "Temporary", "Folder"],
    files: false, switch: false,
  });
});

it.each([
  { kind: "name", value: "tool", request: { name: "tool" }, path: "/work/tool" },
  { kind: "folder", value: "/srv/tool", request: { workDir: "/srv/tool" }, path: "/srv/tool" },
])("creates a project from a $kind and opens Chat while the pipeline read is pending", async ({ kind, value, request, path }) => {
  const { draw, form } = newProject(false);
  const createProject = vi.spyOn(discovery, "createProject").mockResolvedValue({ path } as never);
  const openChat = vi.spyOn(sessions, "openProjectChat").mockResolvedValue({ sessionId: 7n } as never);
  const project = create(ProjectSchema, { workDir: path, name: "tool" });
  const listProjects = vi.spyOn(discovery, "listProjects").mockResolvedValue({ projects: [project] } as never);
  const listSessions = vi.spyOn(sessions, "listSessions").mockResolvedValue({ sessions: [] } as never);
  let answer: ((value: never) => void) | undefined;
  const listPipelines = vi.spyOn(pipelines, "listPipelines").mockImplementation(() => new Promise((done) => { answer = done; }));
  const old = { ...P };
  saveToken("present");
  try {
    if (kind === "folder") projectField(form, SegmentedControl).props.onChange(kind);
    projectField(projectForm(draw()), TextInput).props.onChange({ currentTarget: { value } });
    location.hash = "#/projects";
    projectForm(draw()).props.onSubmit();
    await vi.waitFor(() => expect(location.hash).toBe(`#/projects/${encodeURIComponent(path)}/chat`));
    expect(projectForm(draw())).toBeUndefined();
    expect(createProject).toHaveBeenCalledExactlyOnceWith(request);
    expect(openChat).toHaveBeenCalledExactlyOnceWith({ workDir: path });
    expect(listPipelines).toHaveBeenCalledOnce();
    answer?.({ pipelines: [] } as never);
    await vi.waitFor(() => expect(P.workDirs).toEqual([path]));
  } finally {
    answer?.({ pipelines: [] } as never);
    localStorage.clear();
    Object.assign(P, old);
    createProject.mockRestore();
    openChat.mockRestore();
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

it("keeps the created project in its form when Chat is refused and retries without making another folder", async () => {
  const { draw, form } = newProject(false);
  const path = "/work/tool";
  const make = vi.spyOn(discovery, "createProject").mockResolvedValue({ path } as never);
  const open = vi.spyOn(sessions, "openProjectChat").mockRejectedValueOnce(new Error("Chat refused"))
    .mockResolvedValueOnce({ sessionId: 7n } as never);
  const send = vi.spyOn(sessions, "sendInput");
  const store = vi.spyOn(localStorage, "setItem");
  try {
    projectField(form, TextInput).props.onChange({ currentTarget: { value: "tool" } });
    location.hash = "#/projects";
    projectForm(draw()).props.onSubmit();
    await vi.waitFor(() => expect(projectForm(draw()).props.error).toContain("Chat refused"));
    expect(projectForm(draw()).props.place.value).toBe("tool");
    expect(location.hash).toBe("#/projects");
    projectForm(draw()).props.onSubmit();
    await vi.waitFor(() => expect(location.hash).toBe("#/projects/%2Fwork%2Ftool/chat"));
    expect(make).toHaveBeenCalledExactlyOnceWith({ name: "tool" });
    expect(open.mock.calls).toEqual([[{ workDir: path }], [{ workDir: path }]]);
    expect(send).not.toHaveBeenCalled();
    expect(store).not.toHaveBeenCalledWith(expect.stringMatching(/^coagent\.sent\./), expect.any(String));
  } finally {
    make.mockRestore();
    open.mockRestore();
    send.mockRestore();
    store.mockRestore();
  }
});
