import { SegmentedControl, TextInput } from "@mantine/core";
import { useRef, useState } from "react";
import { discovery, handleApiError, sessions } from "../lib/client";
import { rememberOpenedChat } from "../lib/projectChat";
import { go } from "../lib/route";
import { loadAll } from "../lib/store";
import { DialogForm, FormDialog } from "../ui/FormDialog";
import css from "./chat.module.css";

export function useNewProject() {
  const [place, setPlace] = useState<Place | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const made = useRef("");
  const open = (folder = "") => {
    made.current = "";
    setError("");
    setPlace({ kind: folder ? "folder" : "name", value: folder });
  };
  const close = () => {
    if (!pending.current) setPlace(null);
  };
  const submit = async () => {
    if (pending.current || !place || !ready(place)) return;
    pending.current = true;
    setBusy(true);
    setError("");
    try {
      if (!made.current) {
        const value = place.value.trim();
        const request = place.kind === "temporary" ? { temporary: true }
          : place.kind === "name" ? { name: value } : { workDir: value };
        made.current = (await discovery.createProject(request)).path;
      }
      const path = made.current;
      const { sessionId } = await sessions.openProjectChat({ workDir: path });
      await loadAll();
      rememberOpenedChat(path, sessionId);
      setPlace(null);
      go({ page: "project", workDir: path, tab: "chat" });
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
      made.current = "";
      setPlace(next);
      setError("");
    }} onClose={close} onSubmit={() => void submit()} /> : null,
  };
}

const PLACES = [
  { value: "name", label: "New folder" },
  { value: "folder", label: "Existing folder" },
  { value: "temporary", label: "Temporary" },
] as const;
type Place = { kind: typeof PLACES[number]["value"]; value: string };
const ready = ({ kind, value }: Place) => kind === "temporary" || !!value.trim();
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
      <DialogForm submitLabel="Create" busy={busy} ready={ready(place)} error={error} onSubmit={onSubmit} onCancel={onClose}>
        <SegmentedControl
          fullWidth
          mb="md"
          disabled={busy}
          data={[...PLACES]}
          value={place.kind}
          onChange={(kind) => {
            const choice = PLACES.find(({ value }) => value === kind);
            if (choice) onChange({ kind: choice.value, value: "" });
          }}
        />
        {place.kind === "temporary" ? (
          <p className={css.temporary}>
            A folder of its own for a quick try. It opens on its chat and is listed while a session in it is open.
          </p>
        ) : <TextInput
          disabled={busy}
          label={place.kind === "name" ? "Name" : "Folder"}
          description={place.kind === "name"
            ? "A folder of this name is made under the projects root."
            : "The absolute path of an existing folder on the server. It becomes a project."}
          value={place.value}
          onChange={(e) => onChange({ ...place, value: e.currentTarget.value })}
          data-autofocus
        />}
      </DialogForm>
    </FormDialog>
  );
}
