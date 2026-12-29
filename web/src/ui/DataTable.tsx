import { Pagination, Table } from "@mantine/core";
import type { ReactNode } from "react";
import css from "./ui.module.css";

export type Column<Row> = {
  title: string;
  /** Figures and row actions stand on the right. */
  right?: boolean;
  width?: number | string;
  cell: (row: Row) => ReactNode;
};

type Props<Row> = {
  columns: Column<Row>[];
  rows: Row[];
  rowKey: (row: Row) => string;
  /** A narrower window scrolls the table inside its card. */
  minWidth?: number;
};

export function DataTable<Row>({ columns, rows, rowKey, minWidth = 600 }: Props<Row>) {
  return (
    <Table.ScrollContainer minWidth={minWidth} type="native">
      <Table className={css.table}>
        <Table.Thead>
          <Table.Tr>
            {columns.map(({ title, right, width }) => (
              <Table.Th key={title} w={width} className={right ? css.right : undefined}>
                {title}
              </Table.Th>
            ))}
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {rows.map((row) => (
            <Table.Tr key={rowKey(row)}>
              {columns.map(({ title, right, cell }) => (
                <Table.Td key={title} className={right ? css.right : undefined}>
                  {cell(row)}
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
