import { useDisclosure } from "@mantine/hooks";
import { useMemo } from "react";
import { projectOptions } from "../lib/projects";
import { useDetails } from "../lib/sessionRows";
import { S, loadAll } from "../lib/store";
import type { SessionPlace } from "../lib/startSession";
import { Page } from "../ui/Page";
import { usePicker } from "../ui/usePicker";
import { NewSessionForm, PlusButton } from "./NewSession";
import { offersNewSession, SessionsCard, useSessionsView } from "./SessionsCard";

// Project paths are absolute, so the temporary choice cannot collide with one.
const TEMPORARY = ":temporary";

function useRunPicker() {
  const [opened, panel] = useDisclosure();
  const data = projectOptions();
  data.push({ value: TEMPORARY, label: "A temporary project" });
  const { value, field } = usePicker({
    label: "Project",
    data,
    focus: true,
  });
  const place = useMemo<SessionPlace>(
    () => value === TEMPORARY ? { kind: "temporary", value: "" } : { kind: "project", value },
    [value],
  );
  return {
    open: panel.open,
    form: (
      <NewSessionForm
        opened={opened}
        onClose={panel.close}
        place={place}
        title="New session"
        focusTask={false}
      >
        {field}
      </NewSessionForm>
    ),
  };
}

export function SessionsPage() {
  const stored = useDetails();
  const list = useSessionsView();
  const newSession = useRunPicker();
  const reason = S.error ?? stored.error;
  const cardHasButton = S.loaded && offersNewSession(list[0]) && ![...S.roots.values()].some((root) => !root.runId);
  return (
    <Page
      title="Sessions"
      description="Conversations with an agent in a project."
      failed={reason ? { what: "the sessions", reason, onRetry: () => void loadAll() } : null}
      actions={cardHasButton ? null : <PlusButton label="New session" onClick={() => newSession.open()} />}
    >
      {S.loaded || !S.error ? <SessionsCard stored={stored} list={list} onNewSession={() => newSession.open()} /> : null}
      {newSession.form}
    </Page>
  );
}
