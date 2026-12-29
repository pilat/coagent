import { Select } from "@mantine/core";
import { useState } from "react";
import { projectList } from "../lib/projects";
import { useDetails } from "../lib/runs";
import { S, loadAll } from "../lib/store";
import type { RunPlace } from "../lib/startRun";
import { Page } from "../ui/Page";
import { NewRunForm, PlusButton, useRunPlace } from "./NewRun";
import { RunsCard } from "./RunsCard";

// Project paths are absolute, so the temporary choice cannot collide with one.
const TEMPORARY = ":temporary";
const UNCHOSEN: RunPlace = { kind: "project", value: "" };

function useRunPicker() {
  const { open, onPlace, ...form } = useRunPlace(UNCHOSEN);
  const [search, setSearch] = useState("");
  const data = projectList().map((project) => ({
    value: project.workDir,
    label: `${project.name} · ${project.workDir}`,
  }));
  data.push({ value: TEMPORARY, label: "A temporary project" });
  const value = form.place.kind === "temporary" ? TEMPORARY : form.place.value || null;
  const label = data.find((option) => option.value === value)?.label ?? "";
  return {
    open,
    form: (
      <NewRunForm
        {...form}
        place={label && search === label ? form.place : UNCHOSEN}
        title="New run"
        focusTask={false}
      >
        <Select
          label="Project"
          placeholder="Choose a project"
          searchable
          data-autofocus
          data={data}
          value={value}
          searchValue={search}
          onChange={(next) => {
            if (next === TEMPORARY) {
              onPlace({ kind: "temporary", value: "" });
            } else {
              onPlace({ kind: "project", value: next ?? "" });
            }
            setSearch(data.find((option) => option.value === next)?.label ?? "");
          }}
          onSearchChange={setSearch}
          onBlur={() => {
            if (search !== label) {
              onPlace(UNCHOSEN);
              setSearch("");
            }
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") event.preventDefault();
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
