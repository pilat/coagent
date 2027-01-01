import { IconRoute } from "@tabler/icons-react";
import { useListView } from "../lib/listView";
import { pipelinesOf } from "../lib/pipelines";
import { S } from "../lib/store";
import type { PipelinesRead } from "../lib/usePipelines";
import { Card } from "../ui/Card";
import { Loading } from "../ui/States";
import { PipelinesTable } from "./PipelinesTable";
import { FirstPipeline } from "./FirstPipeline";
import { NewPipelineButton } from "./NewPipeline";

type Props = {
  workDir: string;
  read: PipelinesRead;
};

/** The stored pipelines of one project. */
export function ProjectPipelines({ workDir, read }: Props) {
  const [view, show] = useListView(`project pipelines ${workDir}`, {
    filter: "all",
    text: "",
    sort: { by: "Pipeline", desc: false },
    page: 1,
  });
  const own = pipelinesOf(workDir, read.pipelines);
  const known = read.known(workDir);
  const failed = S.error || read.error;
  if (!known && failed && !own.length) return null;
  if (known && !own.length) return <FirstPipeline workDir={workDir} />;
  return (
    <Card flush title="Pipelines" icon={IconRoute} actions={<NewPipelineButton workDir={workDir} />}>
      {own.length ? (
        <PipelinesTable
          pipelines={own}
          sort={view.sort}
          onSort={(sort) => show({ sort })}
          view={view}
          onRefresh={read.retry}
        />
      ) : null}
      {!known && !failed ? <Loading /> : null}
    </Card>
  );
}
