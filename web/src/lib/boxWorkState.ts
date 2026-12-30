import { emit } from "./store";

export type Work = {
  target: { workDir: string; image: string; name?: string };
  word: string;
  since: number;
  error: string;
  refreshFailed?: boolean;
};

/** By boxKey. Work outlives the page: a download can take minutes. */
export const works = new Map<string, Work>();

export const boxWork = (key: string): Work | undefined => works.get(key);

export function closeBoxError(key: string) {
  works.delete(key);
  emit();
}

/** A successful read ends refresh notes, while act refusals stay. */
export function clearBoxReadErrors() {
  for (const [key, work] of works) {
    if (work.refreshFailed) closeBoxError(key);
  }
}
