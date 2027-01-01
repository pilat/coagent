import { PipelineAuthor, type Pipeline, type Project } from "../gen/coagent/v1/coagent_pb";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { handleApiError, pipelines } from "./client";
import { agoWords } from "./format";
import { getToken } from "./token";

/** Failed refreshes retain both pipelines and the project folders they covered. */
export const P = { pipelines: [] as Pipeline[], ready: false, error: "", workDirs: [] as string[] };

/** What the project's chat did to a pipeline and when. */
export function chatChange({ savedBy, revision, updatedAt }: Pipeline) {
  if (savedBy !== PipelineAuthor.PROJECT_CHAT) return null;
  return { did: revision === 1n ? "Made" : "Changed", when: updatedAt ? agoWords(timestampDate(updatedAt)) : "" };
}

let reading: { token: string; signal?: AbortSignal; promise: Promise<void> } | null = null;
let saved: { token: string | null; pipeline: Pipeline } | null = null;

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

export function holdPipeline(pipeline: Pipeline) {
  if (!pipelinesKnown(pipeline.workDir)) {
    saved = { token: getToken(), pipeline };
    return;
  }
  P.pipelines = [...P.pipelines.filter(({ id }) => id !== pipeline.id), pipeline];
}

/** Carries a scoped save across the new document's address change until its first read. */
export function savedPipeline(workDir: string, id: string): Pipeline | undefined {
  if (saved?.token !== getToken()) saved = null;
  const pipeline = saved?.pipeline;
  return pipeline?.workDir === workDir && String(pipeline.id) === id ? pipeline : undefined;
}

export function dropPipeline(id: bigint) {
  P.pipelines = P.pipelines.filter((pipeline) => pipeline.id !== id);
  if (saved?.pipeline.id === id) saved = null;
}

/** A mutation needs an answer started after it, even when a periodic read was already in flight. */
export async function refreshPipelines(projects: Project[], signal?: AbortSignal) {
  await reading?.promise;
  await readPipelines(projects, signal);
}
