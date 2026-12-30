import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import {
  ConfigurationDifference_Change as Change,
  ConfigurationDifference_Kind as Kind,
  GetConfigurationResponseSchema,
} from "../gen/coagent/v1/coagent_pb";
import { secretRows } from "../lib/boxSecrets";
import { C } from "../lib/configuration";
import { render } from "../test/render";
import { SecretTable } from "./SecretsPage";

const table = () =>
  render(
    <SecretTable
      rows={secretRows()}
      refused={{ key: "", text: "" }}
      onClear={() => {}}
      onEdit={() => {}}
      onRemove={() => {}}
      onKeep={() => {}}
    />,
  );

afterEach(() => {
  C.value = null;
});

it("shows each name with its hosts", () => {
  const settings = { boxSecrets: [{ name: "FORGE", hosts: ["example.com", "api.example.com"] }] };
  C.value = create(GetConfigurationResponseSchema, { saved: settings, inUse: settings });
  const html = table();
  for (const text of ["FORGE", ">example.com<", "api.example.com"]) expect(html).toContain(text);
  expect(html).not.toContain("restart");
});

it("keeps a removed secret in sight while boxes can still use it, and marks what is new", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSecrets: [{ name: "FORGE", hosts: ["new.example.com"] }, { name: "NEW", hosts: ["a.example.com"] }] },
    inUse: { boxSecrets: [{ name: "FORGE", hosts: ["old.example.com"] }, { name: "GONE", hosts: ["b.example.com"] }] },
    pending: [
      { kind: Kind.BOX_SECRET, name: "FORGE", change: Change.CHANGED },
      { kind: Kind.BOX_SECRET, name: "GONE", change: Change.REMOVED },
      { kind: Kind.BOX_SECRET, name: "NEW", change: Change.ADDED },
    ],
  });
  expect(secretRows().map(({ name, hosts }) => [name, hosts.map(({ host, change }) => `${host} ${change ?? "same"}`)])).toEqual([
    ["FORGE", ["new.example.com added", "old.example.com removed"]],
    ["GONE", ["b.example.com same"]],
    ["NEW", ["a.example.com same"]],
  ]);
  const html = table();
  for (const text of ["In use until the restart", "Changed, after the restart", ">After the restart<"]) expect(html).toContain(text);
});
