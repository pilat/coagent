import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SlashCommandSchema } from "../gen/coagent/v1/coagent_pb";
import { suggest } from "./commands";

const command = (text: string) => create(SlashCommandSchema, { text });
const list = { commands: ["/clear", "/status", "/compact"].map(command), skills: [command("/skill clean")] };
const texts = (value: string) => {
  const got = suggest(list, value);
  return got && [...got.commands, ...got.skills].map((c) => c.text);
};

it("suggests commands whose start fits before those that only contain the text", () => {
  expect(texts("/c")).toEqual(["/clear", "/compact", "/skill clean"]);
  expect(texts("/STAT")).toEqual(["/status"]);
});

it("suggests only skills after /skill, and nothing for ordinary text", () => {
  expect(texts("/skill cl")).toEqual(["/skill clean"]);
  for (const value of ["hello", "/clear now", "/clear\n", "/zzz"]) expect(texts(value)).toBeNull();
});
