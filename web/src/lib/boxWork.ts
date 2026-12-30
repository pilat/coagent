import { discovery, handleApiError } from "./client";
import { refreshBoxes } from "./boxes";
import { emit } from "./store";
import { works } from "./boxWorkState";

export { boxWork, closeBoxError, type Work } from "./boxWorkState";

async function run(workDir: string, word: string, failure: string, act: () => Promise<unknown>) {
  if (works.get(workDir)?.word) return;
  works.set(workDir, { word, since: Date.now(), error: "" });
  emit();
  let error = "";
  let refreshFailed = false;
  try {
    await act();
  } catch (err) {
    error = `${failure}: ${handleApiError(err)}`;
  }
  try {
    await refreshBoxes();
  } catch (err) {
    const reason = handleApiError(err);
    if (!error) {
      error = `Changed, but cannot read the boxes: ${reason}`;
      refreshFailed = true;
    }
  }
  if (error) works.set(workDir, { word: "", since: 0, error, refreshFailed });
  else works.delete(workDir);
  emit();
}

export const createBox = (workDir: string) =>
  run(workDir, "Creating…", "Not created", () => discovery.createBox({ workDir }));

/** The server loads the image before the old box goes, and the home files stay. */
export const recreateBox = (workDir: string) =>
  run(workDir, "Recreating…", "Not recreated", () => discovery.createBox({ workDir, replace: true }));

export const removeBox = (workDir: string, homeFiles: boolean) =>
  run(workDir, "Removing…", "Not removed", () => discovery.removeBox({ workDir, homeFiles }));
