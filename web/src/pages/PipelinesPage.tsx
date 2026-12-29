import { IconRoute } from "@tabler/icons-react";
import type { Project } from "../gen/coagent/v1/coagent_pb";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { DataTable } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { Empty, Loading } from "../ui/States";
import { BlockList } from "./BlockList";

function PipelineTable() {
  if (!S.projects.length) return <Empty icon={IconRoute}>No pipelines to show.</Empty>;
  return (
    <DataTable<Project>
      rows={S.projects}
      rowKey={(project) => project.workDir}
      columns={[
        { title: "Project", width: "35%", cell: ({ workDir, name }) => <ProjectLink workDir={workDir} name={name} /> },
        { title: "Blocks", cell: ({ pipeline }) => <BlockList pipeline={pipeline} /> },
      ]}
    />
  );
}

export function PipelinesPage() {
  const known = S.projects.length > 0 || (S.loaded && !S.error);
  return (
    <Page
      title="Pipelines"
      error={S.error}
      description="What a run of each project does. For now every project has the same pipeline, and it cannot be changed."
    >
      {known || !S.error ? <Card flush>{known ? <PipelineTable /> : <Loading />}</Card> : null}
    </Page>
  );
}
