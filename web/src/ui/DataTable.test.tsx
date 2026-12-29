import { expect, it } from "vitest";
import { render } from "../test/render";
import { DataTable, Pager } from "./DataTable";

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
});

it("says which rows a page shows and stays away when one page holds them all", () => {
  expect(render(<Pager page={2} size={50} total={60} onChange={() => {}} />)).toContain("51–60 of 60");
  expect(render(<Pager page={1} size={50} total={50} onChange={() => {}} />)).not.toContain("of 50");
});
