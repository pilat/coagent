import { useRef, useState } from "react";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { pipelines as client } from "./client";
import { P, pipelinesKnown, refreshPipelines } from "./pipelines";
import { S, emit, loadAll } from "./store";
import { getToken } from "./token";
import { useReread } from "./useReread";

export type PipelinesRead = {
  pipelines: Pipeline[];
  known: (workDir: string) => boolean;
  ready: boolean;
  error: string;
  retry: () => void;
};

/** Scoped answers stay beside the mounted page, so hidden projects never enter the global list. */
export function usePipelines(workDirs: string[]): PipelinesRead {
  const kept = useRef(new Map<string, Pipeline[]>());
  const [, show] = useState(0);
  const [request, setRequest] = useState(0);
  const folders = [...new Set(workDirs)].sort();
  // A folder can leave discovery while its last successful drawing must stay readable.
  for (const workDir of folders) {
    if (pipelinesKnown(workDir)) {
      kept.current.set(workDir, P.pipelines.filter((pipeline) => pipeline.workDir === workDir));
    }
  }
  const missing = folders.filter((workDir) => !pipelinesKnown(workDir));
  const token = getToken();
  const error = useReread(async (signal) => {
    if (
      !token ||
      getToken() !== token ||
      !missing.length
    ) return false;
    const answers = await Promise.allSettled(missing.map((workDir) => client.listPipelines({ workDir }, { signal })));
    if (signal.aborted || getToken() !== token) return false;
    answers.forEach((answer, index) => {
      if (answer.status === "fulfilled" && !pipelinesKnown(missing[index])) {
        kept.current.set(missing[index], answer.value.pipelines);
      }
    });
    show((value) => value + 1);
    const failed = answers.find((answer) => answer.status === "rejected");
    if (failed?.status === "rejected") throw failed.reason;
    return true;
  }, [JSON.stringify(missing), token, request]);
  const known = (workDir: string) => folders.includes(workDir) && kept.current.has(workDir);
  const pipelines = folders.flatMap((workDir) => kept.current.get(workDir) ?? []);
  return {
    pipelines,
    known,
    ready:
      (folders.length > 0 || P.ready) &&
      folders.every(known),
    error: P.error || (missing.length ? error : ""),
    retry: () => {
      if (P.error) void loadAll();
      else if (missing.length < folders.length) void refreshPipelines(S.projects).then(emit);
      setRequest((value) => value + 1);
    },
  };
}
