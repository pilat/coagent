import { useListView } from "../lib/listView";
import { listRuns, type Run, type RunFilter, type useDetails } from "../lib/runs";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { Loading } from "../ui/States";
import { RunsTable } from "./RunsTable";

const FILTERS: { value: RunFilter; label: string; none: string }[] = [
  { value: "live", label: "Live", none: "No live runs." },
  { value: "working", label: "Working", none: "No run is working." },
  { value: "needs", label: "Needs you", none: "No run needs you." },
  { value: "ended", label: "Ended", none: "No ended runs." },
];

type Props = {
  stored: ReturnType<typeof useDetails>;
  /** Shows one project's runs, without naming the project in each row. */
  workDir?: string;
};

export function RunsCard({ stored: { details, ended, error: detailsError }, workDir }: Props) {
  const [{ filter, text, sort, page }, show] = useListView<RunFilter>(`runs ${workDir ?? ""}`, {
    filter: "live",
    text: "",
    sort: { by: "Last activity", desc: true },
    page: 1,
  });
  const wanted = text.trim().toLowerCase();
  const matches = (run: Run) =>
    (!workDir || run.workDir === workDir) &&
    `${run.title} #${run.id} ${workDir ? "" : run.project}`.toLowerCase().includes(wanted);
  const runsOf = (value: RunFilter) => (value === "ended" ? ended : listRuns(details ?? [], value)).filter(matches);
  const readyOf = (value: RunFilter) => (value === "ended" ? details !== null : S.loaded);
  const failed = !!(S.error ?? detailsError);
  const chosen = FILTERS.find(({ value }) => value === filter);
  return (
    <Card
      flush
      toolbar={
        <>
          <SearchInput
            label={workDir ? "Search by name or number" : "Search by name, number or project"}
            placeholder={workDir ? "Search name or #number" : "Search name, #number or project"}
            value={text}
            onChange={(next) => show({ text: next })}
          />
          <StateFilter
            options={FILTERS.map(({ value, label }) => ({
              value,
              label,
              count: readyOf(value) ? runsOf(value).length : undefined,
            }))}
            value={filter}
            onChange={(next) => show({ filter: next })}
          />
        </>
      }
    >
      <RunsTable
        runs={runsOf(filter)}
        empty={readyOf(filter) && !failed ? (wanted ? "No runs match the search." : chosen?.none) : undefined}
        withProject={!workDir}
        sort={sort}
        onSort={(next) => show({ sort: next })}
        page={page}
        onPageChange={(next) => show({ page: next })}
      />
      {!readyOf(filter) && !failed ? <Loading /> : null}
    </Card>
  );
}
