import { ActionIcon, Button, Tooltip } from "@mantine/core";
import { IconTrash } from "@tabler/icons-react";
import { useRef, useState } from "react";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, pipelines } from "../lib/client";
import { dropPipeline, refreshPipelines } from "../lib/pipelines";
import { projectName } from "../lib/projects";
import { emit, S } from "../lib/store";
import { ConfirmDialog } from "../ui/ConfirmDialog";

type Props = {
  pipeline: Pipeline;
  disabled?: boolean;
  withLabel?: boolean;
  onRemoved?: () => void;
  onRefresh?: () => void;
};

export function RemovePipelineButton({ pipeline, disabled, withLabel, onRemoved, onRefresh }: Props) {
  const [asked, setAsked] = useState<Pipeline | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const sending = useRef(false);
  const ask = () => {
    setError("");
    setAsked(pipeline);
  };
  const remove = async () => {
    if (!asked || sending.current) return;
    sending.current = true;
    setBusy(true);
    setError("");
    try {
      await pipelines.removePipeline({ pipelineId: asked.id });
      onRemoved?.();
      dropPipeline(asked.id);
      onRefresh?.();
      await refreshPipelines(S.projects);
      emit();
      setAsked(null);
    } catch (err) {
      setError(handleApiError(err));
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };
  return (
    <>
      {withLabel ? (
        <Button
          variant="subtle"
          color="var(--ui-text-secondary)"
          aria-label={`Remove ${pipeline.name}`}
          leftSection={<IconTrash size={15} stroke={1.5} />}
          disabled={disabled}
          onClick={ask}
        >
          Remove…
        </Button>
      ) : (
        <Tooltip label="Remove…">
          <ActionIcon size={26} aria-label={`Remove ${pipeline.name}`} disabled={disabled} onClick={ask}>
            <IconTrash size={15} stroke={1.5} />
          </ActionIcon>
        </Tooltip>
      )}
      <ConfirmDialog
        opened={!!asked}
        title={`Remove “${asked?.name ?? ""}”?`}
        confirm="Remove pipeline"
        destructive
        busy={busy}
        error={error}
        onConfirm={() => void remove()}
        onClose={() => setAsked(null)}
      >
        “{asked?.name}” is taken out of {projectName(asked?.workDir ?? "")}.
        {asked?.schedules.length ? " Its schedules start nothing more." : ""}
        {" Its runs keep the pipeline they started with, stay readable, and a live one goes on."}
      </ConfirmDialog>
    </>
  );
}
