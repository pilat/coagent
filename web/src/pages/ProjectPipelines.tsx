import { IconRoute } from "@tabler/icons-react";
import { useListView } from "../lib/listView";
import { pipelinesOf } from "../lib/pipelines";
import { S } from "../lib/store";
import type { PipelinesRead } from "../lib/usePipelines";
import { Card } from "../ui/Card";
import { Empty, Loading } from "../ui/States";
import { PipelinesTable } from "./PipelinesTable";

/** The stored pipelines of one project. */
export function ProjectPipelines({ workDir, read }: { workDir: string; read: PipelinesRead }) {
  const [view, show] = useListView(`project pipelines ${workDir}`, {
    filter: "all",
    text: "",
    sort: { by: "Pipeline", desc: false },
    page: 1,
  });
  const own = pipelinesOf(workDir, read.pipelines);
  const known = read.known(workDir);
  const failed = S.error || read.error;
  if (
    !known &&
    failed &&
    !own.length
  ) return null;
  return (
    <Card flush title="Pipelines" icon={IconRoute}>
      {own.length ? (
        <PipelinesTable pipelines={own} sort={view.sort} onSort={(sort) => show({ sort })} view={view} />
      ) : null}
      {known && !own.length ? (
        <Empty icon={IconRoute}>
          This project has no pipeline. A pipeline says which AIs and scripts a run carries out, and in which order.
        </Empty>
      ) : null}
      {!known && !failed ? <Loading /> : null}
    </Card>
  );
}
