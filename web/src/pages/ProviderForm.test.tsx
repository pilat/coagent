import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { GetConfigurationResponseSchema, ProviderSchema } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { draftOf } from "../lib/providers";
import { failureOf, successOf } from "./ConnectionTest";
import { refusedModel } from "./ModelForm";
import { withKind } from "./ProviderForm";
import { removalOf } from "./ProvidersPage";
import { removalText } from "./RemoveModel";

afterEach(() => {
  C.value = null;
});

it("fills a new provider from its kind and keeps what was typed", () => {
  C.value = create(GetConfigurationResponseSchema, {
    saved: { providers: [{ name: "openrouter", driver: "openrouter", keySecret: "OPENROUTER_KEY" }] },
    providerKeyNames: ["OPENROUTER_KEY", "OTHER"],
  });
  const picked = withKind(draftOf(), "openrouter");
  expect(picked).toMatchObject({ name: "openrouter-2", keySecret: "", baseUrl: "https://openrouter.ai/api/v1" });
  expect(withKind(picked, "openai")).toMatchObject({ name: "openai", baseUrl: "https://api.openai.com/v1" });
  const typed = { ...picked, name: "mine", baseUrl: "https://models.example.com/v1" };
  expect(withKind(typed, "openai", typed)).toMatchObject({ name: "mine", baseUrl: "https://models.example.com/v1" });
});

it("replaces automatic choices on a kind change and clears the old price source", () => {
  C.value = create(GetConfigurationResponseSchema, { providerKeyNames: ["OPENROUTER_KEY", "OPENAI_KEY"] });
  const router = withKind(draftOf(), "openrouter");
  expect(router.keySecret).toBe("OPENROUTER_KEY");
  expect(withKind({ ...router, catalog: "typed" }, "openai")).toMatchObject({ keySecret: "OPENAI_KEY", catalog: "" });
});

it("keeps explicit choices even when they equal the automatic choices", () => {
  C.value = create(GetConfigurationResponseSchema, { providerKeyNames: ["OPENROUTER_KEY", "OPENAI_KEY"] });
  const router = withKind(draftOf(), "openrouter");
  expect(withKind(router, "openai", router)).toMatchObject({ name: router.name, baseUrl: router.baseUrl, keySecret: router.keySecret });
});

it("splits a failed test into what happened and what to do", () => {
  expect(failureOf("the key was refused (401 Unauthorized); check its value, or pick another name")).toEqual({
    ok: false,
    headline: "The key was refused (401 Unauthorized).",
    step: "Check its value, or pick another name.",
  });
  expect(successOf("google-sa", 0, new Date()).headline).toContain("Google accepts the service account");
});

it("says in the client's words that a catalog does not know a model, and leaves another refusal alone", () => {
  expect(refusedModel("gpt-55", "router", "failed:\n  - gpt-55: not present in its catalog")).toBe(
    "gpt-55 is not in the catalog of router. Pick a model from the list.",
  );
  expect(refusedModel("gpt-55", "router", "One change at a time")).toBe("One change at a time");
});

it.each([
  [0, "No live session uses it."],
  [1, "1 live session uses it. After the restart it goes on with the default model, Haiku."],
  [3, "3 live sessions use it. After the restart they go on with the default model, Haiku."],
])("says what %i sessions do without the model", (sessions, text) => {
  expect(removalText(sessions, "Haiku")).toBe(text);
});

it("promises that a key stays only when the secrets file has it", () => {
  const named = removalOf(create(ProviderSchema, { name: "main", keySecret: "MAIN_KEY" }));
  expect(named.stays.join()).toContain("MAIN_KEY");
  expect(named.tick).toBeUndefined();
  const literal = removalOf(create(ProviderSchema, { name: "local", keyInFile: true }));
  expect(literal.stays).toEqual([]);
  expect(literal.lost.join()).toContain("Its key");
  expect(literal.tick).toContain("for good");
  expect(removalOf(create(ProviderSchema, { name: "vertex", saFile: "/etc/account.json" })).stays.join()).not.toContain("key");
});
