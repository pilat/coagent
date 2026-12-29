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

/** The boxes, read again while the page is open: no event tells that one started or stopped. */
export function useBoxes(): { boxes: ListBoxesResponse | null; error: string } {
  const [boxes, setBoxes] = useState<ListBoxesResponse | null>(null);
  const error = useReread(async (signal) => {
    setBoxes(await discovery.listBoxes({}, { signal }));
    return true;
  }, []);
  return { boxes: error ? null : boxes, error };
}
