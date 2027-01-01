import { discovery, sessions } from "./client";
import { sendLocal } from "./send";
import { loadAll } from "./store";

/** Where a run starts: a listed project, a folder that becomes one, a new project by name, or a temporary one. */
export type SessionPlace = { kind: "project" | "folder" | "new" | "temporary"; value: string };

async function workDirOf({ kind, value }: SessionPlace): Promise<string> {
  if (kind === "project" || kind === "folder") return value;
  const created = await discovery.createProject(kind === "temporary" ? { temporary: true } : { name: value });
  return created.path;
}

/** Creates the run and hands its first message to the durable sender; a refusal reaches the caller before that. */
export async function startSession(
  place: SessionPlace,
  model: string,
  text: string,
  files: File[],
): Promise<string> {
  // The daemon lists a temporary project only while it has a live root: create the session right after it.
  const workDir = await workDirOf(place);
  const { sessionId } = await sessions.createSession({ workDir, model });
  const id = String(sessionId);
  void sendLocal(id, sessionId, text, 0n, files);
  await loadAll();
  return id;
}
