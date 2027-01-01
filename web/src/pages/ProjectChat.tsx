import { useEffect } from "react";
import { useProjectChat } from "../lib/projectChat";
import { replaceRoute, type RunPane } from "../lib/route";
import { Card } from "../ui/Card";
import { PlusButton } from "../ui/PlusButton";
import { Loading, ReadError } from "../ui/States";
import { SessionPage } from "./SessionPage";

/** A project's one chat: the conversation of a session, in the project's page. */
export function ProjectChat({ workDir, pane, chatSession, onRegister }: {
  workDir: string; pane: RunPane | null; chatSession?: string; onRegister?: () => void;
}) {
  const { id, error, follow, openNew, retry } = useProjectChat(workDir);
  const misplaced = !!id && !!pane && chatSession !== id;
  useEffect(() => {
    if (misplaced) replaceRoute({ page: "project", workDir, tab: "chat" });
  }, [workDir, misplaced, pane]);
  if (!id) {
    return (
      <Card flush actions={error && onRegister ? <PlusButton label="New project" onClick={onRegister} /> : null}>
        {error ? <ReadError onRetry={retry}>{error}</ReadError> : <Loading text="Opening the chat…" />}
      </Card>
    );
  }
  const onNext = (next: string) => {
    follow(next);
    if (pane) replaceRoute({ page: "project", workDir, tab: "chat" });
  };
  return <SessionPage key={id} id={id} pane={misplaced ? null : pane} chat={{ workDir, onNext, onNew: openNew }} />;
}
