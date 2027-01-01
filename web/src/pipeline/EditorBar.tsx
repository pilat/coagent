import { Button, Group } from "@mantine/core";
import { IconArrowBackUp, IconBox, IconCalendarTime, IconCheck, IconForms } from "@tabler/icons-react";
import { RunState } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import css from "./bar.module.css";
import type { PipelineDraft } from "./usePipelineDraft";

function SaveState({ work }: { work: PipelineDraft }) {
  if (work.dirty) return <span className={css.unsaved}>Unsaved changes</span>;
  if (!work.saved) return null;
  return (
    <span className={css.saved}>
      <IconCheck size={14} stroke={2} aria-hidden />
      Saved. The next run uses it.
    </span>
  );
}

type Props = {
  work: PipelineDraft;
  onStart: () => void;
};

export function EditorBar({ work, onStart }: Props) {
  const { draft, stored, dirty, busy, stale } = work;
  const live = stored.lastRun?.state === RunState.RUNNING;
  return (
    <div className={css.bar}>
      <Button
        variant="default"
        onClick={onStart}
        leftSection={<IconBox size={14} stroke={1.5} aria-hidden />}
        aria-label={`Image ${work.draft.image || "default"}`}
        title={work.draft.image || `Default image: ${C.value?.inUse?.defaultBoxImage ?? ""}`}
      >
        Image{" "}
        <span className={css.value}>
          {work.draft.image.length > 35
            ? `${work.draft.image.slice(0, 16)}…${work.draft.image.slice(-16)}`
            : work.draft.image || "default"}
        </span>
      </Button>
      <Button
        variant="default"
        leftSection={<IconForms size={14} stroke={1.5} aria-hidden />}
        onClick={onStart}
      >
        Inputs <span className={css.value}>{draft.inputs.length}</span>
      </Button>
      <Button
        variant="default"
        leftSection={<IconCalendarTime size={14} stroke={1.5} aria-hidden />}
        onClick={onStart}
      >
        Schedules <span className={css.value}>{draft.schedules.length}</span>
      </Button>
      {live ? <span className={css.barNote}>The live run keeps the pipeline it started with.</span> : null}
      <Group gap="sm" wrap="nowrap" ml="auto" role="status">
        <SaveState work={work} />
      </Group>
      <Button
        variant="subtle"
        color="var(--ui-text-secondary)"
        title="Undo the last change (Ctrl+Z)"
        leftSection={<IconArrowBackUp size={15} stroke={1.5} />}
        disabled={!work.canUndo || busy}
        onClick={work.undo}
      >
        Undo
      </Button>
      <Button variant="default" disabled={!dirty || busy} onClick={work.discard}>
        Discard
      </Button>
      <Button
        variant={dirty ? "filled" : "default"}
        disabled={!dirty || stale}
        loading={busy}
        onClick={() => void work.save()}
      >
        Save
      </Button>
    </div>
  );
}
