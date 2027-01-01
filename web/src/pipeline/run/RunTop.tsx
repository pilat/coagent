import { Anchor, Box, Group, Popover, UnstyledButton } from "@mantine/core";
import { IconChevronDown } from "@tabler/icons-react";
import { RunState, type Run } from "../../gen/coagent/v1/coagent_pb";
import { fullDate } from "../../lib/format";
import { isLive, runStatus, runTitle, starterWords, took } from "../../lib/pipelineRuns";
import { usePipelines } from "../../lib/usePipelines";
import { hrefOf } from "../../lib/route";
import { tsDate } from "../../lib/store";
import { NewRunButton } from "./NewRun";
import { RunBack, RunHeading } from "../../run/RunHead";
import { StopButton } from "../../run/StopButton";
import { ProjectLink } from "../../ui/ProjectLink";
import { ReadError } from "../../ui/States";
import { StatusBadge } from "../../ui/StatusBadge";
import { Figure, MonoValue } from "../../ui/Values";
import css from "./walk.module.css";

/** The values that a run was started with. */
function InputsButton({ inputs }: { inputs: Record<string, string> }) {
  const given = Object.entries(inputs);
  if (!given.length) return null;
  return (
    <Popover position="bottom-start" width={420}>
      <Popover.Target>
        <UnstyledButton className={css.inputsButton}>
          Inputs
          <IconChevronDown size={13} stroke={1.8} aria-hidden />
        </UnstyledButton>
      </Popover.Target>
      <Popover.Dropdown p={0}>
        <div className={css.inputs}>
          {given.map(([name, value]) => (
            <div key={name}>
              <div className={css.inputName}>{name}</div>
              <div className={css.inputValue} data-empty={!value || undefined}>{value || "Empty"}</div>
            </div>
          ))}
        </div>
      </Popover.Dropdown>
    </Popover>
  );
}

type Props = {
  run: Run;
  inputs: Record<string, string>;
  error: string;
  reread: () => void;
  /** In a narrow window the tree is folded away behind a button. */
  treeOpened: boolean;
  onTree: () => void;
};

/** The head of a run's page, the same whichever of its blocks is open. */
export function RunTop({ run, inputs, error, reread, treeOpened, onTree }: Props) {
  const current = usePipelines([run.workDir]);
  const started = tsDate(run.startedAt);
  const live = isLive(run);
  const pipeline = current.pipelines.find(({ id }) => id === run.pipelineId);
  const pageOfPipeline = hrefOf({ page: "pipeline", workDir: run.workDir, id: String(run.pipelineId) });
  return (
    <div>
      <RunBack other={{ page: "runs" }} />
      <RunHeading
        title={runTitle(run)}
        subject="run"
        opened={treeOpened}
        onTree={onTree}
        actions={live ? <StopButton runId={run.id} onStopped={reread} /> : pipeline ? (
          <NewRunButton only={pipeline} given={inputs} label="Run the pipeline as it is now" />
        ) : null}
      >
        <StatusBadge {...runStatus(run)} />
      </RunHeading>
      <Group gap="4px 20px" mt={4} mih={26}>
        <ProjectLink workDir={run.workDir} name={run.projectName} />
        <Figure label="Pipeline">
          {pipeline ? (
            <Anchor inherit c="var(--ui-text)" href={pageOfPipeline}>
              {run.pipelineName}
            </Anchor>
          ) : (
            run.pipelineName
          )}
        </Figure>
        {started ? <Figure label={`Started ${starterWords(run)}`}>{fullDate(started)}</Figure> : null}
        <Figure label={live ? "Running for" : "Took"}>{took(run)}</Figure>
        <Group gap={20} wrap="nowrap">
          <Figure label="Image">{run.image ? <MonoValue image quiet>{run.image}</MonoValue> : "default"}</Figure>
          <InputsButton inputs={inputs} />
        </Group>
        {!live && pipeline && run.state === RunState.FAILED ? (
          <Box ml="auto" className={css.failureAbout}>Starts a new run with these inputs.</Box>
        ) : null}
      </Group>
      {error ? <ReadError onRetry={reread}>Cannot refresh the run: {error}</ReadError> : null}
      {!live && current.error ? (
        <ReadError onRetry={current.retry}>Cannot read the current pipeline: {current.error}</ReadError>
      ) : null}
    </div>
  );
}
