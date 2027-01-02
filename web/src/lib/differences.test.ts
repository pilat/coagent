import { expect, it } from "vitest";
import { Kind, count, named, shortList } from "./differences";

it("names up to three settings and counts the rest", () => {
  expect(shortList(["a", "b", "c"])).toBe("a, b, c");
  expect(shortList(["a", "b", "c", "d", "e"])).toBe("a, b, c and 2 more");
});

it("calls a setting what the operator calls it, also one this page does not know", () => {
  expect(named({ kind: Kind.BOX_SECRET, name: "FORGE" })).toBe("secret FORGE");
  expect(named({ kind: Kind.BOX_SSH_NAME, name: "nas" })).toBe("SSH name nas");
  expect(named({ kind: 99 as Kind, name: "" })).toBe("other settings in config.yaml");
  expect([count(1, "change"), count(2, "change")]).toEqual(["1 change", "2 changes"]);
});
