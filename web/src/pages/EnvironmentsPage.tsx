import { Button, Group } from "@mantine/core";
import { IconBox } from "@tabler/icons-react";
import { useState } from "react";
import { boxWork } from "../lib/boxWork";
import { boxKey, boxMatches, projectBoxes, useBoxes, type BoxFilter, type BoxesRead, type ProjectBox } from "../lib/boxes";
import { C, restarting, retryConfiguration } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { hrefOf } from "../lib/route";
import { projectList } from "../lib/projects";
import { S, loadAll } from "../lib/store";
import { usePipelines, type PipelinesRead } from "../lib/usePipelines";
import { Card } from "../ui/Card";
import { DataTable } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { ProjectLink } from "../ui/ProjectLink";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { Empty, Loading, ReadError } from "../ui/States";
import css from "../ui/ui.module.css";
import { BoxActions, type AskedBox } from "./BoxActions";
import { BoxDialog } from "./BoxDialog";
import { BoxId, BoxImage, BoxRefusal, BoxState } from "./BoxFacts";
import { BoxImageCard, ImageForm } from "./BoxImageCard";
import { BoxReadNote } from "./BoxReadNote";
import { BoxUse } from "./BoxUse";

const FILTERS: { value: BoxFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "running", label: "Running" },
  { value: "old", label: "Old image" },
  { value: "none", label: "No box" },
];

type TableProps = { read: BoxesRead; rows: ProjectBox[]; view?: string; onAsk: (asked: AskedBox) => void };

function BoxTable({ read: { boxes, error }, rows, view, onAsk, pipelines }: TableProps & { pipelines: PipelinesRead }) {
  const image = boxes?.defaultBoxImage ?? "";
  const stale = !!error || restarting();
  const current = (row: ProjectBox) => {
    const box = boxes?.boxes.find((box) => box.workDir === row.workDir && box.forImage === row.image);
    return { ...row, box };
  };
  return (
    <div className={stale ? css.stale : undefined}>
      <DataTable<ProjectBox>
        rows={rows}
        rowKey={boxKey}
        rowHref={(row) => hrefOf({ page: "project", workDir: row.workDir, tab: "environment" })}
        hold={{ view, current }}
        rowNote={(row) => (boxWork(boxKey(row))?.error ? <BoxRefusal row={row} /> : null)}
        minWidth={760}
        columns={[
          { title: "Project", width: "16%", cell: ({ workDir, name }) => <ProjectLink workDir={workDir} name={name} tab="environment" opensRow /> },
          { title: "State", width: 130, cell: (row) => <BoxState row={row} known={!!boxes} /> },
          { title: "Used by", width: "16%", cell: (row) => <BoxUse row={row} read={pipelines} /> },
          { title: "Container", width: 118, cell: (row) => <BoxId row={row} /> },
          { title: "Image", cell: (row) => <BoxImage row={row} defaultBoxImage={image} /> },
          {
            title: "",
            right: true,
            width: 140,
            cell: (row) => (boxes ? (
              <Group gap="xs" justify="flex-end" wrap="nowrap">
                <BoxActions row={row} defaultBoxImage={image} stale={stale} onAsk={onAsk} />
              </Group>
            ) : null),
          },
        ]}
      />
    </div>
  );
}

export function BoxesCard({ read, onAsk }: Omit<TableProps, "rows">) {
  const [text, setText] = useState("");
  const [filter, setFilter] = useState<BoxFilter>("all");
  const { boxes, error } = read;
  const image = boxes?.defaultBoxImage ?? "";
  const wanted = text.trim().toLowerCase();
  const projects = projectList();
  const represented = projectBoxes(projects, boxes?.boxes ?? [], P.pipelines);
  const pipelines = usePipelines([...new Set(represented.map(({ workDir }) => workDir))]);
  const all = projectBoxes(projects, boxes?.boxes ?? [], pipelines.pipelines);
  const found = all.filter(({ name, workDir, image, box }) => `${name} ${workDir} ${image || box?.image || ""}`.toLowerCase().includes(wanted));
  const rows = found.filter((row) => boxMatches(row, filter, image));
  if (!all.length) {
    if (S.error) return null;
    const known = S.loaded && P.ready && !!boxes;
    const failed = pipelines.error ? (
      <ReadError onRetry={pipelines.retry}>Cannot read the pipelines: {pipelines.error}</ReadError>
    ) : null;
    const empty = known ? <Empty icon={IconBox}>No projects and no boxes yet.</Empty> : null;
    const waiting =
      !known &&
      !error &&
      !pipelines.error ? <Loading /> : null;
    if (
      !failed &&
      !empty &&
      !waiting
    ) return null;
    return (
      <Card flush>
        {failed}
        {empty}
        {waiting}
      </Card>
    );
  }
  if (!boxes && !error) return <Card flush><Loading /></Card>;
  const options = FILTERS.map((option) => ({
    ...option,
    count: boxes && pipelines.ready ? found.filter((row) => boxMatches(row, option.value, image)).length : undefined,
  }));
  const clear = () => {
    setText("");
    setFilter("all");
  };
  return (
    <Card
      flush
      toolbar={
        <SearchInput label="Filter by name, folder or image" placeholder="Filter by name, folder or image" value={text} onChange={setText} />
      }
      actions={boxes ? <StateFilter options={options} value={filter} onChange={setFilter} /> : null}
    >
      {pipelines.error ? (
        <ReadError onRetry={pipelines.retry}>Cannot read the pipelines: {pipelines.error}</ReadError>
      ) : null}
      {rows.length ? (
        <BoxTable read={read} rows={rows} view={`${filter}:${wanted}`} onAsk={onAsk} pipelines={pipelines} />
      ) : null}
      {!rows.length && pipelines.ready ? (
        <Empty icon={IconBox} action={<Button variant="default" onClick={clear}>Clear filter</Button>}>
          No boxes match.
        </Empty>
      ) : null}
      {!rows.length && !pipelines.ready && !S.error && !pipelines.error ? <Loading /> : null}
    </Card>
  );
}

export function EnvironmentsPage() {
  const read = useBoxes();
  // Kept here, so no answer about the boxes can close what the operator has open.
  const [asked, setAsked] = useState<AskedBox | null>(null);
  const [changesImage, setChangesImage] = useState(false);
  return (
    <Page
      title="Environments"
      failed={S.error || C.error ? { what: "the environments", reason: S.error || C.error, onRetry: () => { void loadAll(); retryConfiguration(); } } : null}
      description="A project's work is done in its box, a Docker container. A pipeline that names an image gets a box of its own; all boxes of a project share its folder and home files."
    >
      {read.error ? <BoxReadNote read={read} /> : null}
      <BoxImageCard onChange={() => setChangesImage(true)} />
      <BoxesCard read={read} onAsk={setAsked} />
      {changesImage ? <ImageForm onClose={() => setChangesImage(false)} /> : null}
      {asked ? (
        <BoxDialog asked={asked} defaultBoxImage={read.boxes?.defaultBoxImage ?? ""} readError={read.error} onClose={() => setAsked(null)} />
      ) : null}
    </Page>
  );
}
