import { expect, it } from "vitest";
import { SearchInput } from "./SearchInput";

it("enables pointer events on the input section holding Clear", () => {
  const input = SearchInput({ label: "Search", placeholder: "Search", value: "shop", onChange: () => {} });
  expect(input.props.rightSectionPointerEvents).toBe("all");
});
