import { SegmentedControl, TextInput } from "@mantine/core";
import { useRef, useState } from "react";
import { discovery, handleApiError } from "../lib/client";
import { go } from "../lib/route";
import { loadAll } from "../lib/store";
import { DialogForm, FormDialog } from "../ui/FormDialog";

export function useNewProject() {
  const [place, setPlace] = useState<{ kind: "name" | "folder"; value: string } | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const open = (folder = "") => {
    setError("");
    setPlace({ kind: folder ? "folder" : "name", value: folder });
  };
  const close = () => {
    if (!pending.current) setPlace(null);
  };
  const value = place?.value.trim();
  const isName = place?.kind === "name";
  const submit = async () => {
    if (pending.current || !value) return;
    pending.current = true;
    setBusy(true);
    setError("");
    try {
      const { path } = await discovery.createProject(isName ? { name: value } : { workDir: value });
      await loadAll();
      setPlace(null);
      go({ page: "project", workDir: path, tab: "pipelines" });
    } catch (reason) {
      setError(handleApiError(reason));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  };
  return {
    open,
    form: place ? <ProjectForm place={place} busy={busy} error={error} onChange={(next) => {
      setPlace(next);
      setError("");
    }} onClose={close} onSubmit={() => void submit()} /> : null,
  };
}

type Place = { kind: "name" | "folder"; value: string };
type Props = {
  place: Place;
  busy: boolean;
  error: string;
  onChange: (place: Place) => void;
  onClose: () => void;
  onSubmit: () => void;
};

function ProjectForm({ place, onChange, onClose, onSubmit, busy, error }: Props) {
  return (
    <FormDialog opened title="New project" onClose={onClose}>
      <DialogForm submitLabel="Create" busy={busy} ready={!!place.value.trim()} error={error} onSubmit={onSubmit} onCancel={onClose}>
        <SegmentedControl
          fullWidth
          mb="md"
          disabled={busy}
          data={[{ value: "name", label: "New folder" }, { value: "folder", label: "Existing folder" }]}
          value={place.kind}
          onChange={(kind) => onChange({ kind: kind === "folder" ? "folder" : "name", value: "" })}
        />
        <TextInput
          disabled={busy}
          label={place.kind === "name" ? "Name" : "Folder"}
          description={place.kind === "name"
            ? "A folder of this name is made under the projects root."
            : "The absolute path of an existing folder on the server. It becomes a project."}
          value={place.value}
          onChange={(e) => onChange({ ...place, value: e.currentTarget.value })}
          data-autofocus
        />
      </DialogForm>
    </FormDialog>
  );
}
