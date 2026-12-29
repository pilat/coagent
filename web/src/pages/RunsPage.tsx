import { SegmentedControl } from "@mantine/core";
import { useState } from "react";
import { listRuns, useDetails, type Run, type RunFilter } from "../lib/runs";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { Page } from "../ui/Page";
import { SearchInput } from "../ui/SearchInput";
import { Loading } from "../ui/States";
import { NewRunButton } from "./NewRun";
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
  const { details, ended, error: detailsError } = useDetails();
  const error = S.error ?? detailsError;
  const ready = filter !== "ended" || details !== null;
  const loading = !error && (filter === "ended" ? !ready : !S.loaded);
  const runs = (filter === "ended" ? ended : listRuns(details ?? [], filter))
    .filter((run) => matches(run, text.trim().toLowerCase()));
  return (
    <Page
      title="Runs"
      description="Every launch of a project's pipeline."
      error={error}
      actions={<NewRunButton label="New run" place={{ kind: "temporary", value: "" }} />}
    >
      <Card
        flush
        toolbar={
          <>
            <SearchInput
              label="Filter by name or project"
              placeholder="Filter by name or project"
              value={text}
              onChange={(next) => show({ text: next })}
            />
            <SegmentedControl data={FILTERS} value={filter} onChange={(v) => show({ filter: v as RunFilter })} />
          </>
        }
      >
        {ready ? (
          <RunsTable
            runs={runs}
            known={!loading && !error}
            withProject
            page={page}
            onPageChange={(next) => show({ page: next })}
          />
        ) : null}
        {loading ? <Loading /> : null}
      </Card>
    </Page>
  );
}
