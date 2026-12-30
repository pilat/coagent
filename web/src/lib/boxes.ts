import { useEffect, useRef, useState } from "react";
import type { Box, ListBoxesResponse, Project } from "../gen/coagent/v1/coagent_pb";
import { discovery, handleApiError } from "./client";
import { useReread } from "./useReread";
import { getToken } from "./token";
import { clearBoxReadErrors } from "./boxWorkState";

export type ProjectBox = { workDir: string; name: string; box?: Box };

let refresh: (() => Promise<void>) | undefined;

/** Refreshes the visible boxes before an act releases its busy state. */
export async function refreshBoxes() {
  if (refresh) await refresh();
  else if (getToken()) {
    await discovery.listBoxes({});
    clearBoxReadErrors();
  }
}

/** Every listed project with its box, then the boxes of projects that are not listed. */
export function projectBoxes(projects: Project[], boxes: Box[]): ProjectBox[] {
  const byFolder = new Map(boxes.map((box) => [box.workDir, box]));
  const listed = projects.map(({ workDir, name }) => ({ workDir, name, box: byFolder.get(workDir) }));
  const folders = new Set(projects.map((project) => project.workDir));
  const others = boxes
    .filter((box) => !folders.has(box.workDir))
    .map((box) => ({ workDir: box.workDir, name: box.projectName, box }));
  return [...listed, ...others];
}

/** The last answer about the boxes; `error` says that it is no longer fresh, or that there was none. */
export type BoxesRead = { boxes: ListBoxesResponse | null; readAt: Date | null; error: string };

/** The boxes, read again while the page is open: no event tells that one started or stopped. */
export function useBoxes(): BoxesRead {
  const [read, setRead] = useState<BoxesRead>({ boxes: null, readAt: null, error: "" });
  const version = useRef({ issued: 0, answered: 0 });
  const load = async (signal: AbortSignal) => {
    const requested = ++version.current.issued;
    try {
      const boxes = await discovery.listBoxes({}, { signal });
      if (!signal.aborted && requested > version.current.answered) {
        version.current.answered = requested;
        setRead({ boxes, readAt: new Date(), error: "" });
        clearBoxReadErrors();
      }
    } catch (err) {
      if (signal.aborted || requested < version.current.answered) return;
      version.current.answered = requested;
      const error = handleApiError(err);
      setRead((current) => ({ ...current, error }));
      throw err;
    }
  };
  useReread(async (signal) => {
    await load(signal);
    return true;
  }, []);
  useEffect(() => {
    const abort = new AbortController();
    const fresh = () => load(abort.signal);
    refresh = fresh;
    return () => {
      abort.abort();
      if (refresh === fresh) refresh = undefined;
    };
  }, []);
  return read;
}

export type BoxFilter = "all" | "running" | "old" | "none";

export function boxMatches({ box }: ProjectBox, filter: BoxFilter, newBoxImage: string): boolean {
  if (filter === "running") return !!box?.running;
  if (filter === "old") return !!box && box.image !== newBoxImage;
  if (filter === "none") return !box;
  return true;
}
