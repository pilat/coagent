import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import {
  ConfigurationDifference_Change as Change,
  ConfigurationDifference_Kind as Kind,
  GetConfigurationResponseSchema,
} from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { checkCommand, sshNameRows } from "../lib/sshNames";
import { render } from "../test/render";
import { SSHNamesPage, SSHNameTable } from "./SSHNamesPage";

const table = () =>
  render(
    <SSHNameTable rows={sshNameRows()} refused={{ key: "", text: "" }} onClear={() => {}} onRemove={() => {}} onKeep={() => {}} />,
  );

afterEach(() => {
  C.value = null;
});

it("shows the account of a name and why another cannot be used", () => {
  const settings = { boxSshNames: ["gate", "nas"] };
  C.value = create(GetConfigurationResponseSchema, {
    saved: settings,
    inUse: settings,
    sshNames: [{ name: "gate", problem: "line 3: Bad configuration option" }, { name: "nas", user: "deploy", port: "2222" }],
  });
  const html = table();
  for (const text of ["nas", "deploy", "on port", "2222", "Not usable in boxes", "line 3: Bad configuration option"]) {
    expect(html).toContain(text);
  }
  expect(html).not.toContain("the restart");
});

it("keeps a removed name in sight while boxes can use it, and says what is not known of a new one", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSshNames: ["build", "nas"] },
    inUse: { boxSshNames: ["gate", "nas"] },
    sshNames: [{ name: "gate", user: "ops", port: "22" }, { name: "nas", user: "deploy", port: "2222" }],
    pending: [
      { kind: Kind.BOX_SSH_NAME, name: "build", change: Change.ADDED },
      { kind: Kind.BOX_SSH_NAME, name: "gate", change: Change.REMOVED },
    ],
  });
  expect(sshNameRows().map(({ name, change, learnt }) => [name, change, learnt?.user])).toEqual([
    ["build", Change.ADDED, undefined],
    ["gate", Change.REMOVED, "ops"],
    ["nas", undefined, "deploy"],
  ]);
  const html = table();
  for (const text of [">After the restart<", "In use until the restart", "Known after the restart"]) expect(html).toContain(text);
});

it("shows a name the server still uses without a booted copy", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { boxSshNames: ["build"] },
    sshNames: [{ name: "nas", user: "deploy", port: "2222" }],
  });
  expect(sshNameRows().map(({ name, learnt }) => [name, learnt?.user])).toContainEqual(["nas", "deploy"]);
});

it("keeps the problem visible for a removed name without claiming it is in use", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: {},
    sshNames: [{ name: "gate", problem: "line 3: Bad configuration option" }],
    pending: [{ kind: Kind.BOX_SSH_NAME, name: "gate", change: Change.REMOVED }],
  });
  const html = table();
  expect(html).toMatch(/<span[^>]*class="[^"]*gone[^"]*"[^>]*>gate<\/span>/);
  expect(html).toContain("Not usable in boxes");
  expect(html).toContain("line 3: Bad configuration option");
  expect(html).toContain("Removed after the restart");
  expect(html).not.toContain("In use until the restart");
  expect(html).not.toContain("Correct this on the server");
});

it("offers the first name on an empty page, without the check of names", () => {
  C.value = create(GetConfigurationResponseSchema, { saved: {}, inUse: {} });
  const html = render(<SSHNamesPage />);
  expect(html).toContain("No SSH names yet");
  expect(html.match(/Add SSH name/g)).toHaveLength(1);
  expect(html).not.toContain("StrictHostKeyChecking");
});

it("puts only a name into the command to copy", () => {
  expect(checkCommand("nas")).toMatch(/ -o StrictHostKeyChecking=yes -o ControlPath=none nas true$/);
  for (const text of ["", "-v", "nas; reboot", "root@nas"]) expect(checkCommand(text)).toMatch(/ NAME true$/);
});
