import { discovery, handleApiError } from "./client";
import { emit } from "./store";

export type Work = { word: string; since: number; error: string };

/** What this tab is doing to the boxes, by project folder. It outlives the page: a download can take minutes. */
const works = new Map<string, Work>();

export const boxWork = (workDir: string): Work | undefined => works.get(workDir);

async function run(workDir: string, word: string, failure: string, act: () => Promise<unknown>) {
  if (works.get(workDir)?.word) return;
  works.set(workDir, { word, since: Date.now(), error: "" });
  emit();
  try {
    await act();
    works.delete(workDir);
  } catch (err) {
    works.set(workDir, { word: "", since: 0, error: `${failure}: ${handleApiError(err)}` });
  }
  emit();
}

export const createBox = (workDir: string) =>
  run(workDir, "Creating…", "Not created", () => discovery.createBox({ workDir }));

/** The server loads the image before the old box goes, and the home files stay. */
export const recreateBox = (workDir: string) =>
  run(workDir, "Recreating…", "Not recreated", () => discovery.createBox({ workDir, replace: true }));

export const removeBox = (workDir: string, homeFiles: boolean) =>
  run(workDir, "Removing…", "Not removed", () => discovery.removeBox({ workDir, homeFiles }));

export function closeBoxError(workDir: string) {
  works.delete(workDir);
  emit();
}
