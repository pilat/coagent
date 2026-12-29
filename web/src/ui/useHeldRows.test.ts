import { expect, it } from "vitest";
import { holdRows } from "./useHeldRows";

type Row = { id: number; state: string };
const row = (id: number, state = "Working"): Row => ({ id, state });
const hold = (drawn: Row[], rows: Row[]) =>
  holdRows(drawn, rows, ({ id }) => String(id), ({ id }) => row(id, "Idle"));

it("keeps the drawn order with new facts, and new rows wait", () => {
  expect(hold([row(1), row(2)], [row(3), row(2, "Error"), row(1)])).toEqual([row(1), row(2, "Error")]);
});

it("keeps the place of a row that left the list and shows what it is now", () => {
  expect(hold([row(1), row(2)], [row(2)])).toEqual([row(1, "Idle"), row(2)]);
});
