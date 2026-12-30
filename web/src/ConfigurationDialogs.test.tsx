import { create } from "@bufbuild/protobuf";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema, RuntimeState } from "./gen/coagent/v1/coagent_pb";
import { C } from "./lib/configuration";
import { storedRoot } from "./lib/runs";
import { S } from "./lib/store";
import { render } from "./test/render";
import { RestartDialog, RollbackNote } from "./ConfigurationDialogs";

vi.mock("./lib/configuration", async (original) => ({
  ...await original<typeof import("./lib/configuration")>(),
  useConfigurationAct: () => ({ busy: false, refusal: null, run: () => {} }),
}));
vi.mock("./ui/ConfirmDialog", async (original) => ({
  ...await original<typeof import("./ui/ConfirmDialog")>(),
  ConfirmDialog: ({ children }: { children: ReactNode }) => <section>{children}</section>,
}));

afterEach(() => {
  C.value = null;
  C.rollbackClosed = false;
  S.roots.clear();
});

it("names five working runs and counts the remaining ones in the restart dialog", () => {
  for (let id = 1n; id <= 7n; id++) {
    const root = { ...storedRoot(id), title: `Working ${id}`, project: "shop", state: RuntimeState.RUNNING };
    S.roots.set(root.key, root);
  }
  C.value = create(GetConfigurationResponseSchema, { pending: [{ kind: 1, change: 2 }] });
  const html = render(<RestartDialog onClose={() => {}} />);
  expect(html.match(/href="#\/runs\/\d+"/g)).toHaveLength(5);
  expect(html).toContain("and 2 more");
  expect(html).toContain("image for new boxes");
  expect(html).toContain("in shop");
});

it("lists the refused changes in the rollback note", () => {
  C.value = create(GetConfigurationResponseSchema, {
    rolledBack: true,
    refused: [{ kind: 1, change: 2 }, { kind: 2, change: 3, name: "FORGE" }],
  });
  const html = render(<RollbackNote />);
  expect(html).toContain("Not applied: image for new boxes, secret FORGE");
  expect(html).toContain("config.yaml.refused");
  expect(html).toContain("no longer in config.yaml");
});
