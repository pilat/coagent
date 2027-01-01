import { SegmentedControl, TextInput } from "@mantine/core";
import type { SessionPlace } from "../lib/startSession";
import { NewSessionForm, useSessionPlace } from "./NewSession";

function ProjectFields({ place, onChange }: { place: SessionPlace; onChange: (place: SessionPlace) => void }) {
  return (
    <>
      <SegmentedControl
        data={[{ value: "new", label: "Name" }, { value: "folder", label: "Existing folder" }]}
        value={place.kind}
        onChange={(kind) => onChange({ kind: kind as SessionPlace["kind"], value: "" })}
      />
      <TextInput
        label={place.kind === "new" ? "Name" : "Folder"}
        description={place.kind === "new"
          ? "Created under the projects root, or opened if it is there."
          : "The absolute path of an existing folder on the server. It becomes a project."}
        value={place.value}
        onChange={(e) => onChange({ ...place, value: e.currentTarget.value })}
        data-autofocus
      />
    </>
  );
}

export function useNewProject() {
  const { open, onPlace, ...form } = useSessionPlace({ kind: "new", value: "" });
  return {
    open,
    form: (
      <NewSessionForm
        {...form}
        title="New project"
        taskLabel="First run"
        taskDescription="A project starts with its first run."
        submitLabel="Start first run"
        focusTask={false}
      >
        <ProjectFields place={form.place} onChange={onPlace} />
      </NewSessionForm>
    ),
  };
}
