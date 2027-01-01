import { IconRoute } from "@tabler/icons-react";
import { useListView } from "../lib/listView";
import { pipelinesOf } from "../lib/pipelines";
import { S } from "../lib/store";
import type { PipelinesRead } from "../lib/usePipelines";
import { Card } from "../ui/Card";
import { StateFilter } from "../ui/StateFilter";
import { Empty, Loading } from "../ui/States";
import { PipelinesTable } from "./PipelinesTable";
import { FirstPipeline } from "../pipeline/FirstPipeline";
import { NewPipelineButton } from "./NewPipeline";

type Props = {
  workDir: string;
  read: PipelinesRead;
};

/** The stored pipelines of one project. */
export function ProjectPipelines({ workDir, read }: Props) {
  const [view, show] = useListView<"all" | "scheduled">(`project pipelines ${workDir}`, {
    filter: "all",
    text: "",
    sort: { by: "Pipeline", desc: false },
    page: 1,
  });
  const own = pipelinesOf(workDir, read.pipelines);
  const known = read.known(workDir);
  const failed = S.error || read.error;
  const scheduled = own.filter(({ schedules }) => schedules.some(({ paused }) => !paused));
  const rows = view.filter === "scheduled" ? scheduled : own;
  if (!known && failed && !own.length) return null;
  if (known && !own.length) return <FirstPipeline workDir={workDir} />;
  return (
    <Card
      flush
      title="Pipelines"
      icon={IconRoute}
      actions={<NewPipelineButton workDir={workDir} />}
      toolbar={known ? (
        <StateFilter
          options={[
            { value: "all", label: "All", count: own.length },
            { value: "scheduled", label: "Scheduled", count: scheduled.length },
          ]}
          value={view.filter}
          onChange={(filter) => show({ filter })}
        />
      ) : null}
    >
      <PipelinesTable
        pipelines={rows}
        sort={view.sort}
        onSort={(sort) => show({ sort })}
        view={view}
        listed={own}
        onRefresh={read.retry}
      />
      {known && !rows.length ? <Empty icon={IconRoute}>No pipeline in this project starts by a schedule.</Empty> : null}
      {!known && !failed ? <Loading /> : null}
    </Card>
  );
}
