import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { ProviderSchema } from "../gen/coagent/v1/coagent_pb";
import { changeOf, complete, draftOf } from "./providers";

const local = create(ProviderSchema, { name: "local", driver: "openai", baseUrl: "http://models.example.com/v1", keyInFile: true });

it("leaves a hidden key out of the change until another name is picked", () => {
  const draft = draftOf(local);
  expect(complete(draft, local.keyInFile)).toBe(true);
  expect(changeOf(draft, local.keyInFile).keySecret).toBeUndefined();
  expect(changeOf({ ...draft, keySecret: "OTHER" }, local.keyInFile).keySecret).toBe("OTHER");
});

it("omits the price source when the kind does not show it", () => {
  expect(changeOf({ ...draftOf(), driver: "openrouter", catalog: "old" }, false).catalog).toBeUndefined();
});

it("needs the fields of the kind and leaves unrelated fields out of the change", () => {
  const draft = { ...draftOf(), name: " vertex ", driver: "google-sa", keySecret: "LEFT_OVER", baseUrl: "https://models.example.com" };
  expect(complete(draft, false)).toBe(false);
  expect(changeOf({ ...draft, saFile: "/etc/account.json" }, false)).toMatchObject({ name: "vertex", keySecret: undefined, saFile: "/etc/account.json" });
  expect(changeOf({ ...draft, driver: "anthropic", saFile: "/etc/account.json" }, false)).toMatchObject({ keySecret: "LEFT_OVER", baseUrl: undefined, saFile: undefined });
});
