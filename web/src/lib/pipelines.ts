import type { Pipeline, Project } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, pipelines } from "./client";
import { getToken } from "./token";

/** Failed refreshes retain both pipelines and the project folders they covered. */
export const P = { pipelines: [] as Pipeline[], ready: false, error: "", workDirs: [] as string[] };

let reading: { token: string; signal?: AbortSignal; promise: Promise<void> } | null = null;

/** Pipeline reads have their own failure and do not hold session refreshes. */
export function readPipelines(projects: Project[], signal?: AbortSignal): Promise<void> {
  const token = getToken();
  if (!token || signal?.aborted) return Promise.resolve();
  if (
    reading &&
    reading.token === token &&
    reading.signal === signal
  ) return reading.promise;
  const promise = read(projects, token, signal).finally(() => {
    if (reading?.promise === promise) reading = null;
  });
  reading = { token, signal, promise };
  return promise;
}

async function read(projects: Project[], token: string, signal?: AbortSignal) {
  const workDirs = projects.map(({ workDir }) => workDir);
  try {
    const answer = await pipelines.listPipelines({}, { signal });
    if (signal?.aborted || getToken() !== token) return;
    P.pipelines = answer.pipelines;
    P.workDirs = workDirs;
    P.ready = true;
    P.error = "";
  } catch (err) {
    if (signal?.aborted || getToken() !== token) return;
    const error = handleApiError(err);
    if (getToken()) P.error = error;
  }
}

export function pipelinesOf(workDir: string, pipelines = P.pipelines): Pipeline[] {
  return pipelines.filter((pipeline) => pipeline.workDir === workDir).sort((a, b) => a.name.localeCompare(b.name));
}

/** Global reads cover discovery-visible folders; a positive row also proves its project was served. */
export const pipelinesKnown = (workDir: string) =>
  P.ready && (
    P.workDirs.includes(workDir) ||
    P.pipelines.some((pipeline) => pipeline.workDir === workDir)
  );
