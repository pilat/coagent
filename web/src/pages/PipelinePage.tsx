import { toJsonString } from "@bufbuild/protobuf";
import { IconRouteOff } from "@tabler/icons-react";
import { useMemo, useState } from "react";
import { PipelineSchema, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { placed } from "../lib/pipelineLayout";
import { usePipelines } from "../lib/usePipelines";
import { projectName } from "../lib/projects";
import { cameFrom, type Route } from "../lib/route";
import { S, loadAll } from "../lib/store";
import { Canvas } from "../pipeline/Canvas";
import { FactsPanel } from "../pipeline/Facts";
import { Card } from "../ui/Card";
import { Page } from "../ui/Page";
import { Empty, Loading } from "../ui/States";
import { Details } from "../ui/Values";
import css from "./pages.module.css";

function Drawing({ pipeline }: { pipeline: Pipeline }) {
  const [selected, setSelected] = useState("");
  const content = toJsonString(PipelineSchema, pipeline);
  // Equal documents from a poll must keep the nodes and fit options already under the reader.
  const drawn = useMemo(() => placed(pipeline), [content]);
  return (
    <Card flush className={css.drawing}>
      <Canvas pipeline={drawn} selected={selected} onSelect={setSelected} />
      <FactsPanel pipeline={drawn} id={selected} onClose={() => setSelected("")} />
    </Card>
  );
}

export function PipelinePage({ workDir, id }: { workDir: string; id: string }) {
  const read = usePipelines([workDir]);
  const pipeline = read.pipelines.find((p) => p.workDir === workDir && String(p.id) === id);
  const project: Route = { page: "project", workDir, tab: "pipelines" };
  const route = cameFrom(project);
  const backDir = route.page === "project" ? route.workDir : workDir;
  const label = route.page === "pipelines" ? "Pipelines" : projectName(backDir);
  const reason = S.error || read.error;
  const failed = reason ? {
    what: "the pipelines",
    reason,
    onRetry: () => {
      void loadAll();
      read.retry();
    },
  } : null;
  const defaultImage = ["default", C.value?.inUse?.defaultBoxImage].filter(Boolean).join(" · ");
  return (
    <Page
      title={pipeline?.name ?? "Pipeline"}
      back={{ label, route }}
      failed={failed}
      fill={!!pipeline}
      description={pipeline ? <Details rows={[{ name: "Image", value: pipeline.image || defaultImage }]} /> : undefined}
    >
      {pipeline ? <Drawing pipeline={pipeline} /> : null}
      {!pipeline && (read.known(workDir) || !reason) ? (
        <Card flush>
          {read.known(workDir) ? (
            <Empty icon={IconRouteOff}>There is no such pipeline. It may have been removed.</Empty>
          ) : null}
          {!read.known(workDir) && !reason ? <Loading /> : null}
        </Card>
      ) : null}
    </Page>
  );
}
