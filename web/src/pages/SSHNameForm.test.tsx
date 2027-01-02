import { create } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { C, type Refusal } from "../lib/configuration";
import { render } from "../test/render";
import { SSHNameForm } from "./SSHNameForm";

const acted = vi.hoisted(() => ({ refusal: null as Refusal | null }));

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useState: vi.fn(react.useState) };
});
vi.mock("../lib/configuration", async (original) => ({
  ...await original<typeof import("../lib/configuration")>(),
  useConfigurationAct: () => ({ busy: false, refusal: acted.refusal, run: () => {}, clear: () => {} }),
}));
vi.mock("../ui/SidePanel", () => ({
  SAVED_NOTE: "",
  SidePanelForm: ({ ready, error, children }: { ready: boolean; error: string; children: ReactNode }) => (
    <form data-ready={ready} data-error={error}>{children}</form>
  ),
}));

function form(typed: string) {
  vi.mocked(useState).mockImplementationOnce(() => [typed, () => {}] as never);
  return SSHNameForm({ onClose: () => {} });
}

afterEach(() => {
  C.value = null;
  acted.refusal = null;
});

it("does not offer to save a name that is listed already", () => {
  C.value = create(GetConfigurationResponseSchema, { saved: { boxSshNames: ["nas"] } });
  const html = render(form(" nas "));
  expect(html).toContain('data-ready="false"');
  expect(html).toContain("nas is already added.");
  expect(render(form("build"))).toContain('data-ready="true"');
});

it("keeps a refused name beside its field and a stale file above the buttons", () => {
  acted.refusal = { text: "Not a plain name", stale: false };
  const refused = render(form("root@nas"));
  expect(refused).toContain('data-error=""');
  expect(refused).toContain("Not a plain name");
  acted.refusal = { text: "Changed meanwhile", stale: true };
  expect(render(form("nas"))).toContain('data-error="Changed meanwhile"');
});
