import { SegmentedControl, TextInput } from "@mantine/core";
import { useState } from "react";
import { listRuns, useDetails, type Run, type RunFilter } from "../lib/runs";
import { S } from "../lib/store";
import { NewRunButton } from "./NewRun";
import { PageFrame } from "./PageFrame";
import { RunsTable } from "./RunsTable";

const FILTERS: { value: RunFilter; label: string }[] = [
  { value: "live", label: "Live" },
  { value: "working", label: "Working" },
  { value: "needs", label: "Needs you" },
  { value: "ended", label: "Ended" },
];

type View = { filter: RunFilter; text: string; page: number };

// Back from a run returns to the list as it was left.
let left: View = { filter: "live", text: "", page: 1 };

const matches = (run: Run, text: string) => `${run.title} #${run.id} ${run.project}`.toLowerCase().includes(text);

export function RunsPage() {
  const [{ filter, text, page }, setView] = useState(left);
  const show = (change: Partial<View>) => {
    left = { ...left, page: 1, ...change };
    setView(left);
  };
  const { details, ended, error } = useDetails();
  const ready = filter !== "ended" || details !== null;
  const runs = (filter === "ended" ? ended : listRuns(details ?? [], filter))
    .filter((run) => matches(run, text.trim().toLowerCase()));
  return (
    <PageFrame
      title="Runs"
      error={S.error ?? error}
      loading={filter === "ended" ? !ready && !error : !S.loaded && !S.error}
      empty={!ready || runs.length ? null : "No runs here."}
      actions={
        <>
          <SegmentedControl data={FILTERS} value={filter} onChange={(v) => show({ filter: v as RunFilter })} />
          <TextInput
            aria-label="Filter by name or project"
            placeholder="Filter"
            value={text}
            onChange={(e) => show({ text: e.currentTarget.value })}
          />
          <NewRunButton label="New run" place={{ kind: "temporary", value: "" }} />
        </>
      }
    >
      {ready ? <RunsTable runs={runs} withProject page={page} onPageChange={(next) => show({ page: next })} /> : null}
    </PageFrame>
  );
}
