import { expect, it } from "vitest";
import { tabTitle } from "./tabTitle";

it("puts the runs that need the operator before the page's name", () => {
  expect(tabTitle("Runs · coagent", 0)).toBe("Runs · coagent");
  expect(tabTitle("Runs · coagent", 2)).toBe("(2) Runs · coagent");
});
