import { describe, expect, it } from "vitest";
import { marks } from "./Fold";

describe("the marks of a closed step", () => {
  it("are red where a call failed", () => {
    expect(marks([{ id: "1", name: "Read", arg: "a" }, { id: "2", name: "Bash", arg: "b", err: true }, { id: "3", name: "Read", arg: "c" }])).toEqual([false, true, false]);
    const tools = Array.from({ length: 40 }, (_, i) => ({ id: String(i), name: "Read", arg: String(i), err: i === 29 }));
    const all = marks(tools);
    expect(all).toHaveLength(14);
    expect(all.flatMap((failed, i) => failed ? [i] : [])).toEqual([10]);
  });
});
