import { useDetails } from "../lib/sessionRows";
import { S, loadAll } from "../lib/store";
import { Page } from "../ui/Page";
import { ChatLink } from "./ChatLink";
import { offersChat, SessionsCard, useSessionsView } from "./SessionsCard";

export function SessionsPage() {
  const stored = useDetails();
  const list = useSessionsView();
  const reason = S.error ?? stored.error;
  const cardHasButton = S.loaded && offersChat(list[0]) && ![...S.roots.values()].some((root) => !root.runId && !root.chat);
  return (
    <Page
      title="Sessions"
      description="Conversations with an agent that belong to no run: those that apps start, and earlier ones."
      failed={reason ? { what: "the sessions", reason, onRetry: () => void loadAll() } : null}
      actions={cardHasButton ? null : <ChatLink />}
    >
      {S.loaded || !S.error ? <SessionsCard stored={stored} list={list} /> : null}
    </Page>
  );
}
