import { create } from "@bufbuild/protobuf";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { GetConfigurationResponseSchema, RuntimeState } from "./gen/coagent/v1/coagent_pb";
import { C } from "./lib/configuration";
import { storedRoot } from "./lib/sessionRows";
import { S } from "./lib/store";
import { render } from "./test/render";
import { secondRound } from "./test/run";
import { useWorkingRuns } from "./lib/workingRuns";
import { RestartDialog, RollbackNote } from "./ConfigurationDialogs";

vi.mock("./lib/configuration", async (original) => ({
  ...await original<typeof import("./lib/configuration")>(),
  useConfigurationAct: () => ({ busy: false, refusal: null, run: () => {} }),
}));
vi.mock("./ui/ConfirmDialog", async (original) => ({
  ...await original<typeof import("./ui/ConfirmDialog")>(),
  ConfirmDialog: ({ children }: { children: ReactNode }) => <section>{children}</section>,
}));
const ready = { runs: [], images: new Map<string, string>(), error: "", pending: false, retry: vi.fn() };
vi.mock("./lib/workingRuns", async (original) => ({
  ...await original<typeof import("./lib/workingRuns")>(),
  useWorkingRuns: vi.fn(() => ready),
}));

it("a restart dialog with a running command block names it", () => {
  vi.mocked(useWorkingRuns).mockReturnValueOnce({ ...ready, runs: [secondRound().run!] });
  const html = render(<RestartDialog onClose={() => {}} />);
  expect(html).toContain("The script of Lint (run #12) is stopped and its block fails.");
  expect(html).toContain(">Runs<");
  expect(html).toContain('href="#/runs/12"');
});

afterEach(() => {
  C.value = null;
  C.rollbackClosed = false;
  S.roots.clear();
});

it("names five working sessions and counts the remaining ones in the restart dialog", () => {
  for (let id = 1n; id <= 7n; id++) {
    const root = { ...storedRoot(id), title: `Working ${id}`, project: "shop", state: RuntimeState.RUNNING };
    S.roots.set(root.key, root);
  }
  C.value = create(GetConfigurationResponseSchema, { pending: [{ kind: 1, change: 2 }] });
  const html = render(<RestartDialog onClose={() => {}} />);
  expect(html.match(/href="#\/sessions\/\d+"/g)).toHaveLength(5);
  expect(html).toContain("and 2 more");
  expect(html).toContain("default image");
  expect(html).toContain("in shop");
  expect(html).toMatch(/AI sessions.*?<\/ul><[^>]+>They go on by themselves\./);
});

it("says when nothing is working and names what stops on restart", () => {
  const html = render(<RestartDialog onClose={() => {}} />);
  expect(html).toContain("Nothing is working.");
  expect(html).toContain("Commands and background processes in the boxes stop.");
});

it("lists the refused changes in the rollback note", () => {
  C.value = create(GetConfigurationResponseSchema, {
    rolledBack: true,
    refused: [{ kind: 1, change: 2 }, { kind: 2, change: 3, name: "FORGE" }],
  });
  const html = render(<RollbackNote />);
  expect(html).toContain("Not applied: default image, secret FORGE");
  expect(html).toContain("config.yaml.refused");
  expect(html).toContain("no longer in config.yaml");
});
