import { emit } from "./store";

export type Work = { word: string; since: number; error: string; refreshFailed?: boolean };

/** Work outlives the page: a download can take minutes. */
export const works = new Map<string, Work>();

export const boxWork = (workDir: string): Work | undefined => works.get(workDir);

export function closeBoxError(workDir: string) {
  works.delete(workDir);
  emit();
}

/** A successful read ends refresh notes, while act refusals stay. */
export function clearBoxReadErrors() {
  for (const [workDir, work] of works) {
    if (work.refreshFailed) closeBoxError(workDir);
  }
}
