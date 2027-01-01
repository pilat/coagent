import { SessionEventType } from "../gen/coagent/v1/coagent_pb";
import { discovery, handleApiError, isAbort, output } from "./client";
import { refreshPipelines } from "./pipelines";
import { readRunActivity } from "./runLists";
import { S, bindListReads, emit, loadAll, loadRuns, refreshList, stateOf } from "./store";
import { getToken } from "./token";

/** Starts one mounted client's live reads; ending it also ends pending backoffs. */
export function startLive(): () => void {
  if (!getToken()) return () => {};
  const controller = new AbortController();
  const { signal } = controller;
  bindListReads(signal);
  S.error = null;
  S.conn = "connecting";
  // The stream's first event reads the list again, for what changed before it.
  void loadAll();
  emit();
  void followLive(signal);
  void loadModels(signal);
  // No hint announces a project: re-read projects with sessions, and expire heartbeats.
  const refreshActivity = () => void readRunActivity(signal).then(emit).catch((error) => {
    if (!signal.aborted) handleApiError(error);
  });
  refreshActivity();
  const projects = window.setInterval(() => {
    void loadAll();
    refreshActivity();
  }, 30000);
  const repaint = window.setInterval(emit, 1000);
  return () => {
    controller.abort();
    window.clearInterval(projects);
    window.clearInterval(repaint);
  };
}

function pause(ms: number, signal: AbortSignal): Promise<void> {
  if (signal.aborted) return Promise.resolve();
  return new Promise((resolve) => {
    const done = () => {
      window.clearTimeout(timer);
      signal.removeEventListener("abort", done);
      resolve();
    };
    const timer = window.setTimeout(done, ms);
    signal.addEventListener("abort", done, { once: true });
  });
}

function hintRoot(key: string, type: SessionEventType, refreshChat: () => void) {
  S.hint.get(key)?.forEach((f) => f(type));
  const root = S.roots.get(key);
  if (type === SessionEventType.HEARTBEAT) {
    // A heartbeat from a root the list lacks is no news; its first activity hint is.
    if (!root) return;
    const was = stateOf(root).k;
    root.heartbeatAt = Date.now();
    // Heartbeats only matter to the list when they start a run it has not seen.
    if (was !== "working") {
      emit();
      refreshList(4000);
    }
    return;
  }
  refreshList(root ? 500 : 400);
  if (root?.chat) refreshChat();
}

function chatPipelineHints(signal: AbortSignal) {
  let timer = 0;
  let hinted = false;
  const refresh = () => {
    hinted = true;
    if (timer || signal.aborted) return;
    timer = window.setTimeout(async () => {
      hinted = false;
      await refreshPipelines(S.projects, signal);
      timer = 0;
      if (signal.aborted) return;
      emit();
      if (hinted) refresh();
    }, 4000);
  };
  signal.addEventListener("abort", () => window.clearTimeout(timer), { once: true });
  return refresh;
}

async function followLive(signal: AbortSignal) {
  const refreshChat = chatPipelineHints(signal);
  let delay = 1000;
  while (!signal.aborted) {
    try {
      for await (const event of output.streamSessionEvents({}, { signal })) {
        if (signal.aborted) return;
        if (event.sessionId === 0n) {
          const retry = S.conn === "retry";
          delay = 1000;
          S.conn = "live";
          if (retry) {
            // Hints raised while the stream was down were lost.
            S.hint.forEach((set) => set.forEach((f) => f(SessionEventType.ACTIVITY)));
          }
          void (S.loaded && !retry ? loadRuns() : loadAll());
          emit();
          continue;
        }
        hintRoot(String(event.sessionId), event.type, refreshChat);
      }
    } catch (error) {
      if (!signal.aborted && !isAbort(error)) handleApiError(error);
    }
    if (signal.aborted) return;
    S.conn = "retry";
    emit();
    await pause(delay, signal);
    delay = Math.min(delay * 2, 15000);
  }
}

// The model picker exists only once this succeeds; a daemon restart at page load must not lose it for good.
export async function loadModels(signal: AbortSignal) {
  let delay = 2000;
  while (!signal.aborted) {
    try {
      const models = await discovery.listModels({}, { signal });
      if (signal.aborted) return;
      S.models = models.models;
      emit();
      return;
    } catch (error) {
      if (signal.aborted) return;
      handleApiError(error);
      await pause(delay, signal);
      delay = Math.min(delay * 2, 15000);
    }
  }
}
