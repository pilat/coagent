import { Button } from "@mantine/core";
import { IconRoute } from "@tabler/icons-react";
import { RunState, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { useListView } from "../lib/listView";
import { P } from "../lib/pipelines";
import { projectName } from "../lib/projects";
import { S, loadAll } from "../lib/store";
import { Card } from "../ui/Card";
import { Pager } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { Empty, Loading } from "../ui/States";
import { PipelinesTable } from "./PipelinesTable";
import { NewPipelineButton } from "./NewPipeline";

type Filter = "all" | "scheduled" | "failed";

const PAGE = 50;
const FILTERS: { value: Filter; label: string; none: string; has: (pipeline: Pipeline) => boolean }[] = [
  { value: "all", label: "All", none: "No project has a pipeline yet.", has: () => true },
  {
    value: "scheduled",
    label: "Scheduled",
    none: "No pipeline starts by a schedule.",
    has: ({ schedules }) => schedules.some(({ paused }) => !paused),
  },
  {
    value: "failed",
    label: "Last run failed",
    none: "No pipeline's last run failed.",
    has: ({ lastRun }) => lastRun?.state === RunState.FAILED,
  },
];

export function PipelinesPage() {
  const [view, show] = useListView<Filter>("pipelines", {
    filter: "all",
    text: "",
    sort: { by: "Pipeline", desc: false },
    page: 1,
  });
  const { filter, text, sort, page } = view;
  const wanted = text.trim().toLowerCase();
  const found = P.pipelines.filter(({ name, workDir }) =>
    `${name} ${projectName(workDir)}`.toLowerCase().includes(wanted),
  );
  const chosen = FILTERS.find(({ value }) => value === filter) ?? FILTERS[0];
  const rows = found.filter(chosen.has);
  const known = P.ready;
  const reason = S.error || P.error;
  const shown = Math.min(page, Math.max(1, Math.ceil(rows.length / PAGE)));
  const clear = wanted ? (
    <Button variant="default" onClick={() => show({ text: "" })}>Clear the search</Button>
  ) : undefined;
  return (
    <Page
      title="Pipelines"
      description="What the runs of all projects do and when they start by themselves."
      actions={known && P.pipelines.length ? <NewPipelineButton /> : undefined}
      failed={reason ? { what: "the pipelines", reason, onRetry: () => void loadAll() } : null}
    >
      {known || !reason ? (
        <Card
          flush
          toolbar={
            <>
              <SearchInput
                label="Search by pipeline or project"
                placeholder="Search pipeline or project"
                value={text}
                onChange={(next) => show({ text: next })}
              />
              <StateFilter
                options={FILTERS.map(({ value, label, has }) => ({
                  value,
                  label,
                  count: known ? found.filter(has).length : undefined,
                }))}
                value={filter}
                onChange={(next) => show({ filter: next })}
              />
            </>
          }
        >
          <PipelinesTable
            pipelines={rows}
            withProject
            page={{ at: shown, size: PAGE }}
            sort={sort}
            onSort={(next) => show({ sort: next })}
            view={view}
          />
          {known && !rows.length ? (
            <Empty icon={IconRoute} action={clear ?? <NewPipelineButton />}>
              {wanted ? "No pipelines match the search." : chosen.none}
            </Empty>
          ) : null}
          {!known && !reason ? <Loading /> : null}
          <Pager page={shown} size={PAGE} total={rows.length} onChange={(next) => show({ page: next })} />
        </Card>
      ) : null}
    </Page>
  );
}
