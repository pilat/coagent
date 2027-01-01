import type { ProjectWork } from "../lib/projects";
import { StatusBadge } from "../ui/StatusBadge";

export function ProjectState({ runs }: { runs: ProjectWork }) {
  return (
    <>
      {runs.needs ? <StatusBadge word={runs.needs === 1 ? "1 needs you" : `${runs.needs} need you`} tone="attention" /> : null}
      {runs.working ? <StatusBadge word={`${runs.working} working`} tone="busy" /> : null}
    </>
  );
}
