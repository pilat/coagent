import { discovery, handleApiError } from "./client";
import { boxKey, refreshBoxes } from "./boxes";
import { emit } from "./store";
import { works, type Work } from "./boxWorkState";

export { boxWork, closeBoxError, type Work } from "./boxWorkState";

type Target = Work["target"];

async function run(target: Target, word: string, failure: string, act: () => Promise<unknown>) {
  const key = boxKey(target);
  if (works.get(key)?.word) return;
  works.set(key, { target, word, since: Date.now(), error: "" });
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
  if (error) works.set(key, { target, word: "", since: 0, error, refreshFailed });
  else works.delete(key);
  emit();
}

const of = ({ workDir, image }: Target) => ({ workDir, forImage: image });

export const createBox = (target: Target) =>
  run(target, "Creating…", "Not created", () => discovery.createBox(of(target)));

/** The server loads the image before the old box goes, and the home files stay. */
export const recreateBox = (target: Target) =>
  run(target, "Recreating…", "Not recreated", () => discovery.createBox({ ...of(target), replace: true }));

/** The work in the box ends with it; the container and its files stay. */
export const stopBox = (target: Target) =>
  run(target, "Stopping…", "Not stopped", () => discovery.stopBox(of(target)));

export const removeBox = (target: Target, homeFiles: boolean) =>
  run(target, "Removing…", "Not removed", () => discovery.removeBox({ ...of(target), homeFiles }));
