import { ActionIcon, Anchor, Pagination, Table, Tooltip, UnstyledButton, VisuallyHidden } from "@mantine/core";
import { IconArrowDown, IconArrowUp, IconArrowsSort, IconPlayerPause } from "@tabler/icons-react";
import { Fragment, useRef, type ReactNode } from "react";
import type { Sort } from "../lib/listView";
import css from "./ui.module.css";
import { useHeldRows, type Hold } from "./useHeldRows";

type SortKey = string | number | undefined;

export type Column<Row> = {
  title: string;
  /** Read out but not drawn, over a column of buttons. */
  hideTitle?: boolean;
  /** Figures and row actions stand on the right. */
  right?: boolean;
  width?: number | string;
  className?: string;
  /** Hidden below lg when set. */
  wide?: boolean;
  sort?: (row: Row) => SortKey;
  firstDesc?: boolean;
  cell: (row: Row) => ReactNode;
};

export function RowName({ href, name, title = name }: { href: string; name: string; title?: string }) {
  return (
    <Anchor className={css.opensRow} href={href} title={title} c="var(--ui-text)" fw={500} size="sm" display="block" truncate>
      {name}
    </Anchor>
  );
}

export function RowAction({ label, hint, disabled, onClick, children }: {
  label: string;
  hint: string;
  disabled?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Tooltip label={hint}>
      <ActionIcon size={26} aria-label={label} disabled={disabled} onClick={onClick}>
        {children}
      </ActionIcon>
    </Tooltip>
  );
}

type Props<Row> = {
  columns: Column<Row>[];
  rows: Row[];
  rowKey: (row: Row) => string;
  rowHref?: (row: Row) => string;
  /** A refusal belonging to this row, spanning its columns. */
  rowNote?: (row: Row) => ReactNode;
  sort?: Sort;
  onSort?: (sort: Sort) => void;
  /** For rows that move by themselves: none moves while it is pointed at. */
  hold?: Hold<Row>;
  /** Stands in for a table without rows. */
  empty?: ReactNode;
  /** A narrower window scrolls the table inside its card. */
  minWidth?: number;
};

function compare(a: SortKey, b: SortKey, desc: boolean): number {
  if (a === undefined) return b === undefined ? 0 : 1;
  if (b === undefined) return -1;
  const order = typeof a === "string" && typeof b === "string" ? a.localeCompare(b) : Number(a > b) - Number(a < b);
  return desc ? -order : order;
}

function cellClass({ className, right }: { className?: string; right?: boolean }) {
  return [className, right && css.right].filter(Boolean).join(" ") || undefined;
}

export function sortRows<Row>(rows: Row[], columns: Column<Row>[], { by, desc }: Sort): Row[] {
  const key = columns.find((column) => column.title === by)?.sort;
  if (!key) return rows;
  return [...rows].sort((a, b) => compare(key(a), key(b), desc));
}

type HeadProps<Row> = {
  column: Column<Row>;
  rows: Row[];
  sort: Sort;
  onSort: (sort: Sort) => void;
  /** The rows would stand in another order if they were not held. */
  waits: boolean;
};

const WAITS = "The rows keep their place while you are in the list";

function SortHead<Row>({ column, rows, sort, onSort, waits }: HeadProps<Row>) {
  const chosen = sort.by === column.title;
  const order = () => {
    if (chosen) return onSort({ by: column.title, desc: !sort.desc });
    // Names start at A, figures and dates at the largest.
    onSort({ by: column.title, desc: column.firstDesc ?? typeof column.sort?.(rows[0]) === "number" });
  };
  let SortIcon = IconArrowsSort;
  if (chosen) SortIcon = sort.desc ? IconArrowDown : IconArrowUp;
  if (chosen && waits) SortIcon = IconPlayerPause;
  return (
    <UnstyledButton
      className={css.sort}
      data-chosen={chosen || undefined}
      title={chosen && waits ? WAITS : undefined}
      onClick={order}
    >
      {column.title}
      <SortIcon size={12} stroke={1.8} aria-hidden />
    </UnstyledButton>
  );
}

