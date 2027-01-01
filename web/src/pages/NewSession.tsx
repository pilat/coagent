import { Button, Select, Textarea } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconAlertTriangle, IconPlus } from "@tabler/icons-react";
import { useState, type ReactNode } from "react";
import { FileField } from "../FileField";
import type { Model } from "../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../lib/client";
import { C } from "../lib/configuration";
import { modelLabel } from "../lib/models";
import { projectName } from "../lib/projects";
import { go } from "../lib/route";
import { startSession, type SessionPlace } from "../lib/startSession";
import { S } from "../lib/store";
import { SidePanelForm } from "../ui/SidePanel";
import { Note } from "../ui/States";
import { Tag } from "../ui/Values";
import { useNewProject } from "./NewProject";
import { staleText } from "./ModelForm";

const optionLabel = (model: Model) => modelLabel(model) + (model.catalogStale ? " (not in the catalog)" : "");

type FormProps = {
  place: SessionPlace;
  opened: boolean;
  onClose: () => void;
  title: string;
  children?: ReactNode;
  focusTask?: boolean;
};

/** Stays mounted while it is closed: what was typed is kept until the page is left. */
export function NewSessionForm(props: FormProps) {
  const { place, opened, onClose, title, children, focusTask = true } = props;
  const [model, setModel] = useState("");
  const chosen = S.models.find((m) => m.id === (model || C.value?.inUse?.defaultModel));
  const [text, setText] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  // A refusal belongs to the place it was given for, so any change of the place hides it.
  const [refusal, setRefusal] = useState({ place, text: "" });
  const ready = (place.kind === "temporary" || !!place.value.trim()) && (!!text.trim() || files.length > 0);
  const start = async () => {
    if (!opened) return;
    setBusy(true);
    setRefusal({ place, text: "" });
    try {
      const id = await startSession({ ...place, value: place.value.trim() }, model, text.trim(), files);
      onClose();
      go({ page: "session", id, pane: null });
    } catch (err) {
      setRefusal({ place, text: handleApiError(err) });
      setBusy(false);
    }
  };
  return (
    <SidePanelForm
      opened={opened}
      onClose={onClose}
      title={title}
      submitLabel="Start"
      ready={ready}
      busy={busy}
      error={refusal.place === place ? refusal.text : ""}
      onSubmit={() => void start()}
    >
      {children}
      <Select
        label="Model"
        placeholder="Default model"
        clearable
        data={S.models.map((m) => ({ value: m.id, label: optionLabel(m) }))}
        renderOption={({ option }) => {
          const entry = S.models.find((model) => model.id === option.value)!;
          return (
            <>
              {modelLabel(entry)}
              {entry.catalogStale ? <Tag warning icon={IconAlertTriangle}>Not in the catalog</Tag> : null}
            </>
          );
        }}
        value={model || null}
        onChange={(v) => setModel(v ?? "")}
      />
      {chosen?.catalogStale ? (
        <Note tone="busy">
          {staleText(C.value?.inUse?.models.find((model) => model.id === chosen.id)?.provider ?? "The provider")}
        </Note>
      ) : null}
      <FileField files={files} onChange={setFiles} disabled={busy}>
        {(pick) => (
          <>
            <Textarea
              label="Task"
              autosize
              minRows={6}
              maxRows={16}
              value={text}
              onChange={(e) => setText(e.currentTarget.value)}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing || e.key !== "Enter" || e.shiftKey) return;
                e.preventDefault();
                e.currentTarget.form?.requestSubmit();
              }}
              data-autofocus={focusTask || undefined}
            />
            <div>{pick}</div>
          </>
        )}
      </FileField>
    </SidePanelForm>
  );
}

type EntryPlace = SessionPlace | { kind: "folder"; value: string };

export function useNewSession(initial: EntryPlace, name?: string) {
  const [opened, panel] = useDisclosure();
  const [chosen, choose] = useState<SessionPlace>();
  const project = useNewProject();
  if (initial.kind === "folder") return { open: () => project.open(initial.value), form: project.form };
  const place = chosen ?? initial;
  return {
    open: () => {
      choose(initial);
      panel.open();
    },
    form: (
      <NewSessionForm
        place={place}
        opened={opened}
        onClose={panel.close}
        title={`New session in ${name ?? projectName(place.value)}`}
      />
    ),
  };
}

/** For a button that stays as long as the page: it has a form of its own. */
export function NewSessionButton({ label, place, name }: { label: string; place: EntryPlace; name?: string }) {
  const { open, form } = useNewSession(place, name);
  return (
    <>
      <PlusButton label={label} onClick={() => open()} />
      {form}
    </>
  );
}

export function PlusButton({ label, onClick, variant }: { label: string; onClick: () => void; variant?: "default" }) {
  return (
    <Button variant={variant} leftSection={<IconPlus size={14} stroke={2} />} onClick={onClick}>
      {label}
    </Button>
  );
}
