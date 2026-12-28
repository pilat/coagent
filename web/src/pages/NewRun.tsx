import { Alert, Button, Group, Modal, SegmentedControl, Select, Stack, Switch, TextInput, Textarea } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useState, type FormEvent } from "react";
import { FileField } from "../FileField";
import type { Model } from "../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../lib/client";
import { projectList } from "../lib/projects";
import { go } from "../lib/route";
import { startRun, type RunPlace } from "../lib/startRun";
import { S } from "../lib/store";

const KINDS: { value: RunPlace["kind"]; label: string }[] = [
  { value: "project", label: "Project" },
  { value: "folder", label: "Folder" },
  { value: "new", label: "New project" },
  { value: "temporary", label: "Temporary" },
];

const modelLabel = (m: Model) => (m.displayName || m.name || m.id) + (m.catalogStale ? " (stale)" : "");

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

function NewRunForm({ initial, onStarted }: { initial: RunPlace; onStarted: () => void }) {
  const [place, setPlace] = useState(initial);
  const [model, setModel] = useState("");
  const [orchestrator, setOrchestrator] = useState(false);
  const [text, setText] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ready = (place.kind === "temporary" || !!place.value.trim()) && (!!text.trim() || files.length > 0);
  const start = async (e: FormEvent) => {
    e.preventDefault();
    if (!ready || busy) return;
    setBusy(true);
    setError("");
    try {
      const id = await startRun({ ...place, value: place.value.trim() }, model, text.trim(), files, orchestrator);
      onStarted();
      go({ page: "run", id, pane: null });
    } catch (err) {
      setError(handleApiError(err));
      setBusy(false);
    }
  };
  return (
    <form onSubmit={(e) => void start(e)}>
      <Stack>
        <PlaceFields place={place} onChange={setPlace} />
        <Switch
          label="Orchestrator"
          checked={orchestrator}
          onChange={(e) => setOrchestrator(e.currentTarget.checked)}
        />
        <Select
          label="Model"
          placeholder="Default model"
          clearable
          data={S.models.map((m) => ({ value: m.id, label: modelLabel(m) }))}
          value={model || null}
          onChange={(v) => setModel(v ?? "")}
        />
        <FileField files={files} onChange={setFiles} disabled={busy}>
          {(pick) => (
            <Group align="flex-end" wrap="nowrap">
              <Textarea
                label="Task"
                autosize
                minRows={3}
                maxRows={12}
                flex={1}
                value={text}
                onChange={(e) => setText(e.currentTarget.value)}
                onKeyDown={(e) => {
                  if (e.nativeEvent.isComposing || e.key !== "Enter" || e.shiftKey) return;
                  e.preventDefault();
                  e.currentTarget.form?.requestSubmit();
                }}
                data-autofocus
              />
              {pick}
            </Group>
          )}
        </FileField>
        {error ? <Alert color="red">{error}</Alert> : null}
        <Group justify="flex-end">
          <Button type="submit" disabled={!ready} loading={busy}>
            Start
          </Button>
        </Group>
      </Stack>
    </form>
  );
}

/** A button with its dialog; closing the dialog keeps what was typed until the page is left. */
export function NewRunButton({ label, place }: { label: string; place: RunPlace }) {
  const [opened, dialog] = useDisclosure();
  return (
    <>
      <Button onClick={dialog.open}>{label}</Button>
      <Modal opened={opened} onClose={dialog.close} title="New run" size="lg" keepMounted>
        <NewRunForm initial={place} onStarted={dialog.close} />
      </Modal>
    </>
  );
}
