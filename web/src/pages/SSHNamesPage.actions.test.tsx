import { create } from "@bufbuild/protobuf";
import { Children, isValidElement, useRef, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ChangeConfigurationResponseSchema, GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration } from "../lib/client";
import { C } from "../lib/configuration";
import { Change, Kind } from "../lib/differences";
import { render } from "../test/render";
import { SSHNameForm } from "./SSHNameForm";
import { SSHNamesPage, SSHNameTable } from "./SSHNamesPage";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(react.useState), useRef: vi.fn(react.useRef) };
});

vi.mock("../ui/DataTable", async (original) => ({
  ...await original<typeof import("../ui/DataTable")>(),
  showRow: vi.fn(),
}));

type Node = ReactElement<Record<string, any>>;

afterEach(() => {
  C.value = null;
  vi.restoreAllMocks();
});

it("sends the trimmed name when the add form is saved", async () => {
  states(0, "  build.example.org  ");
  C.value = create(GetConfigurationResponseSchema, { revision: "opened", saved: {} });
  const change = spyOnChange();
  const onClose = vi.fn();
  SSHNameForm({ onClose }).props.onSubmit();
  await vi.waitFor(() => expect(onClose).toHaveBeenCalledOnce());
  expect(change).toHaveBeenCalledExactlyOnceWith({
    revision: "opened", change: { case: "addBoxSshName", value: "build.example.org" },
  });
});

it("sends the removed name when the operator chooses Keep it", async () => {
  states();
  C.value = create(GetConfigurationResponseSchema, {
    revision: "removed",
    saved: {},
    sshNames: [{ name: "gate", problem: "Bad configuration option" }],
    pending: [{ kind: Kind.BOX_SSH_NAME, name: "gate", change: Change.REMOVED }],
  });
  const change = spyOnChange();
  const table = nodes(SSHNamesPage()).find((node) => node.type === SSHNameTable)!;
  table.props.onKeep("gate");
  await vi.waitFor(() => expect(change).toHaveBeenCalledExactlyOnceWith({
    revision: "removed", change: { case: "addBoxSshName", value: "gate" },
  }));
});

it("sends the name from the removal dialog and explains that boxes do not use it", async () => {
  states(1, "gate");
  C.value = create(GetConfigurationResponseSchema, {
    revision: "listed",
    saved: { boxSshNames: ["gate"] },
    sshNames: [{ name: "gate", problem: "Bad configuration option" }],
  });
  const change = spyOnChange();
  const removal = nodes(SSHNamesPage()).find((node) => typeof node.type === "function" && node.type.name === "RemoveSSHName")!;
  const dialog = (removal.type as (props: Record<string, any>) => Node)(removal.props);
  dialog.props.onConfirm();
  await vi.waitFor(() => expect(change).toHaveBeenCalledExactlyOnceWith({
    revision: "listed", change: { case: "removeBoxSshName", value: "gate" },
  }));
  vi.mocked(useState).mockReset();
  vi.mocked(useRef).mockReset();
  const html = render(dialog.props.children);
  expect(html).toContain("Nothing yet: boxes do not use this name");
  expect(html).not.toContain("Programs in the boxes can no longer use it");
});

function spyOnChange() {
  return vi.spyOn(configuration, "changeConfiguration").mockResolvedValue(create(ChangeConfigurationResponseSchema));
}

function states(changed = -1, value?: unknown) {
  let index = 0;
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const state = index++ === changed ? value : typeof initial === "function" ? initial() : initial;
    return [state, () => {}] as never;
  });
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
}

function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}
