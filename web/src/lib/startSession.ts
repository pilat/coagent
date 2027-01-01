import { discovery, sessions } from "./client";
import { sendLocal } from "./send";
import { loadAll } from "./store";

export type SessionPlace = { kind: "project" | "folder" | "temporary"; value: string };

async function workDirOf({ kind, value }: SessionPlace): Promise<string> {
  if (kind !== "temporary") return value;
  const created = await discovery.createProject({ temporary: true });
  return created.path;
}

/** Hands the first message to the durable sender only after the session exists. */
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
