import { Select } from "@mantine/core";
import { useState } from "react";
import { projectList } from "../lib/projects";
import { useDetails } from "../lib/sessionRows";
import { S, loadAll } from "../lib/store";
import type { SessionPlace } from "../lib/startSession";
import { Page } from "../ui/Page";
import { NewSessionForm, PlusButton, useSessionPlace } from "./NewSession";
import { SessionsCard } from "./SessionsCard";

// Project paths are absolute, so the temporary choice cannot collide with one.
const TEMPORARY = ":temporary";
const UNCHOSEN: SessionPlace = { kind: "project", value: "" };

function useRunPicker() {
  const { open, onPlace, ...form } = useSessionPlace(UNCHOSEN);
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
      <NewSessionForm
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
      </NewSessionForm>
    ),
  };
}

export function SessionsPage() {
  const stored = useDetails();
  const newSession = useRunPicker();
  const reason = S.error ?? stored.error;
  return (
    <Page
      title="Runs"
      description="Conversations with an agent in a project."
      failed={reason ? { what: "the runs", reason, onRetry: () => void loadAll() } : null}
      actions={<PlusButton label="New run" onClick={() => newSession.open()} />}
    >
      {S.loaded || !S.error ? <SessionsCard stored={stored} onNewSession={() => newSession.open()} /> : null}
      {newSession.form}
    </Page>
  );
}
