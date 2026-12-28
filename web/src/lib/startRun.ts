import { discovery, sessions } from "./client";
import { sendLocal } from "./send";
import { loadAll } from "./store";

/** Where a run starts: a listed project, a folder that becomes one, a new project by name, or a temporary one. */
export type RunPlace = { kind: "project" | "folder" | "new" | "temporary"; value: string };

async function workDirOf({ kind, value }: RunPlace): Promise<string> {
  if (kind === "project" || kind === "folder") return value;
  const created = await discovery.createProject(kind === "temporary" ? { temporary: true } : { name: value });
  return created.path;
}

async function enableOrchestrator(sessionId: bigint): Promise<void> {
  try {
    await sessions.setOrchestratorMode({ sessionId, on: true });
  } catch (error) {
    // Keep the refusal that explains why the run never started.
    await sessions.killSession({ sessionId }).catch(() => {});
    throw error;
  }
}

/** Creates the run and hands its first message to the durable sender; a refusal reaches the caller before that. */
export async function startRun(
  place: RunPlace,
  model: string,
  text: string,
  files: File[],
  orchestrator = false,
): Promise<string> {
  // The daemon lists a temporary project only while it has a live root: create the session right after it.
  const workDir = await workDirOf(place);
  const { sessionId } = await sessions.createSession({ workDir, model });
  const id = String(sessionId);
  if (orchestrator) await enableOrchestrator(sessionId);
  void sendLocal(id, sessionId, text, 0n, files);
  await loadAll();
  return id;
}
