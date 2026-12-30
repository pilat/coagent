import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";
import { ConfigurationBar } from "../ConfigurationBar";
import {
  ConfigurationDifference_Change as Change,
  ConfigurationDifference_Kind as Kind,
  GetConfigurationResponseSchema,
} from "../gen/coagent/v1/coagent_pb";
import { EnvironmentsPage } from "../pages/EnvironmentsPage";
import { SecretsPage } from "../pages/SecretsPage";
import { render } from "../test/render";
import { configuration } from "./client";
import { C, readConfiguration } from "./configuration";
import { S } from "./store";
import { forgetToken, getToken, saveToken } from "./token";

afterEach(() => {
  forgetToken();
  C.value = null;
  C.error = "";
  C.restart = { state: "no", since: 0, changes: [] };
  C.rollbackClosed = false;
  S.loaded = false;
  S.error = null;
  S.projects = [];
  S.roots.clear();
  sessionStorage.clear();
  vi.restoreAllMocks();
});

it.each([false, true])("keeps in-use settings and the correction notice after an invalid dotenv answer: changed config %s", async (changed) => {
  const problem = "the secrets file is not valid (dotenv syntax); correct it on the server";
  const revision = changed ? "changed-file" : "booted-file";
  const wire = create(GetConfigurationResponseSchema, {
    revision,
    problem,
    inUse: {
      newBoxImage: "image:in-use",
      boxSecrets: [{ name: "FORGE", hosts: ["api.example.com", "events.example.com"] }],
    },
    restartPending: changed,
    rolledBack: true,
    refused: [{ kind: Kind.BOX_SECRET, name: "REMOVED", change: Change.REMOVED }],
  });
  // The client supplies Saved from InUse for display; first pin what arrived on the wire.
  expect(wire.saved).toBeUndefined();
  expect(wire.pending).toEqual([]);
  expect(wire.secretNames).toEqual([]);
  const read = vi.spyOn(configuration, "getConfiguration").mockResolvedValue(wire);
  saveToken("present".repeat(4));
  C.error = "Earlier refusal";
  S.loaded = true;
  await readConfiguration();
  expect(read).toHaveBeenCalledExactlyOnceWith({}, { signal: undefined });
  expect(getToken()).toBe("present".repeat(4));
  expect(C.error).toBe("");
  expect(C.value).toMatchObject({
    revision,
    problem,
    restartPending: changed,
    rolledBack: true,
    refused: [{ kind: Kind.BOX_SECRET, name: "REMOVED", change: Change.REMOVED }],
    pending: [],
    secretNames: [],
  });
  expect(C.value?.inUse).toEqual(wire.inUse);
  expect(C.value?.saved).toEqual(wire.inUse);

  const secrets = render(<SecretsPage />);
  expect(secrets).toContain("FORGE");
  expect(secrets).toContain("api.example.com");
  expect(secrets).toContain("events.example.com");
  expect(secrets).not.toContain("Earlier refusal");
  const environments = render(<EnvironmentsPage />);
  expect(environments).toContain("Image for new boxes");
  expect(environments).toContain("image:in-use");
  const bar = render(<ConfigurationBar />);
  expect(bar).toContain(problem);
  expect(bar.includes("Discard changes")).toBe(changed);
  expect(bar).not.toContain("Restart…");
});
