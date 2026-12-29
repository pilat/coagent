import { SegmentedControl, TextInput } from "@mantine/core";
import type { RunPlace } from "../lib/startRun";
import { NewRunForm, useRunPlace } from "./NewRun";

function ProjectFields({ place, onChange }: { place: RunPlace; onChange: (place: RunPlace) => void }) {
  return (
    <>
      <SegmentedControl
        data={[{ value: "new", label: "Name" }, { value: "folder", label: "Existing folder" }]}
        value={place.kind}
        onChange={(kind) => onChange({ kind: kind as RunPlace["kind"], value: "" })}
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
  const { open, onPlace, ...form } = useRunPlace({ kind: "new", value: "" });
  return {
    open,
    form: (
      <NewRunForm
        {...form}
        title="New project"
        taskLabel="First run"
        taskDescription="A project starts with its first run."
        submitLabel="Start first run"
        focusTask={false}
      >
        <ProjectFields place={form.place} onChange={onPlace} />
      </NewRunForm>
    ),
  };
}
