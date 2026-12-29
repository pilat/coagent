import { useDetails } from "../lib/runs";
import { S } from "../lib/store";
import { Page } from "../ui/Page";
import { NewRunButton } from "./NewRun";
import { RunsCard } from "./RunsCard";

export function RunsPage() {
  const stored = useDetails();
  return (
    <Page
      title="Runs"
      description="Every launch of a project's pipeline."
      error={S.error ?? stored.error}
      actions={<NewRunButton label="New run" place={{ kind: "temporary", value: "" }} />}
    >
      <RunsCard stored={stored} />
    </Page>
  );
}
