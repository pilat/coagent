import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { GetConfigurationResponseSchema } from "./gen/coagent/v1/coagent_pb";
import { C } from "./lib/configuration";
import { render } from "./test/render";
import { ConfigurationBar } from "./ConfigurationBar";

afterEach(() => {
  C.value = null;
  C.restart = { state: "no", since: 0, changes: [] };
});

it("draws no configuration bar when nothing waits", () => {
  C.value = create(GetConfigurationResponseSchema);
  expect(ConfigurationBar()).toBeNull();
});

it("offers no Discard without a known configuration in use", () => {
  C.value = create(GetConfigurationResponseSchema, { restartPending: true });
  const html = render(<ConfigurationBar />);
  expect(html).toContain("Restart…");
  expect(html).not.toContain("Discard changes");
});

it("offers Discard and no Restart when a file is not valid", () => {
  C.value = create(GetConfigurationResponseSchema, { restartPending: true, problem: "Not valid", inUse: {} });
  const html = render(<ConfigurationBar />);
  expect(html).toContain("Not valid");
  expect(html).toContain("Discard changes");
  expect(html).not.toContain("Restart…");
});

it("offers nothing to discard when only the secrets file is invalid", () => {
  C.value = create(GetConfigurationResponseSchema, { problem: "Check the secrets file", inUse: {} });
  const html = render(<ConfigurationBar />);
  expect(html).toContain("Check the secrets file");
  expect(html).not.toContain("Discard changes");
  expect(html).not.toContain("Restart…");
});
