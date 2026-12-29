import { Select } from "@mantine/core";
import { projectList } from "../lib/projects";
import { useDetails } from "../lib/runs";
import { S, loadAll } from "../lib/store";
import { Page } from "../ui/Page";
import { NewRunForm, PlusButton, useRunPlace } from "./NewRun";
import { RunsCard } from "./RunsCard";

// Project paths are absolute, so the temporary choice cannot collide with one.
const TEMPORARY = ":temporary";

function useRunPicker() {
  const { open, onPlace, ...form } = useRunPlace({ kind: "project", value: "" });
  return {
    open,
    form: (
      <NewRunForm {...form} title="New run" focusTask={false}>
        <Select
          label="Project"
          placeholder="Choose a project"
          searchable
          data-autofocus
          data={[
            ...projectList().map((project) => ({
              value: project.workDir,
              label: `${project.name} · ${project.workDir}`,
            })),
            { value: TEMPORARY, label: "A temporary project" },
          ]}
          value={form.place.kind === "temporary" ? TEMPORARY : form.place.value || null}
          onChange={(value) => onPlace(value === TEMPORARY
            ? { kind: "temporary", value: "" } : { kind: "project", value: value ?? "" })}
          onSearchChange={(search) => {
            if ((form.place.value || form.place.kind === "temporary") && !search.trim()) {
              onPlace({ kind: "project", value: "" });
            }
          }}
        />
      </NewRunForm>
    ),
  };
}

export function RunsPage() {
  const stored = useDetails();
  const newRun = useRunPicker();
  const reason = S.error ?? stored.error;
  return (
    <Page
      title="Runs"
      description="All runs in all projects, live and ended."
      failed={reason ? { what: "the runs", reason, onRetry: () => void loadAll() } : null}
      actions={<PlusButton label="New run" onClick={() => newRun.open()} />}
    >
      {S.loaded || !S.error ? <RunsCard stored={stored} onNewRun={() => newRun.open()} /> : null}
      {newRun.form}
    </Page>
  );
}
