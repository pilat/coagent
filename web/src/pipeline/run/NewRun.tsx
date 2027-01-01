import { Button, Stack, Text } from "@mantine/core";
import { IconPlayerPlay } from "@tabler/icons-react";
import { cloneElement, useEffect, useRef, useState, type ReactNode } from "react";
import type { Pipeline } from "../../gen/coagent/v1/coagent_pb";
import { restarting } from "../../lib/configuration";
import { pipelinesOf } from "../../lib/pipelines";
import { projectName, projectOptions } from "../../lib/projects";
import { usePipelines } from "../../lib/usePipelines";
import { RowAction } from "../../ui/DataTable";
import { SidePanel, SidePanelForm } from "../../ui/SidePanel";
import { Loading, ReadError } from "../../ui/States";
import { usePicker } from "../../ui/usePicker";
import { PipelineOffers } from "../FirstPipeline";
import { RunInputFields } from "./RunInputFields";
import { useRunLaunch } from "./useRunLaunch";

type Location = { workDir?: string; only?: Pipeline; given?: Record<string, string> };
type Props = Location & { onClose: () => void };

export function NewRunForm({ workDir, only, given, onClose }: Props) {
  const launch = useRunLaunch(onClose);
  const project = usePicker({
    label: "Project",
    data: projectOptions(),
    onEdit: launch.edit,
  });
  const folder = only?.workDir || workDir || project.picked || "";
  const projectField = only || workDir ? null
    : cloneElement(project.field, { "data-autofocus": !project.picked || undefined });
  return (
    <ProjectRunForm
      key={folder}
      folder={folder}
      only={only}
      given={given}
      projectField={projectField}
      active={!projectField || !!project.value}
      launch={launch}
      onClose={onClose}
    />
  );
}

type ProjectProps = Omit<Props, "workDir"> & {
  folder: string;
  projectField: ReactNode;
  active: boolean;
  launch: ReturnType<typeof useRunLaunch>;
};

function ProjectRunForm({ folder, only, given, projectField, active, launch, onClose }: ProjectProps) {
  const [values, setValues] = useState<Record<string, Record<string, string>>>({});
  const [shown, show] = useState<Pipeline>();
  const [remaining, setRemaining] = useState<Pipeline[]>();
  const first = useRef<HTMLTextAreaElement>(null);
  const fixed = remaining === undefined ? only : undefined;
  const read = usePipelines(!fixed && folder ? [folder] : []);
  const listed = pipelinesOf(folder, remaining ?? read.pipelines);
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
  if (candidate && candidate.id !== shown?.id) {
    show(candidate);
    if (!fixed && !choose) picker.select(String(candidate.id), candidate.name);
  }
  const pipeline = active && candidate?.id === shown?.id ? shown : undefined;
  useEffect(() => {
    if (choose && picker.value) first.current?.focus();
  }, [choose, picker.value]);
  if (active && !fixed && !choices.length && (remaining || read.known(folder) && !read.error)) {
    return (
      <SidePanel opened title="New run" onClose={onClose}>
        <Stack p={20} gap="md">
          {projectField}
          <Text size="sm" c="dimmed">{projectName(folder)} has no pipeline yet. Draw one before starting a run.</Text>
          <PipelineOffers workDir={folder} />
        </Stack>
      </SidePanel>
    );
  }
  const id = pipeline ? String(pipeline.id) : "";
  const typed = values[id] ?? given;
  const inputs = Object.fromEntries(pipeline?.inputs.map(({ name }) => [name, typed?.[name] ?? ""]) ?? []);
  const ready = !!pipeline && pipeline.inputs.every(({ name, required }) => !required || inputs[name].trim());
  const submit = async () => {
    if (!pipeline) return;
    const result = await launch.send(pipeline, inputs);
    if (result?.changed) {
      show(result.changed);
      if (!fixed) picker.select(String(result.changed.id), result.changed.name);
    }
    if (result?.remaining) {
      setRemaining(result.remaining);
      show(undefined);
      picker.select(null);
    }
  };
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title={pipeline ? `Run ${pipeline.name}` : "New run"}
      submitLabel="Start"
      ready={ready}
      busy={launch.busy}
      error={launch.error}
      onSubmit={() => void submit()}
    >
      {projectField}
      {active && choose ? picker.field : null}
      {active && folder && !fixed && remaining === undefined && (read.error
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
            setValues({ ...values, [id]: { ...typed, [name]: value } });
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
