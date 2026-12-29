import { Pagination, Table, UnstyledButton } from "@mantine/core";
import { IconArrowDown, IconArrowUp, IconArrowsSort } from "@tabler/icons-react";
import type { ReactNode } from "react";
import type { Sort } from "../lib/listView";
import css from "./ui.module.css";

export type Column<Row> = {
  title: string;
  /** Figures and row actions stand on the right. */
  right?: boolean;
  width?: number | string;
  /** Left out below 1200 px, where the other columns need the room. */
  wide?: boolean;
  sort?: (row: Row) => string | number;
  cell: (row: Row) => ReactNode;
};

type Props<Row> = {
  columns: Column<Row>[];
  rows: Row[];
  rowKey: (row: Row) => string;
  rowHref?: (row: Row) => string;
  sort?: Sort;
  onSort?: (sort: Sort) => void;
  /** A narrower window scrolls the table inside its card. */
  minWidth?: number;
};

function compare(a: string | number, b: string | number): number {
  if (typeof a === "string" && typeof b === "string") return a.localeCompare(b);
  return Number(a > b) - Number(a < b);
}

export function sortRows<Row>(rows: Row[], columns: Column<Row>[], { by, desc }: Sort): Row[] {
  const key = columns.find((column) => column.title === by)?.sort;
  if (!key) return rows;
  return [...rows].sort((a, b) => (desc ? compare(key(b), key(a)) : compare(key(a), key(b))));
}

type HeadProps<Row> = { column: Column<Row>; rows: Row[]; sort: Sort; onSort: (sort: Sort) => void };

function SortHead<Row>({ column, rows, sort, onSort }: HeadProps<Row>) {
  const chosen = sort.by === column.title;
  const order = () => {
    if (chosen) return onSort({ by: column.title, desc: !sort.desc });
    // Names start at A, figures and dates at the largest.
    onSort({ by: column.title, desc: typeof column.sort?.(rows[0]) === "number" });
  };
  let SortIcon = IconArrowsSort;
  if (chosen) SortIcon = sort.desc ? IconArrowDown : IconArrowUp;
  return (
    <UnstyledButton className={css.sort} data-chosen={chosen || undefined} onClick={order}>
      {column.title}
      <SortIcon size={12} stroke={1.8} aria-hidden />
    </UnstyledButton>
  );
}

const ariaSort = (title: string, sort?: Sort) => {
  if (sort?.by !== title) return undefined;
  return sort.desc ? "descending" : "ascending";
};

/** Draws the rows in the order given: the caller sorts them before it takes a page. */
export function DataTable<Row>({ columns, rows, rowKey, rowHref, sort, onSort, minWidth = 600 }: Props<Row>) {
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
                className={column.right ? css.right : undefined}
                aria-sort={ariaSort(column.title, sort)}
              >
                {column.sort && sort && onSort ? (
                  <SortHead column={column} rows={rows} sort={sort} onSort={onSort} />
                ) : (
                  column.title
                )}
              </Table.Th>
            ))}
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {rows.map((row) => (
            <Table.Tr key={rowKey(row)}>
              {columns.map(({ title, right, wide, cell }) => (
                <Table.Td key={title} className={right ? css.right : undefined} visibleFrom={wide ? "lg" : undefined}>
                  {cell(row)}
                  {rowHref ? <a className={css.rowCover} href={rowHref(row)} aria-hidden tabIndex={-1} /> : null}
                </Table.Td>
              ))}
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

type PagerProps = {
  page: number;
  size: number;
  total: number;
  onChange: (page: number) => void;
};

/** The foot of a table's card; a list that fits one page has none. */
export function Pager({ page, size, total, onChange }: PagerProps) {
  if (total <= size) return null;
  return (
    <div className={css.pager}>
      <span>
        {(page - 1) * size + 1}–{Math.min(page * size, total)} of {total}
      </span>
      <Pagination size="xs" total={Math.ceil(total / size)} value={page} onChange={onChange} />
    </div>
  );
}
