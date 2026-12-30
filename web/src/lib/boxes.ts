import { useState } from "react";
import type { Box, ListBoxesResponse, Project } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "./client";
import { useReread } from "./useReread";

export type ProjectBox = { workDir: string; name: string; box?: Box };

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
  const [read, setRead] = useState<Omit<BoxesRead, "error">>({ boxes: null, readAt: null });
  const error = useReread(async (signal) => {
    const boxes = await discovery.listBoxes({}, { signal });
    setRead({ boxes, readAt: new Date() });
    return true;
  }, []);
  return { ...read, error };
}

export type BoxFilter = "all" | "running" | "old" | "none";

export function boxMatches({ box }: ProjectBox, filter: BoxFilter, newBoxImage: string): boolean {
  if (filter === "running") return !!box?.running;
  if (filter === "old") return !!box && box.image !== newBoxImage;
  if (filter === "none") return !box;
  return true;
}
