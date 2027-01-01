import { useEffect, useState } from "react";
import { RunState, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "./client";
import { pipelinesOf } from "./pipelines";
import type { Route } from "./route";
import { loadAll, needs, S } from "./store";
import { getToken } from "./token";
import { useReread } from "./useReread";

/** A project's live chat, as far as it was opened before. */
export const chatOf = (workDir: string) =>
  [...S.roots.values()].find((root) => root.chat && root.projectDir === workDir && root.status !== "terminating");

/** A chat has a number like every session, but it is shown in its project. */
export function shownRoute(route: Route): Route {
  if (route.page !== "session") return route;
  const root = S.roots.get(route.id);
  if (!root?.chat) return route;
  return { page: "project", workDir: root.projectDir, tab: "chat", chatSession: route.id, pane: route.pane };
}

let opening: { workDir: string; id: string; token: string | null } | undefined;

/** Carries New project's successful opening into the tab while the session list catches up. */
export function rememberOpenedChat(workDir: string, id: bigint) {
  opening = { workDir, id: String(id), token: getToken() };
}

/** The number of a project's chat, which is made when there is none; "" until it is known. */
export function useProjectChat(workDir: string) {
  const [followed, follow] = useState(() =>
    chatOf(workDir)?.key ?? (opening?.workDir === workDir && opening.token === getToken() ? opening.id : ""),
  );
  const [ended, setEnded] = useState("");
  const [attempt, setAttempt] = useState(0);
  const listed = chatOf(workDir)?.key;
  const id = followed || (listed !== ended ? listed : "") || "";
  useEffect(() => {
    if (id && !followed) follow(id);
  }, [followed, id]);
  useEffect(() => {
    if (opening?.workDir === workDir) opening = undefined;
  }, [workDir]);
  const retry = () => setAttempt((n) => n + 1);
  const error = useReread(
    async (signal) => {
      if (id) return false;
      const { sessionId } = await sessions.openProjectChat({ workDir }, { signal });
      if (!signal.aborted) {
        follow(String(sessionId));
        void loadAll();
      }
      return false;
    },
    [workDir, attempt, id],
  );
  const openNew = () => {
    setEnded(id);
    follow("");
  };
  return { id, error: id ? "" : error, follow, openNew, retry };
}

const startedAt = ({ lastRun }: Pipeline) => Number(lastRun?.startedAt?.seconds ?? 0n);

function lastRunQuestion(name: string, { lastRun }: Pipeline): string {
  if (!lastRun) return `What does ${name} do, block by block?`;
  return lastRun.state === RunState.FAILED
    ? `Why did the last run of ${name} fail?`
    : `What did the last run of ${name} do?`;
}

/** Three things to ask for. One that ends with a space is for the operator to complete. */
export function readyQuestions(workDir: string): string[] {
  const [pipeline] = pipelinesOf(workDir).sort((a, b) => startedAt(b) - startedAt(a));
  if (!pipeline) {
    return [
      "Build a pipeline that ",
      "Build a pipeline that runs this project's checks every night and repairs what fails.",
      "Look at this project and suggest what a pipeline could do for it.",
    ];
  }
  const name = `“${pipeline.name}”`;
  const asked = pipeline.inputs.find(({ required }) => required);
  return [
    `Change ${name} so that `,
    asked ? `Start ${name} with this ${asked.name}: ` : `Start ${name} and tell me how it ends.`,
    lastRunQuestion(name, pipeline),
  ];
}

/** Chats with unread replies, errors or unsent messages count on Projects. */
export const chatsThatNeed = () => [...S.roots.values()].filter((root) => root.chat && needs(root)).length;

