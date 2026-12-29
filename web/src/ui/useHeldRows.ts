import { useRef } from "react";

export type Hold<Row> = {
  /** Another value means the operator changed the list, which is drawn at once. */
  view: unknown;
  /** A drawn row as it is now, although the list no longer has it. */
  current: (row: Row) => Row;
};

/** The drawn rows in their old order, each with its newest facts. */
export function holdRows<Row>(drawn: Row[], rows: Row[], rowKey: (row: Row) => string, current: Hold<Row>["current"]): Row[] {
  const listed = new Map(rows.map((row) => [rowKey(row), row]));
  return drawn.map((row) => listed.get(rowKey(row)) ?? current(row));
}

// Focus stays in the rows after a click and after a dialog closed; it counts while the keyboard is what is used.
let byKeyboard = false;
let pointerHere = false;
window.addEventListener("keydown", () => (byKeyboard = true));
window.addEventListener("pointermove", (event) => {
  byKeyboard = false;
  pointerHere = event.pointerType !== "touch";
});
window.addEventListener("pointerdown", (event) => {
  byKeyboard = false;
  pointerHere = event.pointerType !== "touch";
});
window.addEventListener("pointerout", (event) => {
  if (!event.relatedTarget) pointerHere = false;
});
window.addEventListener("blur", () => {
  byKeyboard = false;
  pointerHere = false;
});

function inUse(body: Element | null): boolean {
  if (!body || document.hidden) return false;
  if ((pointerHere && body.matches(":hover")) || body.querySelector('[aria-expanded="true"]')) return true;
  return byKeyboard && !!body.querySelector(":focus-visible");
}

/** Rechecks the DOM each draw so a vanished menu or a departed pointer cannot leave the order held. */
export function useHeldRows<Row>(rows: Row[], rowKey: (row: Row) => string, hold?: Hold<Row>) {
  const body = useRef<HTMLTableSectionElement>(null);
  const drawn = useRef({ rows, view: hold?.view });
  const held = !!hold && drawn.current.view === hold.view && inUse(body.current);
  const shown = held ? holdRows(drawn.current.rows, rows, rowKey, hold.current) : rows;
  drawn.current = { rows: shown, view: hold?.view };
  const waits = held && (shown.length !== rows.length || shown.some((row, i) => rowKey(row) !== rowKey(rows[i])));
  return { body, shown, waits };
}
