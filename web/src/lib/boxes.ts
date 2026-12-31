import { useEffect, useRef, useState } from "react";
import type { Box, ListBoxesResponse, Pipeline, Project } from "../gen/coagent/v1/coagent_pb";
import { discovery, handleApiError } from "./client";
import { useReread } from "./useReread";
import { getToken } from "./token";
import { clearBoxReadErrors, works } from "./boxWorkState";

/** A box or the place of one. `image` is the one pipelines name; empty for the box for the default image. */
export type ProjectBox = {
  workDir: string;
  name: string;
  image: string;
  box?: Box;
  /** The project has other boxes, which use the same home files. */
  shared: boolean;
};

export const boxKey = ({ workDir, image }: Pick<ProjectBox, "workDir" | "image">) =>
  image ? JSON.stringify([workDir, image]) : workDir;

let refresh: (() => Promise<void>) | undefined;

/** Refreshes the visible boxes before an act releases its busy state. */
export async function refreshBoxes() {
  if (refresh) await refresh();
  else if (getToken()) {
    await discovery.listBoxes({});
    clearBoxReadErrors();
  }
}

/** A project's box for the default image, made or not, then its boxes for the images that pipelines name. */
export function boxesOf(workDir: string, name: string, boxes: Box[], pipelines: Pipeline[] = []): ProjectBox[] {
  const own = boxes.filter((box) => box.workDir === workDir);
  const named = new Set(own.filter((box) => box.forImage).map((box) => box.forImage));
  for (const pipeline of pipelines) {
    if (pipeline.workDir === workDir && pipeline.image) named.add(pipeline.image);
  }
  for (const { target } of works.values()) {
    if (target.workDir === workDir && target.image) named.add(target.image);
  }
  const images = [...named];
  images.sort((a, b) => a.localeCompare(b));
  images.unshift("");
  return images.map((image) => {
    const box = own.find((box) => image ? box.forImage === image : !box.forImage);
    const shared = own.some((other) => other !== box);
    return { workDir, name, image, box, shared };
  });
}

/** The boxes of every listed project, then those of projects that are not listed. */
export function projectBoxes(projects: Project[], boxes: Box[], pipelines: Pipeline[] = []): ProjectBox[] {
  const folders = new Set(projects.map((project) => project.workDir));
  const names = boxes.map((box) => [box.workDir, box.projectName] as const);
  const others = new Map(names);
  for (const { workDir } of pipelines) {
    if (!others.has(workDir)) others.set(workDir, workDir.split("/").pop() || workDir);
  }
  for (const { target } of works.values()) {
    const folderName = target.workDir.split("/").pop() ?? target.workDir;
    const name = target.name ?? others.get(target.workDir);
    others.set(target.workDir, name ?? folderName);
  }
  const rows = projects.flatMap(({ workDir, name }) => boxesOf(workDir, name, boxes, pipelines));
  const unlisted = [...others].filter(([workDir]) => !folders.has(workDir));
  const unlistedBoxes = unlisted.flatMap(([workDir, name]) => boxesOf(workDir, name, boxes, pipelines));
  const visible = unlistedBoxes.filter((row) =>
    row.box ||
    works.has(boxKey(row)) ||
    pipelines.some((pipeline) => pipeline.workDir === row.workDir && pipeline.image === row.image),
  );
  return rows.concat(visible);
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

/** What a box made now comes from. */
export const wantedImage = (row: ProjectBox, defaultBoxImage: string) => row.image || defaultBoxImage;

/** Docker names a box's image by its id once the name belongs to a newer one. */
export const oldImage = (row: ProjectBox, defaultBoxImage: string) =>
  !!row.box && row.box.image !== wantedImage(row, defaultBoxImage);

export function boxMatches(row: ProjectBox, filter: BoxFilter, defaultBoxImage: string): boolean {
  if (filter === "running") return !!row.box?.running;
  if (filter === "old") return oldImage(row, defaultBoxImage);
  if (filter === "none") return !row.box;
  return true;
}
