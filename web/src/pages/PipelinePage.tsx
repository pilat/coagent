import { IconRouteOff } from "@tabler/icons-react";
import { useMemo, useState } from "react";
import { blankPipeline, examplePipeline } from "../lib/pipelineNew";
import { usePipelines } from "../lib/usePipelines";
import { savedPipeline } from "../lib/pipelines";
import { projectName } from "../lib/projects";
import { cameFrom, replaceRoute, type Route } from "../lib/route";
import { S, loadAll } from "../lib/store";
import { PipelineEditor } from "../pipeline/PipelineEditor";
import { Card } from "../ui/Card";
import { Page } from "../ui/Page";
import { Empty, Loading } from "../ui/States";

export function PipelinePage({ workDir, id }: { workDir: string; id: string }) {
  const read = usePipelines([workDir]);
  const [saved] = useState(() => savedPipeline(workDir, id));
  const blank = useMemo(() => blankPipeline(workDir), [workDir]);
  const example = useMemo(() => (id === "example" ? examplePipeline(workDir) : undefined), [workDir, id]);
  const isNew = id === "new" || id === "example";
  const listed = read.pipelines.find((p) => p.workDir === workDir && String(p.id) === id);
  const pipeline = isNew ? blank : read.known(workDir) ? listed : saved;
  const project: Route = { page: "project", workDir, tab: "pipelines" };
  const route = cameFrom(project);
  const backDir = route.page === "project" ? route.workDir : workDir;
  const back = { label: route.page === "pipelines" ? "Pipelines" : projectName(backDir), route };
  const reason = S.error || read.error;
  const failed = reason
    ? {
        what: "the pipelines",
        reason,
        onRetry: () => {
          void loadAll();
          read.retry();
        },
      }
    : null;
  if (pipeline)
    return (
      <PipelineEditor
        pipeline={pipeline}
        images={read.pipelines.map(({ image }) => image)}
        first={example}
        chosen={example ? "Check" : ""}
        back={back}
        failed={failed}
        onRefresh={read.retry}
        onStored={(saved) => {
          if (isNew) replaceRoute({ page: "pipeline", workDir, id: String(saved.id) });
        }}
      />
    );
  return (
    <Page title="Pipeline" back={back} failed={failed}>
      {read.known(workDir) || !reason ? (
        <Card flush>
          {read.known(workDir) ? (
            <Empty icon={IconRouteOff}>There is no such pipeline. It may have been removed.</Empty>
          ) : (
            <Loading />
          )}
        </Card>
      ) : null}
    </Page>
  );
}
