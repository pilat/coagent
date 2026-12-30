import { create } from "@bufbuild/protobuf";
import { Children, isValidElement, useRef, useState, type ReactElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ChangeConfigurationResponseSchema, GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration } from "../lib/client";
import { C } from "../lib/configuration";
import { render } from "../test/render";
import { SecretsPage, SecretTable } from "./SecretsPage";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn(), useRef: vi.fn() }));

type Node = ReactElement<Record<string, any>>;

afterEach(() => {
  C.value = null;
  vi.restoreAllMocks();
});

it("keeps a removed secret with precisely its hosts in use", async () => {
  states();
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [] }, inUse: { boxSecrets: [{ name: "FORGE", hosts: ["used.example.com", "other.example.com"] }] },
    pending: [{ kind: 2, name: "FORGE", change: 3 }],
  });
  const change = vi.spyOn(configuration, "changeConfiguration").mockResolvedValue(create(ChangeConfigurationResponseSchema));
  const table = nodes(SecretsPage()).find((node) => node.type === SecretTable)!;
  table.props.onKeep("FORGE");
  await vi.waitFor(() => expect(change).toHaveBeenCalledExactlyOnceWith({
    revision: "", change: { case: "putBoxSecret", value: { name: "FORGE", hosts: ["used.example.com", "other.example.com"] } },
  }));
});

it("does not claim boxes use a secret added since the last start", () => {
  states(1, "ADDED");
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [{ name: "ADDED", hosts: ["new.example.com"] }] }, inUse: {},
    pending: [{ kind: 2, name: "ADDED", change: 1 }],
  });
  const removal = nodes(SecretsPage()).find((node) => typeof node.type === "function" && node.type.name === "RemoveSecret")!;
  const question = (removal.type as (props: Record<string, any>) => Node)(removal.props);
  states();
  const html = render(question.props.children);
  expect(html).not.toContain("Boxes can use it until the restart");
  expect(html).toContain("not in use");
});

function states(changed = -1, value?: unknown) {
  let index = 0;
  vi.mocked(useState).mockImplementation((initial?: unknown) => [index++ === changed ? value : typeof initial === "function" ? initial() : initial, () => {}] as never);
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
}

function nodes(node: ReactNode): Node[] {
  return Children.toArray(node).flatMap((child) => isValidElement(child)
    ? [child as Node, ...nodes((child.props as { children?: ReactNode }).children)] : []);
}
