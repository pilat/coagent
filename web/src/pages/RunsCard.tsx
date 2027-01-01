import { Button, Group } from "@mantine/core";
import { IconPlayerPlay } from "@tabler/icons-react";
import { RunState } from "../gen/coagent/v1/coagent_pb";
import { useListView } from "../lib/listView";
import { runStatus, runTitle } from "../lib/pipelineRuns";
import { useRuns } from "../lib/runLists";
import { useAct } from "../run/RunActions";
import { Card } from "../ui/Card";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { Empty, ErrorNote, Loading } from "../ui/States";
import { RunsTable } from "./RunsTable";

const FILTERS = [
  { value: "all", state: RunState.UNSPECIFIED, none: "No runs yet. Conversations are in Sessions." },
  { value: "running", state: RunState.RUNNING, none: "No run is running." },
  { value: "failed", state: RunState.FAILED, none: "No run has failed." },
  { value: "stopped", state: RunState.STOPPED, none: "No run was stopped." },
  { value: "succeeded", state: RunState.SUCCEEDED, none: "No run has succeeded." },
] as const;
type Filter = (typeof FILTERS)[number]["value"];
const OPTIONS = FILTERS.map(({ value, state }) => ({ value, label: state ? runStatus({ state }).word : "All" }));

export function useRunsCard(workDir = "") {
  const [view, show] = useListView<Filter>(`pipeline runs ${workDir}`, {
    filter: "all", text: "", sort: { by: "Started", desc: true }, page: 1,
  });
  const chosen = FILTERS.find(({ value }) => value === view.filter) ?? FILTERS[0];
  return { view, show, chosen, workDir, ...useRuns(workDir, chosen.state) };
}

type Props = ReturnType<typeof useRunsCard> & { newRun: React.ReactNode };

export function RunsCard({ view, show, chosen, runs, older, error, readOlder, readStopped, current, workDir, newRun }: Props) {
  const { act, error: refusal, busy } = useAct();
  const { filter, text, sort, page } = view;
  const wanted = text.trim().toLowerCase();
  const rows = (runs ?? []).filter((run) =>
    `${runTitle(run)} #${run.id} ${run.pipelineName} ${run.projectName}`.toLowerCase().includes(wanted),
  );
  const action = wanted ? <Button variant="default" onClick={() => show({ text: "" })}>Clear the search</Button>
    : filter === "all" ? newRun : <Button variant="default" onClick={() => show({ filter: "all" })}>Show all runs</Button>;
  return (
    <Card
      flush
      toolbar={
        <>
          <SearchInput label="Search runs" placeholder="Search name or pipeline" value={text} onChange={(next) => show({ text: next })} />
          <StateFilter options={OPTIONS} value={filter} onChange={(next) => show({ filter: next })} />
        </>
      }
    >
      <RunsTable
        runs={rows}
        view={view}
        empty={runs ? <Empty icon={IconPlayerPlay} action={action}>{wanted ? "No loaded run matches the search." : chosen.none}</Empty> : undefined}
        withProject={!workDir}
        sort={sort}
        onSort={(next) => show({ sort: next })}
        page={page}
        onPageChange={(next) => show({ page: next })}
        readStopped={readStopped}
        current={current}
      />
      {!runs && !error ? <Loading /> : null}
      {older ? (
        <Group justify="center" p="sm">
          {refusal ? <ErrorNote>{refusal}</ErrorNote> : null}
          <Button variant="default" loading={busy} onClick={() => void act(readOlder)}>Load older runs</Button>
        </Group>
      ) : null}
    </Card>
  );
}
