import { describe, expect, it } from "vitest";
import { argumentsOf } from "./callArguments";

describe("the arguments of a call", () => {
  it("are named, with strings as they are", () => {
    expect(argumentsOf('{"command":"echo hi\\nthere","timeout":3,"meta":{"ok":true},"files":["a"]}')).toEqual([
      { name: "command", text: "echo hi\nthere" },
      { name: "timeout", text: "3" },
      { name: "meta", text: '{\n  "ok": true\n}' },
      { name: "files", text: '[\n  "a"\n]' },
    ]);
  });

  it("stay as written when they are cut or not an object", () => {
    for (const raw of ['{"command":"cut', '"text"', "null", "[1,2]", "invalid", ""]) expect(argumentsOf(raw)).toBe(raw);
  });
});
