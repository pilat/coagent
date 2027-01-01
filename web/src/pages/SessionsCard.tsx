import { Button } from "@mantine/core";
import { IconActivity } from "@tabler/icons-react";
import type { ReactNode } from "react";
import { useListView } from "../lib/listView";
import { listedSessions, type SessionRow, type SessionFilter, type useDetails } from "../lib/sessionRows";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { SearchInput } from "../ui/SearchInput";
import { StateFilter } from "../ui/StateFilter";
import { Empty, Loading } from "../ui/States";
import { PlusButton } from "./NewSession";
import { SessionsTable } from "./SessionsTable";

const FILTERS: { value: SessionFilter; label: string; none: string; noMatch: string }[] = [
  { value: "live", label: "Live", none: "No live sessions.", noMatch: "No live sessions match" },
  { value: "working", label: "Working", none: "No session is working.", noMatch: "No working sessions match" },
  { value: "needs", label: "Needs you", none: "No session needs you.", noMatch: "No sessions that need you match" },
  { value: "ended", label: "Ended", none: "No ended sessions.", noMatch: "No ended sessions match" },
];

type NoRunsProps = {
  filter: (typeof FILTERS)[number];
  text: string;
  /** How many runs the same search finds among the live and the ended ones. */
  counts: { live: number; ended: number };
  onNewSession?: () => void;
  onShow: (change: { filter: SessionFilter } | { text: string }) => void;
};

export const offersNewSession = ({ filter, text }: { filter: SessionFilter; text: string }) =>
  filter === "live" && !text.trim();

function NoRuns({ filter: { value, none, noMatch }, text, counts, onNewSession, onShow }: NoRunsProps) {
  const other = value !== "live" && counts.live ? "live" : "ended";
  let action: ReactNode = null;
  if (onNewSession && offersNewSession({ filter: value, text })) {
    action = <PlusButton label="New session" onClick={onNewSession} />;
  } else if (value !== other && counts[other]) {
    action = (
      <Button variant="default" onClick={() => onShow({ filter: other })}>
        {`Show ${counts[other]} ${other}`}
      </Button>
    );
  } else if (text) {
    action = (
      <Button variant="default" onClick={() => onShow({ text: "" })}>
        Clear the search
      </Button>
    );
  }
  const nowhere = text && !counts.live && !counts.ended;
  const beginning = nowhere ? "No sessions match" : noMatch;
  const words = text ? `${beginning} “${text}”.` : none;
  return (
    <Empty icon={IconActivity} action={action}>
      {words}
    </Empty>
  );
}

type Props = {
  stored: ReturnType<typeof useDetails>;
  list: ReturnType<typeof useSessionsView>;
  /** Shows one project's runs, without naming the project in each row. */
  workDir?: string;
  onNewSession?: () => void;
  actions?: ReactNode;
};

export function useSessionsView(workDir = "") {
  return useListView<SessionFilter>(`sessions ${workDir}`, {
    filter: "live",
    text: "",
    // What needs the operator comes first, then what works, and the newest first within each.
    sort: { by: "State", desc: true },
    page: 1,
  });
}

export function SessionsCard({ stored: { details, ended, error: detailsError }, list: [view, show], workDir, onNewSession, actions }: Props) {
  const { filter, text, sort, page } = view;
  const wanted = text.trim().toLowerCase();
  const matches = (run: SessionRow) =>
    (!workDir || run.workDir === workDir) &&
    `${run.title} #${run.id} ${workDir ? "" : run.project}`.toLowerCase().includes(wanted);
  const runsOf = (value: SessionFilter) => (value === "ended" ? ended : listedSessions(details ?? [], value)).filter(matches);
  const readyOf = (value: SessionFilter) => (value === "ended" ? details !== null : S.loaded);
  const failed = !!(S.error ?? detailsError);
  const chosen = FILTERS.find(({ value }) => value === filter) ?? FILTERS[0];
  const none = (
    <NoRuns
      filter={chosen}
      text={text.trim()}
      counts={{ live: runsOf("live").length, ended: runsOf("ended").length }}
      onNewSession={onNewSession}
      onShow={show}
    />
  );
  return (
    <Card
      flush
      actions={actions}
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
              attention: value === "needs",
            }))}
            value={filter}
            onChange={(next) => show({ filter: next })}
          />
        </>
      }
    >
      <SessionsTable
        runs={runsOf(filter)}
        ended={filter === "ended"}
        view={view}
        empty={readyOf(filter) ? none : undefined}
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
