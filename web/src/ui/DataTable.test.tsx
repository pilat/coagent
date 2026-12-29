import { expect, it } from "vitest";
import { render } from "../test/render";
import { DataTable, Pager, sortRows, type Column } from "./DataTable";

it("draws every column of every row under its title", () => {
  const html = render(
    <DataTable
      rows={["shop", "tool"]}
      rowKey={(row) => row}
      columns={[
        { title: "Project", cell: (row) => row },
        { title: "Runs", right: true, cell: (row) => row.length },
      ]}
    />,
  );
  for (const text of [">Project</th>", ">Runs</th>", ">shop</td>", ">tool</td>"]) expect(html).toContain(text);
  expect(html.match(/<td/g)).toHaveLength(4);
  expect(html).not.toMatch(/<a\b[^>]*aria-hidden="true"/);
});

it("gives every cell its own hidden, untabbable link to its row", () => {
  const html = render(
    <DataTable
      rows={["shop", "tool"]}
      rowKey={(row) => row}
      rowHref={(row) => `#/${row}`}
      columns={[
        { title: "Name", cell: (row) => <a href={`#/${row}`}>{row}</a> },
        { title: "Note", cell: () => "plain text" },
      ]}
    />,
  );
  const cells = [...html.matchAll(/<td\b[^>]*>(.*?)<\/td>/g)];
  expect(cells).toHaveLength(4);
  for (const [index, cell] of cells.entries()) {
    const covers = cell[1].match(/<a\b[^>]*aria-hidden="true"[^>]*>/g);
    expect(covers).toHaveLength(1);
    expect(covers![0]).toContain(`href="#/${index < 2 ? "shop" : "tool"}"`);
    expect(covers![0]).toContain('tabindex="-1"');
  }
});

it("says which rows a page shows and stays away when one page holds them all", () => {
  expect(render(<Pager page={2} size={50} total={60} onChange={() => {}} />)).toContain("51–60 of 60");
  expect(render(<Pager page={1} size={50} total={50} onChange={() => {}} />)).not.toContain("of 50");
});

const COLUMNS: Column<{ name: string; runs: number }>[] = [
  { title: "Name", sort: (row) => row.name, cell: (row) => row.name },
  { title: "Runs", sort: (row) => row.runs, cell: (row) => row.runs },
  { title: "Note", cell: () => "" },
];

it("orders rows by a column both ways and keeps equal rows as they came", () => {
  const rows = [{ name: "b", runs: 1 }, { name: "a", runs: 1 }, { name: "c", runs: Infinity }, { name: "d", runs: Infinity }];
  const names = (by: string, desc: boolean) => sortRows(rows, COLUMNS, { by, desc }).map((row) => row.name).join("");
  expect(names("Name", false)).toBe("abcd");
  expect(names("Runs", true)).toBe("cdba");
  expect(names("Runs", false)).toBe("bacd");
  expect(names("Note", true)).toBe("bacd");
});

it("says how it is ordered and makes a button only of a title that can order", () => {
  const html = render(
    <DataTable rows={[{ name: "a", runs: 1 }]} rowKey={(row) => row.name} columns={COLUMNS} sort={{ by: "Runs", desc: true }} onSort={() => {}} />,
  );
  expect(html.match(/<button/g)).toHaveLength(2);
  expect(html.match(/aria-sort="descending"/g)).toHaveLength(1);
  expect(html).toContain(">Note</th>");
});
