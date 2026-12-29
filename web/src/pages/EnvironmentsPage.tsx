import { IconBox } from "@tabler/icons-react";
import type { ListBoxesResponse } from "../gen/coagent/v1/coagent_pb";
import { projectBoxes, useBoxes, type ProjectBox } from "../lib/boxes";
import { projectList } from "../lib/projects";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { DataTable } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { Empty, Loading } from "../ui/States";
import { MonoValue } from "../ui/Values";
import { BoxFacts } from "./BoxFacts";

export function BoxTable({ boxes }: { boxes: ListBoxesResponse }) {
  const rows = projectBoxes(projectList(), boxes.boxes);
  if (!rows.length) {
    if (S.error) return null;
    return S.loaded ? <Empty icon={IconBox}>No projects and no boxes yet.</Empty> : <Loading />;
  }
  return (
    <DataTable<ProjectBox>
      rows={rows}
      rowKey={(row) => row.workDir}
      columns={[
        { title: "Project", width: "35%", cell: ({ workDir, name }) => <ProjectLink workDir={workDir} name={name} /> },
        { title: "Box", cell: ({ box }) => <BoxFacts box={box} newBoxImage={boxes.newBoxImage} /> },
      ]}
    />
  );
}

export function EnvironmentsPage() {
  const { boxes, error } = useBoxes();
  return (
    <Page
      title="Environments"
      error={error || S.error}
      description={
        <>
          A project's runs work in its box, a Docker container.
          {boxes ? (
            <>
              {" "}
              New boxes are created from <MonoValue>{boxes.newBoxImage}</MonoValue>; an existing box keeps its image.
            </>
          ) : null}
        </>
      }
    >
      {boxes || !error ? <Card flush>{boxes ? <BoxTable boxes={boxes} /> : <Loading />}</Card> : null}
    </Page>
  );
}