function HeadTitle({ title, hideTitle }: { title: string; hideTitle?: boolean }) {
  return hideTitle ? <VisuallyHidden>{title}</VisuallyHidden> : title;
}

const ariaSort = (title: string, sort?: Sort) => {
  if (sort?.by !== title) return undefined;
  return sort.desc ? "descending" : "ascending";
};

/** Draws the rows in the order given: the caller sorts them before it takes a page. */
export function DataTable<Row>(props: Props<Row>) {
  const { columns, rows, rowKey, rowHref, rowNote, sort, onSort, hold, empty = null, minWidth = 600 } = props;
  const { body, shown, waits } = useHeldRows(rows, rowKey, hold);
  if (!shown.length) return empty;
  return (
    <Table.ScrollContainer minWidth={minWidth} type="native">
      <Table className={css.table} layout="fixed">
        <Table.Thead>
          <Table.Tr>
            {columns.map((column) => (
              <Table.Th
                key={column.title}
                w={column.width}
                visibleFrom={column.wide ? "lg" : undefined}
                className={cellClass(column)}
                aria-sort={ariaSort(column.title, sort)}
              >
                {column.sort && sort && onSort ? (
                  <SortHead column={column} rows={shown} sort={sort} onSort={onSort} waits={waits} />
                ) : (
                  <HeadTitle {...column} />
                )}
              </Table.Th>
            ))}
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody ref={body}>
          {shown.map((row) => {
            const note = rowNote?.(row);
            return (
              <Fragment key={rowKey(row)}>
                <Table.Tr data-row={rowKey(row)}>
                  {columns.map((column) => (
                    <Table.Td
                      key={column.title}
                      className={cellClass(column)}
                      visibleFrom={column.wide ? "lg" : undefined}
                    >
                      {column.cell(row)}
                      {rowHref ? <a className={css.rowCover} href={rowHref(row)} aria-hidden tabIndex={-1} /> : null}
                    </Table.Td>
                  ))}
                </Table.Tr>
                {note ? (
                  <Table.Tr className={css.rowNote}>
                    <Table.Td colSpan={columns.length}>{note}</Table.Td>
                  </Table.Tr>
                ) : null}
              </Fragment>
            );
          })}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

/** Brings the row of a saved setting into view. */
export function showRow(key: string) {
  requestAnimationFrame(() => {
    document.querySelector(`[data-row="${CSS.escape(key)}"]`)?.scrollIntoView({ block: "nearest" });
  });
}

type PagerProps = {
  page: number;
  size: number;
  total: number;
  onChange: (page: number) => void;
};

/** The foot of a table's card; a list that fits one page has none. */
export function Pager({ page, size, total, onChange }: PagerProps) {
  const foot = useRef<HTMLDivElement>(null);
  if (total <= size) return null;
  const turn = (next: number) => {
    onChange(next);
    foot.current?.closest("section")?.scrollIntoView();
  };
  return (
    <div className={css.pager} ref={foot}>
      <span>
        {(page - 1) * size + 1}–{Math.min(page * size, total)} of {total}
      </span>
      <Pagination size="xs" total={Math.ceil(total / size)} value={page} onChange={turn} />
    </div>
  );
}

type PagedProps<Row> = Props<Row> & {
  sort: Sort;
  page: number;
  size: number;
  onPageChange: (page: number) => void;
};

/** Sorts the loaded rows before taking the requested page. */
export function PagedTable<Row>({ page, size, onPageChange, ...table }: PagedProps<Row>) {
  const { rows, columns, sort } = table;
  const shown = Math.min(page, Math.max(1, Math.ceil(rows.length / size)));
  return (
    <>
      <DataTable {...table} rows={sortRows(rows, columns, sort).slice((shown - 1) * size, shown * size)} />
      <Pager page={shown} size={size} total={rows.length} onChange={onPageChange} />
    </>
  );
}
