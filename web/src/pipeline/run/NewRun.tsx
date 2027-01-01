import { Button, Text } from "@mantine/core";
import { IconPlayerPlay } from "@tabler/icons-react";
import { cloneElement, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Pipeline } from "../../gen/coagent/v1/coagent_pb";
import { restarting } from "../../lib/configuration";
import { pipelinesOf } from "../../lib/pipelines";
import { projectName, projectOptions } from "../../lib/projects";
import { usePipelines } from "../../lib/usePipelines";
import { RowAction } from "../../ui/DataTable";
import { SidePanelForm } from "../../ui/SidePanel";
import { Loading, ReadError } from "../../ui/States";
import { usePicker } from "../../ui/usePicker";
import { PipelineOffers } from "../FirstPipeline";
import { RunInputFields } from "./RunInputFields";
import { useRunLaunch } from "./useRunLaunch";

type Location = { workDir?: string; only?: Pipeline; given?: Record<string, string> };
type Props = Location & { onClose: () => void };
type Fields = {
  folder: string;
  values: Record<string, Record<string, string>>;
  shown?: Pipeline;
  removed?: bigint;
};

export function NewRunForm({ workDir, only, given, onClose }: Props) {
  const launch = useRunLaunch(onClose);
  const project = usePicker({
    label: "Project",
    data: projectOptions(),
    onEdit: launch.edit,
  });
  const folder = only?.workDir || workDir || project.picked || "";
  const currentFolder = useRef(folder);
  useLayoutEffect(() => {
    currentFolder.current = folder;
  }, [folder]);
  const projectField = only || workDir ? null
    : cloneElement(project.field, { "data-autofocus": !project.picked || undefined });
  const active = !projectField || !!project.value;
  const [fields, setFields] = useState<Fields>({ folder, values: {} });
  const { values, shown, removed } = fields;
  const first = useRef<HTMLTextAreaElement>(null);
  const fixed = removed === undefined ? only : undefined;
  const read = usePipelines(folder ? [folder] : []);
  const listed = pipelinesOf(folder, read.pipelines).filter(({ id }) => id !== removed);
  // Only the answer to Start can retire the pipeline already shown in the form.
  const choices = shown && !listed.some(({ id }) => id === shown.id) ? [...listed, shown] : listed;
  const choose = !fixed && choices.length > 1;
  const picker = usePicker({
    label: "Pipeline",
    data: choices.map(({ id, name }) => ({ value: String(id), label: id === shown?.id ? shown.name : name })),
    focus: true,
    onEdit: launch.edit,
  });
  const candidate = fixed ?? (choose ? choices.find(({ id }) => String(id) === picker.value) : choices[0]);
  if (fields.folder !== folder) {
    setFields({ folder, values: {} });
    picker.select(null);
  } else if (candidate && candidate.id !== shown?.id) {
    setFields({ ...fields, shown: candidate });
    if (!fixed && !choose) picker.select(String(candidate.id), candidate.name);
  }
  const pipeline = active && candidate?.id === shown?.id ? shown : undefined;
  useEffect(() => {
    if (choose && picker.value) first.current?.focus();
  }, [choose, picker.value]);
  const empty = active && !fixed && !choices.length && read.known(folder) && !read.error;
  const id = pipeline ? String(pipeline.id) : "";
  const typed = values[id] ?? given;
  const inputs = Object.fromEntries(pipeline?.inputs.map(({ name }) => [name, typed?.[name] ?? ""]) ?? []);
  const ready = !launch.review && !!pipeline && pipeline.inputs.every(({ name, required }) => !required || inputs[name].trim());
  const submit = async () => {
    if (!pipeline) return;
    const stillHere = () => currentFolder.current === folder;
    const result = await launch.send(pipeline, inputs, stillHere);
    if (!result || !stillHere()) return;
    const { changed, removed: wasRemoved } = result;
    setFields((current) => current.folder === folder ? {
      ...current,
      shown: changed,
      removed: wasRemoved ? pipeline.id : current.removed,
    } : current);
    if (!fixed || wasRemoved) picker.select(changed ? String(changed.id) : null, changed?.name);
    if (wasRemoved) read.retry();
  };
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title={pipeline ? `Run ${pipeline.name} in ${projectName(folder)}` : "New run"}
      submitLabel={empty ? undefined : "Start"}
      ready={ready}
      busy={launch.busy}
      error={launch.error}
      footStart={launch.review && pipeline ? (
        <Button variant="default" onClick={(event) => {
          if (event.detail <= 1) launch.reviewed();
        }}>
          Use this pipeline
        </Button>
      ) : null}
      onSubmit={() => void submit()}
    >
      {projectField}
      {empty ? (
        <>
          <Text size="sm" c="dimmed">{projectName(folder)} has no pipeline yet. Make one before starting a run.</Text>
          <PipelineOffers workDir={folder} onChoose={onClose} />
        </>
      ) : null}
      {active && choose ? picker.field : null}
      {active && folder && !fixed && (read.error
        ? <ReadError onRetry={read.retry}>Cannot read the pipelines: {read.error}</ReadError>
        : !read.known(folder) && <Loading text="Loading pipelines…" />)}
      {pipeline ? (
        <RunInputFields
          fields={pipeline.inputs}
          inputs={inputs}
          first={first}
          autofocus={!choose}
          onEdit={(name, value) => {
            launch.edit();
            setFields({ ...fields, values: { ...values, [id]: { ...typed, [name]: value } } });
          }}
        />
      ) : null}
    </SidePanelForm>
  );
}

export function useNewRun(initial: Location = {}) {
  const [opened, open] = useState<Location | null>(null);
  return {
    open: (location = initial) => open(location),
    form: opened ? <NewRunForm {...opened} onClose={() => open(null)} /> : null,
  };
}

export function NewRunButton({ disabled, label = "Run", inRow, ...location }: Location & {
  disabled?: boolean;
  label?: string;
  inRow?: boolean;
}) {
  const form = useNewRun(location);
  const icon = <IconPlayerPlay size={14} stroke={1.6} />;
  const off = disabled || restarting();
  const open = () => form.open();
  return (
    <>
      {inRow && location.only ? (
        <RowAction hint={label} label={`Run ${location.only.name}`} disabled={off} onClick={open}>
          {icon}
        </RowAction>
      ) : (
        <Button
          variant="default"
          title={disabled ? "Save first" : undefined}
          disabled={off}
          leftSection={icon}
          onClick={open}
        >
          {label}
        </Button>
      )}
      {form.form}
    </>
  );
}
