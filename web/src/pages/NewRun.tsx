import { Button, SegmentedControl, Select, Switch, TextInput, Textarea } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconPlus } from "@tabler/icons-react";
import { useState } from "react";
import { FileField } from "../FileField";
import type { Model } from "../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../lib/client";
import { modelLabel } from "../lib/models";
import { projectList } from "../lib/projects";
import { go } from "../lib/route";
import { startRun, type RunPlace } from "../lib/startRun";
import { S } from "../lib/store";
import { SidePanelForm } from "../ui/SidePanel";

const KINDS: { value: RunPlace["kind"]; label: string }[] = [
  { value: "project", label: "Project" },
  { value: "folder", label: "Folder" },
  { value: "new", label: "New project" },
  { value: "temporary", label: "Temporary" },
];

const optionLabel = (model: Model) => modelLabel(model) + (model.catalogStale ? " (stale)" : "");

function PlaceFields({ place, onChange }: { place: RunPlace; onChange: (place: RunPlace) => void }) {
  const pick = (value: string | null) => onChange({ ...place, value: value ?? "" });
  return (
    <>
      <SegmentedControl
        data={KINDS}
        value={place.kind}
        onChange={(kind) => onChange({ kind: kind as RunPlace["kind"], value: "" })}
      />
      {place.kind === "project" ? (
        <Select
          label="Project"
          searchable
          data={projectList(place.value).map((p) => ({ value: p.workDir, label: `${p.name} · ${p.workDir}` }))}
          value={place.value || null}
          onChange={pick}
          onSearchChange={(search) => {
            if (place.value && !search.trim()) pick(null);
          }}
        />
      ) : null}
      {place.kind === "folder" || place.kind === "new" ? (
        <TextInput
          label={place.kind === "folder" ? "Folder" : "Name"}
          description={
            place.kind === "folder"
              ? "The absolute path of an existing folder on the daemon's host. It becomes a project."
              : "Created under the projects root, or opened if it is there."
          }
          value={place.value}
          onChange={(e) => pick(e.currentTarget.value)}
        />
      ) : null}
    </>
  );
}

type FormProps = {
  place: RunPlace;
  onPlace: (place: RunPlace) => void;
  opened: boolean;
  onClose: () => void;
};

/** Stays mounted while it is closed: what was typed is kept until the page is left. */
export function NewRunForm({ place, onPlace, opened, onClose }: FormProps) {
  const [model, setModel] = useState("");
  const [orchestrator, setOrchestrator] = useState(false);
  const [text, setText] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  // A refusal belongs to the place it was given for, so any change of the place hides it.
  const [refusal, setRefusal] = useState({ place, text: "" });
  const ready = (place.kind === "temporary" || !!place.value.trim()) && (!!text.trim() || files.length > 0);
  const start = async () => {
    setBusy(true);
    setRefusal({ place, text: "" });
    try {
      const id = await startRun({ ...place, value: place.value.trim() }, model, text.trim(), files, orchestrator);
      onClose();
      go({ page: "run", id, pane: null });
    } catch (err) {
      setRefusal({ place, text: handleApiError(err) });
      setBusy(false);
    }
  };
  return (
    <SidePanelForm
      opened={opened}
      onClose={onClose}
      title="New run"
      submitLabel="Start"
      ready={ready}
      busy={busy}
      error={refusal.place === place ? refusal.text : ""}
      onSubmit={() => void start()}
    >
      <PlaceFields place={place} onChange={onPlace} />
      <Select
        label="Model"
        placeholder="Default model"
        clearable
        data={S.models.map((m) => ({ value: m.id, label: optionLabel(m) }))}
        value={model || null}
        onChange={(v) => setModel(v ?? "")}
      />
      <Switch label="Orchestrator" checked={orchestrator} onChange={(e) => setOrchestrator(e.currentTarget.checked)} />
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
              data-autofocus
            />
            <div>{pick}</div>
          </>
        )}
      </FileField>
    </SidePanelForm>
  );
}

export function NewRunButton({ label, place: initial }: { label: string; place: RunPlace }) {
  const [place, setPlace] = useState(initial);
  const [opened, panel] = useDisclosure();
  return (
    <>
      <Button leftSection={<IconPlus size={14} stroke={2} />} onClick={panel.open}>
        {label}
      </Button>
      <NewRunForm place={place} onPlace={setPlace} opened={opened} onClose={panel.close} />
    </>
  );
}
